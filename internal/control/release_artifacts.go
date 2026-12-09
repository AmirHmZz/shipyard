package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"shipyard/internal/deploy"
	"shipyard/internal/model"
	"shipyard/internal/remote"
)

const artifactJob = "release-cleanup"

type releaseCleanupMode int

const (
	cleanupBuildFiles releaseCleanupMode = iota
	retireRelease
	deleteApplicationRelease
	removePreviewRelease
)

type releaseArtifacts struct {
	Application string   `json:"application"`
	Server      string   `json:"server"`
	Daemon      string   `json:"daemon"`
	Attempts    []string `json:"attempts,omitempty"`
	Retired     bool     `json:"retired,omitempty"`
	Workspace   bool     `json:"workspace,omitempty"`
	Review      bool     `json:"review,omitempty"`
	LegacyBuild bool     `json:"legacyBuild,omitempty"`
}

func artifactKey(id string) string { return "release-artifacts:" + id }

func releaseDirectory(id string) string { return remote.Root + "/releases/" + id }

func buildAttemptDirectory(id, attempt string) string {
	return releaseDirectory(id) + "/.build-attempts/" + attempt
}

func releaseDirectoryValid(r model.Release) bool {
	id, err := uuid.Parse(r.ID)
	return err == nil && id.String() == r.ID && r.Directory == releaseDirectory(r.ID)
}

func (c *Controller) loadArtifacts(ctx context.Context, id string) (a releaseArtifacts, err error) {
	var raw []byte
	err = c.Store.Pool.QueryRow(ctx, "SELECT value FROM settings WHERE key=$1", artifactKey(id)).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &a)
	}
	return a, err
}

func (c *Controller) saveArtifacts(ctx context.Context, id string, a releaseArtifacts) error {
	_, err := c.Store.Pool.Exec(ctx, "INSERT INTO settings(key,value) VALUES($1,$2) ON CONFLICT(key) DO UPDATE SET value=$2", artifactKey(id), a)
	return err
}

