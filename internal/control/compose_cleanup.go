package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"shipyard/internal/model"
)

type composeCleanup struct {
	Application   string         `json:"application"`
	Version       int            `json:"version"`
	Routes        []string       `json:"routes"`
	RouteVersions map[string]int `json:"routeVersions,omitempty"`
	Networking    []string       `json:"networking"`
	Ports         []string       `json:"ports"`
	Pending       bool           `json:"pending,omitempty"`
	Applied       bool           `json:"applied,omitempty"`
}

func staleComposeSettings(r *model.Release, services map[string]any) composeCleanup {
	plan := composeCleanup{}
	for name := range r.App.Networking {
		if _, exists := services[name]; !exists {
			plan.Networking = append(plan.Networking, name)
			delete(r.App.Networking, name)
		}
	}
	for name := range r.App.PublishedPorts {
		if _, exists := services[name]; !exists {
			plan.Ports = append(plan.Ports, name)
			delete(r.App.PublishedPorts, name)
		}
	}
	kept := []model.Resource{}
	for _, resource := range r.Routes {
		route, err := model.Decode[model.Route](resource)
		if err != nil {
			continue
		} // persisted routes have already been validated
		service := route.Service
		if service == "" {
			service = "app"
		}
		if _, exists := services[service]; !exists {
			plan.Routes = append(plan.Routes, resource.ID)
		} else {
			kept = append(kept, resource)
		}
	}
	r.Routes = kept
	sort.Strings(plan.Networking)
	sort.Strings(plan.Ports)
	sort.Strings(plan.Routes)
	return plan
}

func (c *Controller) stageComposeCleanup(ctx context.Context, r *model.Release, version int, config map[string]any) error {
	services, ok := config["services"].(map[string]any)
	if !ok || len(services) == 0 {
		return errors.New("Compose must contain at least one service")
	}
	versions := make(map[string]int, len(r.Routes))
	for _, route := range r.Routes {
		versions[route.ID] = route.Version
	}
	plan := staleComposeSettings(r, services)
	if len(plan.Routes)+len(plan.Networking)+len(plan.Ports) == 0 {
		return nil
	}
	plan.Application = r.AppID
	plan.Version = version
	plan.Pending = true
	plan.RouteVersions = make(map[string]int, len(plan.Routes))
	for _, id := range plan.Routes {
		plan.RouteVersions[id] = versions[id]
	}
	key := "compose-cleanup:" + r.ID
	_, err := c.Store.Pool.Exec(ctx, "INSERT INTO settings(key,value) VALUES($1,$2) ON CONFLICT(key) DO UPDATE SET value=$2", key, plan)
	return err
}

