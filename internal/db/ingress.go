package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"shipyard/internal/model"
)

type IngressState struct {
	Mode      string   `json:"mode"`
	Teams     []string `json:"teams,omitempty"`
	PrimaryID string   `json:"primaryId,omitempty"`
}

func IngressKey(server string) string { return "ingress:" + server }

type IngressOption struct {
	ID       string `json:"id"`
	ServerID string `json:"serverId"`
	Address  string `json:"address"`
}

func (s *Store) TeamIngress(ctx context.Context, team string) ([]IngressOption, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.id,r.parent_id,r.data->>'address' FROM resources r
		JOIN resource_grants g ON g.resource_id=r.id
		JOIN resources host ON host.id=r.parent_id AND host.kind='server'
		WHERE r.kind='ingress-address' AND g.team_id=$1 AND host.data->>'deleting' IS DISTINCT FROM 'true'
		AND EXISTS(SELECT FROM resource_grants sg WHERE sg.resource_id=host.id AND sg.team_id=$1)
		ORDER BY r.name,r.id`, team)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[IngressOption])
}

func ingressState(ctx context.Context, q querier, server string) (IngressState, error) {
	var state IngressState
	err := q.QueryRow(ctx, "SELECT value FROM settings WHERE key=$1", IngressKey(server)).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return state, nil
	}
	return state, err
}

func (s *Store) IngressState(ctx context.Context, server string) (IngressState, error) {
	return ingressState(ctx, s.Pool, server)
}

func (s *Store) QueueIngressMigration(ctx context.Context, server string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO jobs(id,kind,resource_id,dedupe)
		SELECT gen_random_uuid()::text,'ingress-migration',$1,'ingress-migration:'||$1
		WHERE (SELECT value->>'mode' FROM settings WHERE key=$2)='pending'
		ON CONFLICT(dedupe) DO UPDATE SET state='queued',attempts=0,available_at=now(),
		last_error='',worker=NULL,lease_until=NULL WHERE jobs.state='failed'`, server, IngressKey(server))
	return err
}

// SeedIngress assigns legacy routes under the same lock used for route and grant writes.
func (s *Store) SeedIngress(ctx context.Context, server model.Resource) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockResourceTree(ctx, tx); err != nil {
		return err
	}
	state, err := ingressState(ctx, tx, server.ID)
	if err != nil || state.Mode != "pending" {
		return err
	}
	var current int
	if err = tx.QueryRow(ctx, "SELECT version FROM resources WHERE id=$1 AND data->>'deleting' IS DISTINCT FROM 'true'", server.ID).Scan(&current); err != nil {
		return err
	}
	if current != server.Version {
		return fmt.Errorf("%w: server configuration changed; retry ingress migration", ErrConflict)
	}
	host, err := model.Decode[model.Server](server)
	if err != nil {
		return err
	}
	address, err := netip.ParseAddr(host.IPv4)
	if err != nil || !address.Unmap().Is4() || address.IsUnspecified() {
		return errors.New("configure the server's assigned public IPv4 to migrate ingress")
	}
	id, err := insertIngressAddress(ctx, tx, server.ID, address.Unmap().String())
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO resource_grants(resource_id,team_id)
		SELECT $1,id FROM resources WHERE kind='team' AND id=ANY($2) ON CONFLICT DO NOTHING`, id, state.Teams); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE resources r SET data=jsonb_set(r.data,'{ingressAddressId}',to_jsonb($2::text)),
		version=r.version+1,updated_at=now() FROM resources a
		WHERE r.kind='route' AND r.parent_id=a.id AND a.kind='application'
		AND a.data->>'serverId'=$1 AND $2<>COALESCE(r.data->>'ingressAddressId','')
		AND COALESCE(r.data->>'ingressAddressId','') IN ('',$3)`, server.ID, id, state.PrimaryID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO domain_state(route_id,zone_id,domain,dns_state,propagation_state,certificate_state,ingress_address_id)
		SELECT r.id,NULLIF(r.data->>'zoneId',''),COALESCE(r.data->>'domain',''),
		CASE COALESCE(r.data->>'zoneId','') WHEN '' THEN 'unmanaged' ELSE 'pending' END,
		CASE COALESCE(r.data->>'zoneId','') WHEN '' THEN 'unmanaged' ELSE 'pending' END,
		CASE r.data->>'tls' WHEN 'terminate' THEN 'pending' ELSE 'off' END,r.data->>'ingressAddressId'
		FROM resources r JOIN resources a ON a.id=r.parent_id
		WHERE r.kind='route' AND a.kind='application' AND a.data->>'serverId'=$1
		ON CONFLICT(route_id) DO UPDATE SET ingress_address_id=excluded.ingress_address_id`, server.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE resources SET data=jsonb_set(data,'{previewIngressAddressId}',to_jsonb($2::text)),
		version=version+1,updated_at=now() WHERE kind='application' AND data->>'serverId'=$1
		AND data->>'previews'='true' AND COALESCE(data->>'previewDomain','')<>''
		AND data->'previewRouting'->>'mode' IS DISTINCT FROM 'private'
		AND $2<>COALESCE(data->>'previewIngressAddressId','')
		AND COALESCE(data->>'previewIngressAddressId','') IN ('',$3)`, server.ID, id, state.PrimaryID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE settings SET value=jsonb_set(value,'{primaryId}',to_jsonb($2::text)) WHERE key=$1", IngressKey(server.ID), id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func lockResourceTree(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('resource-tree',0))")
	return err
}