func (c *Controller) verifyReleaseHost(ctx context.Context, node remote.Executor, host model.Resource, r model.Release) (releaseArtifacts, error) {
	if !releaseDirectoryValid(r) {
		return releaseArtifacts{}, errors.New("invalid managed release directory")
	}
	daemon, err := deploy.Output(ctx, node, "docker", "info", "--format", "{{.ID}}")
	if err != nil {
		return releaseArtifacts{}, err
	}
	server, err := model.Decode[model.Server](host)
	if err != nil {
		return releaseArtifacts{}, err
	}
	if daemon == "" || server.DaemonID != "" && daemon != server.DaemonID {
		return releaseArtifacts{}, errors.New("release Docker daemon identity changed")
	}
	a, err := c.loadArtifacts(ctx, r.ID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && a.Daemon == "" && a.Server == r.ServerID && a.Application == r.AppID {
		a.Daemon, a.Server, a.Application = daemon, r.ServerID, r.AppID
		return a, c.saveArtifacts(ctx, r.ID, a)
	}
	if err == nil && (a.Daemon != daemon || a.Server != r.ServerID || a.Application != r.AppID) {
		err = errors.New("release artifact host or application changed")
	}
	return a, err
}

func (c *Controller) beginBuildAttempt(ctx context.Context, r model.Release, a *releaseArtifacts) (string, error) {
	attempt := uuid.NewString()
	a.Attempts = append(a.Attempts, attempt)
	return attempt, c.saveArtifacts(ctx, r.ID, *a)
}

func (c *Controller) checkoutDirectory(attempt string) (string, error) {
	id, err := uuid.Parse(attempt)
	if err != nil || id.String() != attempt {
		return "", errors.New("invalid build attempt identity")
	}
	dir := filepath.Join(c.DataDir, "source-deployments")
	info, err := os.Lstat(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err == nil && !info.IsDir() {
		return "", errors.New("invalid private checkout directory")
	}
	return filepath.Join(dir, attempt), nil
}

func (c *Controller) releaseForCleanup(ctx context.Context, id, app string) (model.Release, error) {
	r, err := c.Store.Release(ctx, id)
	if !errors.Is(err, pgx.ErrNoRows) {
		return r, err
	}
	var encrypted []byte
	err = c.Store.Pool.QueryRow(ctx, "SELECT snapshot FROM deployments WHERE id=$1 AND app_id=$2", id, app).Scan(&encrypted)
	if err != nil {
		return r, err
	}
	raw, err := c.Store.Vault.Open(encrypted, "deployment:"+id)
	if err != nil {
		return r, err
	}
	var snap DeploymentSnapshot
	if err = json.Unmarshal(raw, &snap); err != nil {
		return r, err
	}
	return model.Release{ID: id, AppID: app, ServerID: snap.App.ServerID, App: snap.App, Directory: releaseDirectory(id), BuildSecrets: snap.BuildSecrets}, nil
}

func releaseContainer(item deletionContainer, r model.Release) bool {
	labels := item.Config.Labels
	return labels["shipyard.release"] == r.ID && labels["shipyard.app"] == r.AppID &&
		labels["com.docker.compose.project"] == deploy.Project(r) && labels["shipyard.role"] == "" &&
		labels["shipyard.run"] == ""
}

func removeReleaseContainers(ctx context.Context, node remote.Node, r model.Release) ([]deletionContainer, error) {
	containers, err := inspectDeletionObjects[deletionContainer](ctx, node, "container")
	if err != nil {
		return nil, err
	}
	survivors := containers[:0]
	for _, item := range containers {
		if !releaseContainer(item, r) {
			survivors = append(survivors, item)
			continue
		}
		if _, err = deploy.Output(ctx, node, "docker", "rm", "-f", item.ID); err != nil {
			return nil, err
		}
	}
	if r.App.Engine == "dockerfile" && !r.App.IsJob() {
		err = removeUnusedProjectNetworks(ctx, node, deploy.Project(r))
	}
	return survivors, err
}

func removeUnusedProjectNetworks(ctx context.Context, node remote.Executor, project string) error {
	networks, err := networkInventory(ctx, node)
	if err != nil {
		return err
	}
	for _, n := range networks {
		if n.Labels["com.docker.compose.project"] == project && len(n.Containers) == 0 {
			consumers, err := deploy.Output(ctx, node, "docker", "ps", "-aq", "--filter", "network="+n.ID)
			if err != nil {
				return err
			}
			if consumers != "" {
				continue
			}
			if _, err = deploy.Output(ctx, node, "docker", "network", "rm", n.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeReleaseTags(ctx context.Context, node remote.Executor, r model.Release) error {
	images, err := deploy.Output(ctx, node, "docker", "image", "ls", "--format", "{{json .}}", "--filter", "reference=shipyard/*:"+r.ID)
	if err != nil {
		return err
	}
	base := "shipyard/" + r.AppID
	for _, line := range strings.Split(images, "\n") {
		if line == "" {
			continue
		}
		var image struct{ Repository, Tag string }
		if err = json.Unmarshal([]byte(line), &image); err != nil {
			return err
		}
		if image.Tag != r.ID || !(image.Repository == base || strings.HasPrefix(image.Repository, base+"-")) {
			continue
		}
		tag := image.Repository + ":" + image.Tag
		service := "app"
		if image.Repository != base {
			service = strings.TrimPrefix(image.Repository, base+"-")
		}
		if expected := r.Images[service]; expected != "" {
			actual, err := deploy.Output(ctx, node, "docker", "image", "inspect", "--format", "{{.Id}}", tag)
			if err != nil || actual != expected {
				return errors.Join(fmt.Errorf("release image tag changed: %s", tag), err)
			}
		}
		if _, err = deploy.Output(ctx, node, "docker", "image", "rm", tag); err != nil {
			remaining, inspectErr := deploy.Output(ctx, node, "docker", "image", "ls", "-q", "--filter", "reference="+tag)
			if inspectErr != nil || remaining != "" {
				return errors.Join(err, inspectErr)
			}
		}
	}
	return nil
}

func pathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, strings.TrimSuffix(b, "/")+"/") ||
		strings.HasPrefix(b, strings.TrimSuffix(a, "/")+"/")
}

func workspaceBound(directory string, items []deletionContainer) bool {
	for _, item := range items {
		for _, mount := range item.Mounts {
			if mount.Type == "bind" && pathsOverlap(directory, path.Clean(mount.Source)) {
				return true
			}
		}
	}
	return false
}

func (c *Controller) workspaceReferenced(ctx context.Context, r model.Release, containers []deletionContainer) (bool, error) {
	if workspaceBound(r.Directory, containers) {
		return true, nil
	}
	releases, err := c.retainedVolumeReleases(ctx)
	if err != nil {
		return false, err
	}
	for _, other := range releases {
		if other.ID != r.ID && other.ServerID == r.ServerID &&
			(strings.Contains(other.Compose, r.Directory+"/") || strings.Contains(other.Compose, r.Directory+`"`)) {
			return true, nil
		}
	}
	return false, nil
}

// Remove only private attempt directories recorded before they were created.
// find never follows symlinks or crosses into a mounted filesystem.
func (c *Controller) removeBuildAttempts(ctx context.Context, node remote.Executor, r model.Release, a *releaseArtifacts, containers []deletionContainer) error {
	if len(a.Attempts) == 0 {
		return nil
	}
	remaining := make([]string, 0, len(a.Attempts))
	for _, attempt := range a.Attempts {
		checkout, err := c.checkoutDirectory(attempt)
		if err != nil {
			return err
		}
		if c.DataDir != "" {
			if err = os.RemoveAll(checkout); err != nil {
				return err
			}
		}
		dir := buildAttemptDirectory(r.ID, attempt)
		if workspaceBound(dir, containers) {
			remaining = append(remaining, attempt)
			continue
		}
		if _, err = deploy.Output(ctx, node, "sh", "-c", safeFileCheck(dir)+
			"; if [ -e "+remote.Quote(dir)+" ]; then "+remote.Command("find", dir, "-xdev", "-depth", "-delete")+"; fi"); err != nil {
			return err
		}
	}
	if len(remaining) == 0 {
		dir := r.Directory + "/.build-attempts"
		if _, err := deploy.Output(ctx, node, "sh", "-c", safeFileCheck(dir)+
			"; if [ -d "+remote.Quote(dir)+" ]; then rmdir -- "+remote.Quote(dir)+" 2>/dev/null || test -d "+remote.Quote(dir)+"; fi"); err != nil {
			return err
		}
	}
	a.Attempts = remaining
	return nil
}

// The caller holds the application lock and has excluded rollback and Job
// admission before retiring any saved release.
func (c *Controller) cleanupReleaseArtifacts(ctx context.Context, r model.Release, mode releaseCleanupMode) error {
	node, host, err := c.connect(ctx, r.ServerID)
	if err != nil {
		return err
	}
	defer node.Close()
	if model.IsDeleting(host) {
		return errors.New("release cleanup is paused during server deletion")
	}
	a, err := c.verifyReleaseHost(ctx, node, host, r)
	if err != nil {
		return err
	}
	lock, err := remote.LockDeployment(ctx, node, r.AppID)
	if err != nil {
		return err
	}
	defer lock.Release(ctx)
	var containers []deletionContainer
	if mode != cleanupBuildFiles && !a.Retired {
		if err = c.recordApplicationVolumes(ctx, node, r); err != nil {
			return err
		}
		if mode == removePreviewRelease {
			engine := deploy.Engine{Remote: lock}
			if err = engine.Remove(ctx, r, true); err != nil {
				return err
			}
		}
		containers, err = removeReleaseContainers(ctx, lock, r)
		if err == nil {
			err = removeReleaseTags(ctx, lock, r)
		}
		a.Retired, a.Workspace = err == nil, err == nil
	} else {
		containers, err = inspectDeletionObjects[deletionContainer](ctx, lock, "container")
	}
	if err != nil {
		return err
	}
	if mode == deleteApplicationRelease && r.App.Engine == "compose" {
		if err = removeUnusedProjectNetworks(ctx, lock, deploy.Project(r)); err != nil {
			return err
		}
	}
	if mode == retireRelease && r.App.Engine == "compose" && !r.App.IsJob() {
		active, activeErr := c.Store.Active(ctx, r.AppID)
		if activeErr != nil && !errors.Is(activeErr, pgx.ErrNoRows) {
			return activeErr
		}
		if errors.Is(activeErr, pgx.ErrNoRows) || active.ServerID != r.ServerID || deploy.Project(active) != deploy.Project(r) {
			if err = removeUnusedProjectNetworks(ctx, lock, deploy.Project(r)); err != nil {
				return err
			}
		}
	}
	if err = c.removeBuildAttempts(ctx, lock, r, &a, containers); err != nil {
		return err
	}
	if a.LegacyBuild {
		a.LegacyBuild, err = removeLegacyBuildFiles(ctx, lock, r, containers)
		if err != nil {
			return err
		}
	}
	if a.Workspace {
		if referenced, err := c.workspaceReferenced(ctx, r, containers); err != nil {
			return err
		} else if !referenced {
			a.Review, err = removeReleaseWorkspace(ctx, lock, r)
			if err != nil {
				return err
			}
			a.Workspace = len(a.Attempts) > 0 || a.LegacyBuild
			if a.Review && !a.Workspace {
				c.Logger.Warn("release workspace contains files requiring review", "deployment", r.ID, "server", r.ServerID)
			}
		}
	}
	return c.saveArtifacts(ctx, r.ID, a)
}
