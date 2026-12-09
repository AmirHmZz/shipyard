package control

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"shipyard/internal/model"
	"shipyard/internal/remote"
)

func TestReleaseCleanupRetriesUnpreparedBuildAndDependentWorkspace(t *testing.T) {
	c, host, app := actionsFixture(t)
	ctx := context.Background()
	d, err := c.Queue(ctx, app, "", "")
	if err != nil {
		t.Fatal(err)
	}
	artifact := releaseArtifacts{Application: app.ID, Server: host.ID, Daemon: "daemon", Attempts: []string{uuid.NewString()}}
	if err = c.saveArtifacts(ctx, d.ID, artifact); err != nil {
		t.Fatal(err)
	}
	if err = c.scheduleReleaseCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Store.Claim(ctx, "cleanup-test", artifactJob); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("resumable deployment was scheduled for cleanup", err)
	}
	if err = c.Store.Stage(ctx, d.ID, "failed", "failed", "partial build"); err != nil {
		t.Fatal(err)
	}
	if err = c.scheduleReleaseCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	job, err := c.Store.Claim(ctx, "cleanup-test", artifactJob)
	if err != nil || job.ResourceID != app.ID {
		t.Fatal("failed build was not scheduled", job, err)
	}
	tag := "shipyard/" + app.ID + "-web:" + d.ID
	unrelatedTag := "shipyard/other-web:" + d.ID
	node := &deletionNode{identity: "daemon", fail: true, imageTags: map[string]string{tag: "image", unrelatedTag: "other"}}
	failed := deletionContainer{ID: "failed"}
	failed.Config.Labels = map[string]string{"shipyard.app": app.ID, "shipyard.release": d.ID, "com.docker.compose.project": "sy-" + app.ID}
	consumer := deletionContainer{ID: "consumer"}
	consumer.Mounts = append(consumer.Mounts, struct{ Type, Name, Source, Destination string }{
		Type: "bind", Source: releaseDirectory(d.ID) + "/source", Destination: "/data",
	})
	node.containers = []deletionContainer{failed, consumer}
	c.DialNode = func(context.Context, model.Server, map[string]string) (remote.Node, error) { return node, nil }
	if err = c.reconcileReleaseArtifacts(ctx, d.ID, app.ID); err == nil {
		t.Fatal("host outage was ignored")
	}
	node.fail = false
	node.failCommand = remote.Command("docker", "image", "rm", tag)
	restarted := &Controller{Store: c.Store, DialNode: c.DialNode, Logger: c.Logger, DataDir: c.DataDir}
	if err = restarted.reconcileReleaseArtifacts(ctx, d.ID, app.ID); err == nil {
		t.Fatal("unconfirmed image removal was ignored")
	}
	if err = restarted.reconcileReleaseArtifacts(ctx, d.ID, app.ID); err != nil {
		t.Fatal(err)
	}
	if len(node.containers) != 1 || node.containers[0].ID != consumer.ID || len(node.imageTags) != 1 || node.imageTags[unrelatedTag] == "" {
		t.Fatal("cleanup failed or affected unrelated resources", node.containers, node.imageTags)
	}
	pending, err := c.loadArtifacts(ctx, d.ID)
	if err != nil || !pending.Retired || !pending.Workspace || len(pending.Attempts) != 0 {
		t.Fatal("bind-mounted workspace was not durably deferred", pending, err)
	}
	node.containers = nil
	if err = restarted.reconcileReleaseArtifacts(ctx, d.ID, app.ID); err != nil {
		t.Fatal(err)
	}
	finished, err := c.loadArtifacts(ctx, d.ID)
	if err != nil || finished.Workspace {
		t.Fatal("unreferenced workspace was not revisited", finished, err)
	}
	if _, err = c.Store.Deployment(ctx, d.ID); err != nil {
		t.Fatal("automatic cleanup removed history", err)
	}
}

func TestSchedulePruneAndRetirementSurviveActivation(t *testing.T) {
	c, _, app := actionsFixture(t)
	ctx := context.Background()
	old := actionRelease(t, c, app)
	if err := c.Store.Activate(ctx, old); err != nil {
		t.Fatal(err)
	}
	next := actionRelease(t, c, app)
	if err := c.Store.ActivateWithRetirement(ctx, next, old.ID); err != nil {
		t.Fatal(err)
	}
	var queued bool
	if err := c.Store.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM jobs WHERE dedupe=$1 AND state='queued' AND available_at>now())", "drain:"+old.ID).Scan(&queued); err != nil || !queued {
		t.Fatal("activation lost pending retirement", err)
	}
	failed := actionRelease(t, c, app)
	if err := c.Store.Stage(ctx, failed.ID, "failed", "failed", "readiness"); err != nil {
		t.Fatal(err)
	}
	if err := c.scheduleReleasePrunes(ctx); err != nil {
		t.Fatal(err)
	}
	if job, err := c.Store.Claim(ctx, "cleanup-test", "prune"); err != nil || job.ResourceID != app.ID {
		t.Fatal("inactive failed release was not rediscovered", job, err)
	}
	old.App.Engine, next.App.Engine = "compose", "dockerfile"
	if !recreateDeployment(old, next) {
		t.Fatal("replacement can leave the old Compose project running")
	}
}
