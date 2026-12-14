package api

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"shipyard/internal/db"
	"shipyard/internal/model"
)

func (a *API) addMCPServiceJobTools(server *mcp.Server) {
	addMCPTool(a, server, "list_application_jobs", "List named jobs, their schedule and latest run state, and available source services for a service application.", a.mcpServiceJobs, nil)
	registerMCPTool(a, server, "save_application_job", "Create or edit a named job in a service application. To create, provide a request UUID. To edit, provide the job ID and current version.", false, a.mcpSaveServiceJob, func(in mcpSaveServiceJobInput) string { return in.ApplicationID })
	addMCPTool(a, server, "get_job_run", "Inspect a job run, its attempts and the deployment that produced its release, when retained.", a.mcpGetJobRun, nil)
}

type mcpServiceJobsInput struct {
	ApplicationID string `json:"applicationId"`
}

func (a *API) mcpServiceJobs(ctx context.Context, hash string, in mcpServiceJobsInput) (serviceJobsResponse, error) {
	var out serviceJobsResponse
	owner, err := a.Store.MCPReadOwner(ctx, hash, in.ApplicationID)
	if err != nil {
		return out, err
	}
	response := mcpInvokeHandler(ctx, owner, http.MethodGet, in.ApplicationID, "", nil, nil, a.serviceJobs)
	if err = mcpHandlerError(response.Code); err != nil {
		return out, err
	}
	if err = json.Unmarshal(response.Body.Bytes(), &out); err != nil {
		return out, err
	}
	return out, a.Store.MCPCheckApplication(ctx, hash, in.ApplicationID)
}

type mcpSaveServiceJobInput struct {
	ApplicationID string   `json:"applicationId"`
	JobID         string   `json:"jobId,omitempty"`
	RequestID     string   `json:"requestId,omitempty" jsonschema:"Required UUID on create. Reuse it for retries."`
	Version       int64    `json:"version,omitempty" jsonschema:"Current job version, required on update"`
	Name          string   `json:"name"`
	Service       string   `json:"service,omitempty" jsonschema:"Source service name. May be omitted for an application with a single service."`
	Command       []string `json:"command" jsonschema:"Executable followed by its arguments"`
}

func (a *API) mcpSaveServiceJob(ctx context.Context, hash string, in mcpSaveServiceJobInput) (mcpWriteResult, error) {
	var createID string
	if in.JobID == "" {
		var err error
		createID, err = mcpRequestUUID(ctx, "createServiceJob", in.ApplicationID, in.RequestID)
		if err != nil {
			return mcpWriteResult{}, err
		}
	} else if uuid.Validate(in.JobID) != nil || in.Version < 1 {
		return mcpWriteResult{}, mcpInputError("Supply the job ID and current version")
	}
	job := model.ServiceJob{ID: in.JobID, Version: in.Version, Name: in.Name, Service: in.Service, Command: in.Command}
	op := mcpApplicationOperation(in.ApplicationID, db.MCPConfigure, http.MethodPut, job, func(w http.ResponseWriter, r *http.Request) {
		a.serviceJobsWithCreateID(w, r, createID)
	})
	op.resultKind = "job"
	return a.mcpWriteApplication(ctx, hash, op)
}

type mcpJobRunInput struct {
	ApplicationID string `json:"applicationId"`
	RunID         string `json:"runId"`
}

type mcpJobRunDetails struct {
	model.JobRun
	DeploymentID string `json:"deploymentId,omitempty"`
	DashboardURL string `json:"dashboardUrl"`
}

func (a *API) mcpGetJobRun(ctx context.Context, hash string, in mcpJobRunInput) (mcpJobRunDetails, error) {
	run, deployment, err := a.Store.MCPJobRun(ctx, hash, in.ApplicationID, in.RunID)
	if err != nil {
		return mcpJobRunDetails{}, err
	}
	return mcpJobRunDetails{JobRun: run, DeploymentID: deployment,
		DashboardURL: mcpJobDashboardURL(a.canonicalOrigin(ctx), run.AppID, run.JobID, run.ID)}, nil
}
