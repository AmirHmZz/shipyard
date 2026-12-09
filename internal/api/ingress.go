package api

import (
	"net/http"

	"shipyard/internal/model"
)

func (a *API) serverIngress(w http.ResponseWriter, r *http.Request) {
	if !a.admin(w, r) {
		return
	}
	server, ok := a.get(w, r, true)
	if !ok {
		return
	}
	if server.Kind != "server" {
		fail(w, 400, "Server required")
		return
	}
	ctx := r.Context()
	if r.Method == http.MethodGet {
		out, err := a.Control.ServerIngress(ctx, server.ID)
		if err != nil {
			a.err(w, err)
			return
		}
		respond(w, 200, out)
		return
	}
	var input model.IngressAddress
	if !decode(w, r, &input) {
		return
	}
	resource, err := a.Control.RegisterIngressAddress(ctx, server.ID, input.Address)
	if err != nil {
		a.err(w, err)
		return
	}
	_ = a.Store.Audit(ctx, user(r).ID, "ingress.registered", resource.ID, "", input)
	resource.CanWrite = true
	respond(w, 200, a.Store.Public(resource))
}

func (a *API) retryServerIngress(w http.ResponseWriter, r *http.Request) {
	if !a.admin(w, r) {
		return
	}
	server, ok := a.get(w, r, true)
	if !ok {
		return
	}
	if server.Kind != "server" {
		fail(w, 400, "Server required")
		return
	}
	if err := a.Store.QueueIngressMigration(r.Context(), server.ID); err != nil {
		a.err(w, err)
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}

func (a *API) teamIngress(w http.ResponseWriter, r *http.Request) {
	team, ok := a.get(w, r, false)
	if !ok {
		return
	}
	if team.Kind != "team" {
		fail(w, 400, "Team required")
		return
	}
	rows, err := a.Store.TeamIngress(r.Context(), team.ID)
	if err != nil {
		a.err(w, err)
		return
	}
	respond(w, 200, rows)
}
