package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"shipyard/internal/model"
)

func (a *API) authProfiles(w http.ResponseWriter, r *http.Request) {
	app, ok := a.get(w, r, r.Method != http.MethodGet)
	if !ok {
		return
	}
	if app.Kind != "application" {
		fail(w, 404, "Application not found")
		return
	}
	ctx := r.Context()
	id := chi.URLParam(r, "profileId")
	switch r.Method {
	case http.MethodGet:
		profiles, err := a.Store.AuthProfiles(ctx, app.ID)
		if err != nil {
			a.err(w, err)
			return
		}
		respond(w, http.StatusOK, profiles)
	case http.MethodPost, http.MethodPut:
		var input model.AuthProfileInput
		if !decode(w, r, &input) {
			return
		}
		profile, err := a.Store.SaveAuthProfile(ctx, app.ID, id, input)
		if err != nil {
			a.err(w, err)
			return
		}
		_ = a.Store.Audit(ctx, user(r).ID, "auth_profile.saved", profile.ID, app.TeamID, map[string]string{"appId": app.ID})
		respond(w, http.StatusOK, profile)
	case http.MethodDelete:
		if err := a.Control.DeleteAuthProfile(ctx, app, id); err != nil {
			a.err(w, err)
			return
		}
		_ = a.Store.Audit(ctx, user(r).ID, "auth_profile.deleted", id, app.TeamID, map[string]string{"appId": app.ID})
		respond(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