// The intent becomes runnable only after Activate commits the runtime pointer.
// The tree lock fences configuration edits while the owned DNS is removed.
func (c *Controller) applyComposeCleanup(ctx context.Context, deployment string) error {
	key := "compose-cleanup:" + deployment
	var raw []byte
	err := c.Store.Pool.QueryRow(ctx, "SELECT value FROM settings WHERE key=$1 AND value->>'pending'='true'", key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var plan composeCleanup
	if err = json.Unmarshal(raw, &plan); err != nil {
		return err
	}
	tx, err := c.Store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('resource-tree',0))"); err != nil {
		return err
	}
	var app model.Resource
	var active bool
	err = tx.QueryRow(ctx, `SELECT r.version,r.data,COALESCE(r.team_id,''),EXISTS(SELECT 1 FROM app_runtime a WHERE a.app_id=r.id AND a.release_id=$2)
		FROM resources r WHERE r.id=$1 AND r.data->>'deleting' IS DISTINCT FROM 'true' FOR UPDATE`, plan.Application, deployment).Scan(&app.Version, &app.Data, &app.TeamID, &active)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	discard := func() error {
		if _, err := tx.Exec(ctx, "DELETE FROM settings WHERE key=$1", key); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if errors.Is(err, pgx.ErrNoRows) || !plan.Applied && (!active || app.Version != plan.Version) {
		return discard()
	}
	spec, err := model.Decode[model.App](app)
	if err != nil {
		return err
	}
	if !plan.Applied {
		for _, id := range plan.Routes {
			var actualVersion int
			err = tx.QueryRow(ctx, "SELECT version FROM resources WHERE id=$1 AND parent_id=$2", id, plan.Application).Scan(&actualVersion)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err != nil || actualVersion != plan.RouteVersions[id] {
				return discard()
			}
		}
		for _, id := range plan.Routes {
			// Transaction locks share the domain workers' advisory-lock keys,
			// but all use this one connection even when many domains disappear.
			if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "application:"+id); err != nil {
				return err
			}
			err = c.DeleteDomain(ctx, id)
			if err != nil {
				return fmt.Errorf("remove stale domain %s: %w", id, err)
			}
			if _, err = tx.Exec(ctx, "DELETE FROM resources WHERE id=$1 AND parent_id=$2", id, plan.Application); err != nil {
				return err
			}
		}
		var values map[string]json.RawMessage
		if err = json.Unmarshal(app.Data, &values); err != nil {
			return err
		}
		for _, name := range plan.Networking {
			delete(spec.Networking, name)
		}
		for _, name := range plan.Ports {
			delete(spec.PublishedPorts, name)
		}
		values["networking"], _ = json.Marshal(spec.Networking)
		values["publishedPorts"], _ = json.Marshal(spec.PublishedPorts)
		if _, err = tx.Exec(ctx, "UPDATE resources SET data=$2,version=version+1,updated_at=now() WHERE id=$1", plan.Application, values); err != nil {
			return err
		}
		plan.Applied = true
		if _, err = tx.Exec(ctx, "UPDATE settings SET value=$2 WHERE key=$1", key, plan); err != nil {
			return err
		}
		if len(plan.Routes) > 0 {
			if _, err = tx.Exec(ctx, "INSERT INTO jobs(id,kind,resource_id,payload,dedupe) VALUES($1,'proxy',$2,'{}',$3) ON CONFLICT(dedupe) DO NOTHING", uuid.NewString(), spec.ServerID, "compose-cleanup-proxy:"+deployment); err != nil {
				return err
			}
		}
		for _, group := range []struct {
			action, field string
			items         []string
		}{
			{"application.stale_domain_removed", "routeId", plan.Routes},
			{"application.stale_networking_removed", "service", plan.Networking},
			{"application.stale_ports_removed", "service", plan.Ports},
		} {
			for _, item := range group.items {
				if _, err = tx.Exec(ctx, "INSERT INTO audit(user_id,action,resource_id,team_id,detail) VALUES('system',$1,$2,$3,$4)", group.action, plan.Application, app.TeamID, map[string]string{group.field: item}); err != nil {
					return err
				}
			}
		}
		if _, err = tx.Exec(ctx, "INSERT INTO events(deployment_id,message) VALUES($1,$2)", deployment, fmt.Sprintf("Removed stale Compose settings for %d routes, %d network settings and %d published-port settings", len(plan.Routes), len(plan.Networking), len(plan.Ports))); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if len(plan.Routes) > 0 {
		if err = c.PruneProxySettings(ctx, spec.ServerID); err != nil {
			return err
		}
		if err = c.syncProxy(ctx, spec.ServerID, nil); err != nil {
			return err
		}
	}
	_, err = c.Store.Pool.Exec(ctx, "DELETE FROM settings WHERE key=$1", key)
	return err
}

func (c *Controller) filterDeletedRoutes(ctx context.Context, r *model.Release) error {
	current, err := c.Store.Children(ctx, r.AppID, "route")
	if err != nil {
		return err
	}
	exists := map[string]bool{}
	for _, route := range current {
		exists[route.ID] = true
	}
	kept := []model.Resource{}
	for _, route := range r.Routes {
		if exists[route.ID] {
			kept = append(kept, route)
		}
	}
	r.Routes = kept
	resource, err := c.Store.Resource(ctx, r.AppID)
	if err != nil {
		return err
	}
	currentApp, err := model.Decode[model.App](resource)
	if err != nil {
		return err
	}
	// A historical release cannot restore settings explicitly deleted since it was saved.
	for service := range r.App.Networking {
		if _, exists := currentApp.Networking[service]; !exists {
			delete(r.App.Networking, service)
		}
	}
	for service := range r.App.PublishedPorts {
		if _, exists := currentApp.PublishedPorts[service]; !exists {
			delete(r.App.PublishedPorts, service)
		}
	}
	return nil
}
