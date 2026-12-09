package control

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"shipyard/internal/model"
)

func (c *Controller) enqueueReleaseCleanup(ctx context.Context, app, deployment string) {
	_ = c.Store.Enqueue(ctx, artifactJob, app, "release-cleanup:"+deployment, map[string]string{"deploymentId": deployment})
}

func (c *Controller) scheduleReleaseCleanup(ctx context.Context) error {
	// A completed job can be queued again while a bind mount, an old attempt,
	// or a post-activation DNS operation still needs attention.
	_, err := c.Store.Pool.Exec(ctx, `
		WITH work AS (
			SELECT id,app_id FROM deployments d
			WHERE d.state IN ('healthy','failed','recovery_failed','cancelled')
				AND NOT EXISTS (SELECT 1 FROM settings WHERE key='release-artifacts:'||d.id)
			UNION
			SELECT substr(s.key,length('release-artifacts:')+1),s.value->>'application'
			FROM settings s LEFT JOIN deployments d ON d.id=substr(s.key,length('release-artifacts:')+1)
			WHERE starts_with(s.key,'release-artifacts:')
				AND (s.value ? 'attempts' OR s.value->>'workspace'='true' OR s.value->>'legacyBuild'='true')
				AND (d.id IS NULL OR d.state IN ('healthy','failed','recovery_failed','cancelled'))
			UNION
			SELECT d.id,d.app_id FROM deployments d JOIN settings s ON s.key='compose-cleanup:'||d.id
			WHERE s.value->>'pending'='true' AND d.state IN ('healthy','failed','recovery_failed','cancelled')
		)
		INSERT INTO jobs(id,kind,resource_id,payload,dedupe)
		SELECT gen_random_uuid()::text,'release-cleanup',w.app_id,jsonb_build_object('deploymentId',w.id),'release-cleanup:'||w.id
		FROM work w
		LEFT JOIN jobs j ON j.dedupe='release-cleanup:'||w.id
		WHERE (j.id IS NULL OR j.state IN ('done','failed'))
			AND NOT EXISTS (SELECT 1 FROM settings WHERE key='deployment-deletion:'||w.id)
		ORDER BY j.available_at NULLS FIRST,w.id LIMIT 100
		ON CONFLICT(dedupe) DO UPDATE SET state='queued',worker=NULL,lease_until=NULL,available_at=now(),attempts=0
		WHERE jobs.state IN ('done','failed')`)
	return err
}

func (c *Controller) scheduleReleasePrunes(ctx context.Context) error {
	// Also catches a terminal transition that committed immediately before a
	// restart, and releases whose last Job stopped pinning them.
	_, err := c.Store.Pool.Exec(ctx, `
		WITH ranked AS (
			SELECT r.id,r.app_id,d.state,
				count(*) FILTER (WHERE d.state='healthy') OVER (PARTITION BY r.app_id ORDER BY r.created_at DESC,r.id DESC) AS healthy_rank,
				EXISTS(SELECT 1 FROM settings WHERE key='release-prune:'||r.id) AS reserved,
				(`+releaseInUse+`) AS protected
			FROM releases r JOIN deployments d ON d.id=r.deployment_id
			WHERE NOT EXISTS (SELECT 1 FROM settings WHERE key='deployment-deletion:'||d.id)
		), work AS (
			SELECT DISTINCT app_id FROM ranked
			WHERE NOT protected AND (reserved OR state IN ('failed','recovery_failed','cancelled') OR (state='healthy' AND healthy_rank>10))
		)
		INSERT INTO jobs(id,kind,resource_id,payload,dedupe)
		SELECT gen_random_uuid()::text,'prune',w.app_id,'{}','prune-sweep:'||w.app_id
		FROM work w LEFT JOIN jobs j ON j.dedupe='prune-sweep:'||w.app_id
		WHERE j.id IS NULL OR j.state IN ('done','failed')
		ORDER BY j.available_at NULLS FIRST,w.app_id LIMIT 100
		ON CONFLICT(dedupe) DO UPDATE SET state='queued',worker=NULL,lease_until=NULL,available_at=now(),attempts=0
		WHERE jobs.state IN ('done','failed')`)
	return err
}

func (c *Controller) reconcileReleaseArtifacts(ctx context.Context, id, app string) error {
	d, err := c.Store.Deployment(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	missing := errors.Is(err, pgx.ErrNoRows)
	if !missing {
		if d.AppID != app {
			return errors.New("release cleanup application changed")
		}
		switch d.State {
		case "healthy", "failed", "recovery_failed", "cancelled":
		default:
			return nil
		}
	}
	composeErr := c.applyComposeCleanup(ctx, id)
	a, err := c.loadArtifacts(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return errors.Join(composeErr, err)
	}
	if missing {
		if !a.Retired || a.Application != app {
			return composeErr
		}
		r := model.Release{ID: id, AppID: app, ServerID: a.Server, Directory: releaseDirectory(id)}
		if err = c.cleanupReleaseArtifacts(ctx, r, retireRelease); err == nil {
			_, err = c.Store.Pool.Exec(ctx, `DELETE FROM settings WHERE key=$1 AND NOT (value ? 'attempts')
				AND value->>'workspace' IS DISTINCT FROM 'true' AND value->>'review' IS DISTINCT FROM 'true'`, artifactKey(id))
		}
		return errors.Join(composeErr, err)
	}
	legacy := errors.Is(err, pgx.ErrNoRows)
	var retained, deleting bool
	if err = c.Store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM releases WHERE id=$1),
		EXISTS(SELECT 1 FROM settings WHERE key='deployment-deletion:'||$1)`, id).Scan(&retained, &deleting); err != nil {
		return errors.Join(composeErr, err)
	}
	if deleting || retained && len(a.Attempts) == 0 && !legacy && !a.LegacyBuild ||
		!retained && a.Retired && !a.Workspace && len(a.Attempts) == 0 && !a.LegacyBuild {
		return composeErr
	}
	r, err := c.releaseForCleanup(ctx, id, app)
	if err == nil {
		if legacy {
			a = releaseArtifacts{Application: app, Server: r.ServerID, LegacyBuild: true}
			if err = c.saveArtifacts(ctx, id, a); err != nil {
				return errors.Join(composeErr, err)
			}
		}
		mode := cleanupBuildFiles
		if !retained {
			mode = retireRelease
		}
		err = c.cleanupReleaseArtifacts(ctx, r, mode)
	}
	return errors.Join(composeErr, err)
}

func (c *Controller) scheduleArtifactMaintenance(ctx context.Context) {
	if c.Store.Maintenance(ctx) {
		return
	}
	_, drainErr := c.Store.Pool.Exec(ctx, `UPDATE jobs j
		SET state='queued',worker=NULL,lease_until=NULL,available_at=now(),attempts=0
		WHERE j.kind='drain' AND j.state='failed' AND EXISTS (SELECT 1 FROM releases r WHERE r.id=j.payload->>'releaseId')`)
	if err := errors.Join(c.scheduleReleaseCleanup(ctx), c.scheduleReleasePrunes(ctx), drainErr); err != nil {
		c.Logger.Error("schedule release cleanup", "error", err)
	}
}
