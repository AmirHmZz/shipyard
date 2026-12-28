package db

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"shipyard/internal/model"
)

func TestAuthProfileLifecycle(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	const server = "auth-test-server"
	createApp := func(name string) model.Resource {
		t.Helper()
		app, err := s.Save(ctx, "", model.ResourceInput{Kind: "application", Name: name, Data: json.RawMessage(`{"serverId":"` + server + `"}`)})
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	app, other := createApp("Primary"), createApp("Other")
	input := model.AuthProfileInput{Name: "Ops", Users: []model.AuthProfileUser{
		{Username: "operator", Password: "operator-fixture-password"},
		{Username: "reader", Password: "reader-fixture-password"},
	}}
	profile, err := s.SaveAuthProfile(ctx, app.ID, "", input)
	if err != nil {
		t.Fatal(err)
	}
	if otherProfiles, err := s.AuthProfiles(ctx, other.ID); err != nil || len(otherProfiles) != 0 {
		t.Fatalf("another application can list the profile: %+v, %v", otherProfiles, err)
	}
	route := model.Route{Domain: "app.example.com", Protocol: "https", TLS: "terminate", AuthRules: []model.RouteAuthRule{
		{Path: "^/admin(/|$)", Match: "regex", ProfileID: profile.ID},
	}}
	raw, err := json.Marshal(route)
	if err != nil {
		t.Fatal(err)
	}
	routeInput := model.ResourceInput{Kind: "route", ParentID: other.ID, Data: raw}
	if _, err = s.Save(ctx, "", routeInput); !errors.Is(err, ErrAuthProfile) {
		t.Fatalf("cross-app reference: %v", err)
	}
	routeInput.ParentID = app.ID
	resource, err := s.Save(ctx, "", routeInput)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteAuthProfile(ctx, app.ID, profile.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("delete a referenced profile: %v", err)
	}
	if err = ApplyMigrations(ctx, s.Pool, 17, true); err == nil {
		t.Fatal("downgrading would discard credentials used by a saved route")
	}
	if err = s.RecordAppliedAuthProfiles(ctx, server, map[string]int{profile.ID: profile.Version}); err != nil {
		t.Fatal(err)
	}
	input.Version = profile.Version
	input.Users[0].Password = "rotated-fixture-password"
	input.Users[1].Password = ""
	rotated, err := s.SaveAuthProfile(ctx, app.ID, profile.ID, input)
	if err != nil || rotated.AppliedVersion != profile.Version || rotated.Version <= profile.Version {
		t.Fatalf("rotation before proxy sync: %+v, %v", rotated, err)
	}
	if _, err = s.SaveAuthProfile(ctx, app.ID, profile.ID, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale rotation: %v", err)
	}
	hashes, err := s.ProxyAuthProfiles(ctx, app.ID, []string{profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	for username, password := range map[string]string{"operator": "rotated-fixture-password", "reader": "reader-fixture-password"} {
		if err = bcrypt.CompareHashAndPassword([]byte(hashes[profile.ID].Hashes[username]), []byte(password)); err != nil {
			t.Fatalf("stored hash for %s: %v", username, err)
		}
	}
	route.AuthRules = nil
	routeInput.Data, err = json.Marshal(route)
	if err != nil {
		t.Fatal(err)
	}
	routeInput.Version = resource.Version
	if _, err = s.Save(ctx, resource.ID, routeInput); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteAuthProfile(ctx, app.ID, profile.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("delete before proxy forgets the profile: %v", err)
	}
	if err = s.RecordAppliedAuthProfiles(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteAuthProfile(ctx, app.ID, profile.ID); err != nil {
		t.Fatal(err)
	}
}
