package api

import (
	"errors"
	"net/http"
	"sort"

	"github.com/jackc/pgx/v5"
	"shipyard/internal/db"
	"shipyard/internal/model"
)

type serviceJobsResponse struct {
	Items    []model.ServiceJobSummary `json:"items"`
	Services []string                  `json:"services"`
}

func (a *API) serviceJobs(w http.ResponseWriter, r *http.Request) {
	a.serviceJobsWithCreateID(w, r, "")
}

func (a *API) serviceJobsWithCreateID(w http.ResponseWriter, r *http.Request, createID string) {
	app, ok := a.jobApplication(w, r, r.Method == http.MethodPut)
	if !ok {
		return
	}
	spec, _ := model.Decode[model.App](app)
	if spec.IsJob() {
		fail(w, http.StatusBadRequest, "Service application required")
		return
	}
	if r.Method == http.MethodPut {
		var job model.ServiceJob
		if !decode(w, r, &job) {
			return
		}
		job, err := a.Store.SaveServiceJobWithCreateID(r.Context(), app.ID, job, createID)
		if err != nil {
			if errors.Is(err, db.ErrConflict) || errors.Is(err, db.ErrDeleting) {
				a.err(w, err)
			} else {
				fail(w, http.StatusUnprocessableEntity, err.Error())
			}
			return
		}
		_ = a.Store.Audit(r.Context(), user(r).ID, "job.definition_saved", app.ID, app.TeamID, map[string]string{"jobId": job.ID})
		respond(w, http.StatusOK, job)
		return
	}
	jobs, err := a.Store.ServiceJobs(r.Context(), app.ID)
	if err != nil {
		a.err(w, err)
		return
	}
	release, err := a.Store.Active(r.Context(), app.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.err(w, err)
		return
	}
	services := make([]string, 0, len(release.Images))
	for name := range release.Images {
		services = append(services, name)
	}
	sort.Strings(services)
	respond(w, http.StatusOK, serviceJobsResponse{Items: jobs, Services: services})
}