func insertIngressAddress(ctx context.Context, tx pgx.Tx, server, address string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO resources(id,kind,name,parent_id,data)
		VALUES($1,'ingress-address',$2,$3,jsonb_build_object('address',$2::text))
		ON CONFLICT(parent_id,(data->>'address')) WHERE kind='ingress-address'
		DO UPDATE SET name=resources.name RETURNING id`, uuid.NewString(), address, server).Scan(&id)
	return id, err
}

func (s *Store) RegisterIngressAddress(ctx context.Context, server, address string) (model.Resource, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return model.Resource{}, err
	}
	defer tx.Rollback(ctx)
	if err = lockResourceTree(ctx, tx); err != nil {
		return model.Resource{}, err
	}
	var serverOK bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM resources WHERE id=$1 AND kind='server'
		AND data->>'deleting' IS DISTINCT FROM 'true')`, server).Scan(&serverOK); err != nil {
		return model.Resource{}, err
	}
	if !serverOK {
		return model.Resource{}, ErrDeleting
	}
	id, err := insertIngressAddress(ctx, tx, server, address)
	if err != nil {
		return model.Resource{}, err
	}
	resource, err := scanResource(tx.QueryRow(ctx, "SELECT "+resourceColumns+" FROM resources WHERE id=$1", id))
	if err != nil {
		return model.Resource{}, err
	}
	if err = queueIngressApply(ctx, tx, server); err != nil {
		return model.Resource{}, err
	}
	return resource, tx.Commit(ctx)
}

func (s *Store) ChangeIngressGrant(ctx context.Context, id, team string, granted bool) error {
	return s.changeIngress(ctx, id, team, granted, false)
}

func (s *Store) DeleteIngressAddress(ctx context.Context, id string) error {
	return s.changeIngress(ctx, id, "", false, true)
}

