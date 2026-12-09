package db

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"shipyard/internal/model"
)

func TestIngressMigrationAndTeamGrants(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if err := ApplyMigrations(ctx, s.Pool, 14, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO resources(id,kind,name,team_id,parent_id,data) VALUES
		('legacy-team','team','Team','legacy-team','','{}'),
		('legacy-server','server','Server','','','{"ipv4":"192.0.2.10"}'),
		('legacy-app','application','App','legacy-team','','{"serverId":"legacy-server","previews":true,"previewDomain":"*.preview.example.com"}'),
		('legacy-route','route',NULL,'legacy-team','legacy-app','{"protocol":"tcp","domain":"tcp.example.com","listenPort":15432,"tls":"passthrough"}')`); err != nil {
		t.Fatal(err)
	}
	if err := ApplyMigrations(ctx, s.Pool, 15, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO resources(id,kind,name) VALUES('later-team','team','Later team');
		INSERT INTO resource_grants(resource_id,team_id) VALUES('legacy-server','legacy-team'),('legacy-server','later-team')`); err != nil {
		t.Fatal(err)
	}
	host, err := s.Resource(ctx, "legacy-server")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.SeedIngress(ctx, host); err != nil {
			t.Fatal(err)
		}
	}
	options, err := s.TeamIngress(ctx, "legacy-team")
	if err != nil || len(options) != 1 || options[0].Address != "192.0.2.10" {
		t.Fatalf("legacy options = %+v, %v", options, err)
	}
	address := options[0].ID
	if options, err = s.TeamIngress(ctx, "later-team"); err != nil || len(options) != 0 {
		t.Fatalf("later team unexpectedly granted: %+v, %v", options, err)
	}
	route, err := s.Resource(ctx, "legacy-route")
	if err != nil {
		t.Fatal(err)
	}
	data, err := model.Decode[model.Route](route)
	if err != nil || data.IngressAddressID != address || route.Version != 2 {
		t.Fatalf("route migration = %+v version %d, %v", data, route.Version, err)
	}
	app, err := s.Resource(ctx, "legacy-app")
	if err != nil {
		t.Fatal(err)
	}
	preview, err := model.Decode[model.App](app)
	if err != nil || preview.PreviewIngressAddressID != address {
		t.Fatalf("preview migration = %+v, %v", preview, err)
	}
	if err = s.ChangeIngressGrant(ctx, address, "legacy-team", false); !errors.Is(err, ErrConflict) {
		t.Fatalf("revocation of an in-use address returned %v", err)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE settings SET value='{\"mode\":\"active\"}' WHERE key=$1", IngressKey(host.ID)); err != nil {
		t.Fatal(err)
	}
	input := model.ResourceInput{Kind: "route", ParentID: app.ID, TeamID: app.TeamID}
	other, err := s.Save(ctx, "", model.ResourceInput{Kind: "server", Name: "Other server", Data: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	ungranted, err := s.RegisterIngressAddress(ctx, host.ID, "192.0.2.11")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.RegisterIngressAddress(ctx, other.ID, "192.0.2.12")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ChangeIngressGrant(ctx, foreign.ID, "legacy-team", true); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", ungranted.ID, foreign.ID} {
		data.IngressAddressID = id
		input.Data, _ = json.Marshal(data)
		if _, err = s.SaveWithZoneAccess(ctx, "", input); !errors.Is(err, ErrConflict) {
			t.Fatalf("invalid selection %q returned %v", id, err)
		}
	}
	data.IngressAddressID = address
	data.ListenPort = 15433
	input.Data, _ = json.Marshal(data)
	if _, err = s.SaveWithZoneAccess(ctx, "", input); err != nil {
		t.Fatal(err)
	}
	if err = s.ChangeIngressGrant(ctx, ungranted.ID, "legacy-team", true); err != nil {
		t.Fatal(err)
	}
	zone, err := s.Save(ctx, "", model.ResourceInput{Kind: "zone", Name: "example.com", Data: json.RawMessage(`{"domain":"example.com"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, "INSERT INTO resource_grants(resource_id,team_id) VALUES($1,$2)", zone.ID, "legacy-team"); err != nil {
		t.Fatal(err)
	}
	data.ZoneID, data.Domain, data.ListenPort = zone.ID, "another.example.com", 15432
	data.IngressAddressID = address
	input.Data, _ = json.Marshal(data)
	if _, err = s.SaveWithZoneAccess(ctx, "", input); !errors.Is(err, ErrConflict) {
		t.Fatalf("same IP and TCP port returned %v", err)
	}
	data.IngressAddressID = ungranted.ID
	input.Data, _ = json.Marshal(data)
	if _, err = s.SaveWithZoneAccess(ctx, "", input); err != nil {
		t.Fatalf("different IP and same TCP port returned %v", err)
	}
}