func (s *Store) changeIngress(ctx context.Context, id, team string, granted, remove bool) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockResourceTree(ctx, tx); err != nil {
		return err
	}
	var server, address string
	if err = tx.QueryRow(ctx, `SELECT parent_id,data->>'address' FROM resources
		WHERE id=$1 AND kind='ingress-address'`, id).Scan(&server, &address); err != nil {
		return err
	}
	if !granted {
		var inUse bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM resources WHERE ($2='' OR team_id=$2)
			AND ((kind='route' AND data->>'ingressAddressId'=$1)
			OR (kind='application' AND data->>'previewIngressAddressId'=$1
			AND data->>'previews'='true' AND data->'previewRouting'->>'mode' IS DISTINCT FROM 'private')))`, id, team).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return fmt.Errorf("%w: this ingress IP is still used by a route or public preview", ErrConflict)
		}
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM domain_state d JOIN resources r ON r.id=d.route_id
			WHERE d.ingress_address_id=$1 AND ($2='' OR r.team_id=$2))`, id, team).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return fmt.Errorf("%w: a route still serves traffic on this IP while its change is applying", ErrConflict)
		}
	}
	switch {
	case remove:
		if server == "shipyard-local" {
			var host model.Server
			if err = tx.QueryRow(ctx, "SELECT data FROM resources WHERE id=$1", server).Scan(&host); err != nil {
				return err
			}
			raw := host.IPv4
			if raw == "" {
				raw = host.IPv6
			}
			if primary, err := netip.ParseAddr(raw); err == nil && primary.Unmap().String() == address {
				return fmt.Errorf("%w: this ingress IP is used by the Shipyard dashboard", ErrConflict)
			}
		}
		_, err = tx.Exec(ctx, "DELETE FROM resources WHERE id=$1", id)
		if err == nil {
			err = queueIngressApply(ctx, tx, server)
		}
	case granted:
		_, err = tx.Exec(ctx, "INSERT INTO resource_grants(resource_id,team_id) VALUES($1,$2) ON CONFLICT DO NOTHING", id, team)
	default:
		_, err = tx.Exec(ctx, "DELETE FROM resource_grants WHERE resource_id=$1 AND team_id=$2", id, team)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func queueIngressApply(ctx context.Context, tx pgx.Tx, server string) error {
	_, err := tx.Exec(ctx, `INSERT INTO jobs(id,kind,resource_id,dedupe)
		SELECT $1,'proxy',$2,$1 WHERE (SELECT value->>'mode' FROM settings WHERE key=$3)='active'`,
		uuid.NewString(), server, IngressKey(server))
	return err
}

func requireIngressAddress(ctx context.Context, tx pgx.Tx, server, team, id string) error {
	state, err := ingressState(ctx, tx, server)
	if err != nil {
		return err
	}
	if state.Mode == "" && id == "" {
		return nil
	}
	if state.Mode == "pending" {
		return fmt.Errorf("%w: wait for the deployment server's ingress migration", ErrConflict)
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM resources r JOIN resource_grants g ON g.resource_id=r.id
		WHERE r.id=$1 AND r.kind='ingress-address' AND r.parent_id=$2 AND g.team_id=$3
		AND EXISTS(SELECT FROM resource_grants sg WHERE sg.resource_id=$2 AND sg.team_id=$3))`, id, server, team).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("%w: select an ingress IP granted to this team on the deployment server", ErrConflict)
	}
	return nil
}

func checkResourceIngress(ctx context.Context, tx pgx.Tx, id string, old model.Resource, in model.ResourceInput) error {
	switch in.Kind {
	case "route":
		route, err := model.Decode[model.Route](model.Resource{Data: in.Data})
		if err != nil {
			return err
		}
		var app model.App
		if err = tx.QueryRow(ctx, "SELECT data FROM resources WHERE id=$1 AND kind='application'", in.ParentID).Scan(&app); err != nil {
			return err
		}
		if app.PreviewOf != "" {
			var parent model.App
			if err = tx.QueryRow(ctx, "SELECT data FROM resources WHERE id=$1 AND kind='application'", app.PreviewOf).Scan(&parent); err != nil {
				return err
			}
			if route.IngressAddressID != parent.PreviewIngressAddressID {
				return fmt.Errorf("%w: preview ingress changed; retry with current settings", ErrConflict)
			}
		}
		return requireIngressAddress(ctx, tx, app.ServerID, in.TeamID, route.IngressAddressID)
	case "application":
		app, err := model.Decode[model.App](model.Resource{Data: in.Data})
		if err != nil {
			return err
		}
		if app.UsesPublicPreviewDomain() {
			if err = requireIngressAddress(ctx, tx, app.ServerID, in.TeamID, app.PreviewIngressAddressID); err != nil {
				return err
			}
		}
		if old.ID != "" {
			var before model.App
			if err = json.Unmarshal(old.Data, &before); err != nil {
				return err
			}
			if before.ServerID != app.ServerID {
				var routes bool
				if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM resources WHERE kind='route' AND parent_id=$1)", id).Scan(&routes); err != nil {
					return err
				}
				if routes {
					return fmt.Errorf("%w: remove the application's routes before changing servers", ErrConflict)
				}
			}
		}
	case "server":
		if old.ID == "shipyard-local" {
			before, _ := model.Decode[model.Server](old)
			after, _ := model.Decode[model.Server](model.Resource{Data: in.Data})
			state, err := ingressState(ctx, tx, old.ID)
			if err != nil {
				return err
			}
			if state.Mode == "active" && (before.IPv4 != after.IPv4 || before.IPv4 == "" && before.IPv6 != after.IPv6) {
				var active bool
				if err = tx.QueryRow(ctx, `SELECT COALESCE((SELECT value->>'activeDomain'<>'' FROM settings WHERE key='dashboard-access'),false)`).Scan(&active); err != nil {
					return err
				}
				if active {
					return fmt.Errorf("%w: the primary IP is used by the active Shipyard dashboard", ErrConflict)
				}
			}
		}
	}
	return nil
}

func queueRouteIngress(ctx context.Context, tx pgx.Tx, route, app string) error {
	_, err := tx.Exec(ctx, `INSERT INTO jobs(id,kind,resource_id,dedupe)
		SELECT $1,'domain',$2,$1 FROM resources a JOIN settings s ON s.key='ingress:'||(a.data->>'serverId')
		WHERE a.id=$3 AND s.value->>'mode'='active'`, uuid.NewString(), route, app)
	return err
}

func updatePreviewIngress(ctx context.Context, tx pgx.Tx, appID, addressID string) error {
	_, err := tx.Exec(ctx, `WITH routes AS (
		UPDATE resources r SET data=jsonb_set(r.data,'{ingressAddressId}',to_jsonb($2::text)),
			version=r.version+1,updated_at=now()
		FROM resources a WHERE r.kind='route' AND r.parent_id=a.id AND a.kind='application'
		AND a.data->>'previewOf'=$1 AND a.data->>'previewClosed' IS DISTINCT FROM 'true'
		AND r.data->>'ingressAddressId' IS DISTINCT FROM $2 RETURNING r.id
	)
	INSERT INTO jobs(id,kind,resource_id) SELECT gen_random_uuid()::text,'domain',id FROM routes`, appID, addressID)
	return err
}
