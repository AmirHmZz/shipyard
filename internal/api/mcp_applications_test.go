package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"shipyard/internal/db"
	"shipyard/internal/model"
	"shipyard/internal/secure"
)

func TestMCPApplicationManagement(t *testing.T) {
	a, _ := testAPI(t)
	ctx := t.Context()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := a.Store.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	save := func(kind, name, team, parent string) string {
		t.Helper()
		r, err := a.Store.Save(ctx, "", model.ResourceInput{Kind: kind, Name: name, TeamID: team, ParentID: parent, Data: json.RawMessage("{}")})
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	team := save("team", "Team", "", "")
	project := save("project", "Project", team, team)
	env := save("environment", "Production", team, project)
	host := save("server", "Host", "", "")
	exec("INSERT INTO resource_grants(resource_id,team_id) VALUES($1,$2)", host, team)
	owner := uuid.NewString()
	exec("INSERT INTO users(id,email,name,password) VALUES($1,'operator@mcp.test','Operator','disabled')", owner)
	exec("INSERT INTO project_members(project_id,user_id,role) VALUES($1,$2,'operator')", project, owner)
	issue := func(grants ...string) (context.Context, string) {
		t.Helper()
		permissions := db.MCPProjectPermissions{}
		if len(grants) > 0 {
			permissions[project] = grants
		}
		token, secret, err := a.Store.IssueMCPTokenWithPermissions(ctx, owner, "E2E", []string{project}, permissions, 30)
		if err != nil {
			t.Fatal(err)
		}
		hash := secure.Hash(secret)
		return context.WithValue(ctx, mcpTokenContextKey{}, mcpCredential{id: token.ID, hash: hash}), hash
	}
	readCtx, readHash := issue()
	configCtx, configHash := issue(db.MCPConfigure)
	lifeCtx, lifeHash := issue(db.MCPLifecycle)
	freshCtx, freshHash := issue(db.MCPFreshDeploy)
	cleanCtx, cleanHash := issue(db.MCPCleanup)

	input := mcpCreateAppInput{EnvironmentID: env, RequestID: uuid.NewString(), Name: "Test app",
		Data:    map[string]any{"serverId": host, "source": "compose", "engine": "compose"},
		Secrets: map[string]string{"compose": "services:\n  web:\n    image: busybox:1.37.0\n", "env:PRIVATE": "secret-value"}}
	if _, err := a.mcpCreateApp(readCtx, readHash, input); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("read-only token created an app: %v", err)
	}
	created, err := a.mcpCreateApp(configCtx, configHash, input)
	if err != nil || created.ApplicationID == "" {
		t.Fatalf("unable to create application: %+v %v", created, err)
	}
	again, err := a.mcpCreateApp(configCtx, configHash, input)
	if err != nil || again.ApplicationID != created.ApplicationID {
		t.Fatalf("creation retry did not reuse the application: %+v %v", again, err)
	}
	app := created.ApplicationID
	info, err := a.mcpAppDetails(readCtx, readHash, mcpAppDetailsInput{ApplicationID: app})
	raw, _ := json.Marshal(info)
	if err != nil || strings.Contains(string(raw), "secret-value") || strings.Contains(string(raw), "busybox") {
		t.Fatalf("read returned encrypted material or failed: %v", err)
	}
	edit := mcpAppSettingsInput{ApplicationID: app, Section: "application", Version: created.Version, Settings: map[string]any{"name": "Renamed"}}
	updated, err := a.mcpAppSettings(configCtx, configHash, edit)
	if err != nil || updated.Version <= created.Version {
		t.Fatalf("configuration edit failed: %+v %v", updated, err)
	}
	if _, err = a.mcpAppSettings(configCtx, configHash, edit); err == nil {
		t.Fatal("stale edit succeeded")
	}
	if _, err := a.mcpAppDetails(configCtx, configHash, mcpAppDetailsInput{ApplicationID: app, Section: "publishedPorts"}); err == nil {
		t.Fatal("an operator accessed a platform-admin settings section")
	}

	deploy := mcpDeployAppInput{ApplicationID: app, RequestID: uuid.NewString()}
	if _, err := a.mcpDeployApp(configCtx, configHash, deploy); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("configuration grant admitted a deployment: %v", err)
	}
	d, err := a.mcpDeployApp(lifeCtx, lifeHash, deploy)
	if err != nil || d.DeploymentID == "" {
		t.Fatalf("lifecycle deployment failed: %+v %v", d, err)
	}
	duplicate, err := a.mcpDeployApp(lifeCtx, lifeHash, deploy)
	if err != nil || duplicate.DeploymentID != d.DeploymentID {
		t.Fatalf("retry submitted a different deployment: %+v %v", duplicate, err)
	}
	fresh := mcpFreshAppInput{ApplicationID: app, RequestID: uuid.NewString(), Version: updated.Version, ConfirmName: "Renamed"}
	if _, err := a.mcpFreshApp(lifeCtx, lifeHash, fresh); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("lifecycle grant admitted Fresh deploy: %v", err)
	}
	fresh.ConfirmName = "Wrong name"
	if _, err := a.mcpFreshApp(freshCtx, freshHash, fresh); err == nil {
		t.Fatal("Fresh deploy accepted an incorrect name")
	}
	if _, err := a.mcpCleanupApp(cleanCtx, cleanHash, mcpCleanupAppInput{ApplicationID: app, Target: "deployment", ResourceID: d.DeploymentID}); err == nil {
		t.Fatal("cleanup deleted an in-progress deployment")
	}

	jobInput := mcpSaveServiceJobInput{ApplicationID: app, RequestID: uuid.NewString(),
		Name: "Refresh catalogue", Service: "web", Command: []string{"sh", "-c", "echo ready"}}
	if _, err := a.mcpSaveServiceJob(readCtx, readHash, jobInput); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("read-only token saved a job: %v", err)
	}
	savedJob, err := a.mcpSaveServiceJob(configCtx, configHash, jobInput)
	if err != nil || savedJob.JobID == "" || savedJob.Version != 1 || !strings.Contains(savedJob.DashboardURL, "tab=jobs") {
		t.Fatalf("job creation failed: %+v %v", savedJob, err)
	}
	retryJob, err := a.mcpSaveServiceJob(configCtx, configHash, jobInput)
	if err != nil || retryJob.JobID != savedJob.JobID {
		t.Fatalf("job creation retry did not reuse the job: %+v %v", retryJob, err)
	}
	jobInput.JobID, jobInput.Version, jobInput.Name = savedJob.JobID, int64(savedJob.Version), "Refresh index"
	updatedJob, err := a.mcpSaveServiceJob(configCtx, configHash, jobInput)
	if err != nil || updatedJob.Version != savedJob.Version+1 {
		t.Fatalf("job edit failed: %+v %v", updatedJob, err)
	}
	if _, err := a.mcpSaveServiceJob(configCtx, configHash, jobInput); err == nil {
		t.Fatal("stale job edit succeeded")
	}

	release := model.Release{ID: uuid.NewString(), AppID: app, DeploymentID: d.DeploymentID, ServerID: host}
	if err := a.Store.SaveRelease(ctx, release); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO app_runtime(app_id,release_id) VALUES($1,$2)", app, release.ID)
	exec("INSERT INTO events(deployment_id,message) VALUES($1,'Prepared release')", d.DeploymentID)
	schedule := mcpAppSettingsInput{ApplicationID: app, JobID: savedJob.JobID, Section: "jobSchedule", Version: updatedJob.Version,
		Settings: map[string]any{"enabled": true, "cron": "0 2 * * *", "timezone": "UTC", "timeoutSeconds": 1800, "retryDelaySeconds": 60}}
	if result, err := a.mcpAppSettings(configCtx, configHash, schedule); err != nil || result.JobID != savedJob.JobID {
		t.Fatalf("job schedule edit failed: %+v %v", result, err)
	}
	preview := "0 4 * * *"
	jobSchedule, err := a.mcpAppDetails(readCtx, readHash, mcpAppDetailsInput{ApplicationID: app, Section: "jobSchedule", JobID: savedJob.JobID, Cron: &preview, Timezone: "UTC"})
	settings, _ := jobSchedule.Settings.(map[string]any)
	if err != nil || settings["cron"] != preview {
		t.Fatalf("job schedule preview failed: %+v %v", settings, err)
	}

	runInput := mcpControlAppInput{ApplicationID: app, Action: "runJob", JobID: savedJob.JobID, RequestID: uuid.NewString()}
	if _, err := a.mcpControlApp(configCtx, configHash, runInput); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("configuration token started a run: %v", err)
	}
	run, err := a.mcpControlApp(lifeCtx, lifeHash, runInput)
	if err != nil || run.JobID != savedJob.JobID || !strings.Contains(run.DashboardURL, "job="+run.JobID) {
		t.Fatalf("start named job failed: %+v %v", run, err)
	}
	retryRun, err := a.mcpControlApp(lifeCtx, lifeHash, runInput)
	if err != nil || retryRun.RunID != run.RunID {
		t.Fatalf("run retry did not reuse the run: %+v %v", retryRun, err)
	}
	runs, err := a.mcpJobRuns(readCtx, readHash, mcpJobRunListInput{mcpRunInput: mcpRunInput{ApplicationID: app}, JobID: run.JobID})
	if err != nil || len(runs.Items) != 1 || runs.Items[0].DeploymentID != d.DeploymentID {
		t.Fatalf("job run listing failed: %+v %v", runs, err)
	}
	filteredRuns, err := a.mcpJobRuns(readCtx, readHash, mcpJobRunListInput{JobID: uuid.NewString()})
	if err != nil || len(filteredRuns.Items) != 0 {
		t.Fatalf("job run filter failed: %+v %v", filteredRuns, err)
	}
	details, err := a.mcpGetJobRun(readCtx, readHash, mcpJobRunInput{ApplicationID: app, RunID: run.RunID})
	if err != nil || details.DeploymentID != d.DeploymentID || details.DashboardURL != run.DashboardURL {
		t.Fatalf("job run detail failed: %+v %v", details, err)
	}
	logs, err := a.mcpJobLogs(readCtx, readHash, mcpJobInput{ApplicationID: app, RunID: run.RunID})
	if err != nil || logs.DeploymentID != details.DeploymentID || logs.DashboardURL != run.DashboardURL {
		t.Fatalf("job logs failed: %+v %v", logs, err)
	}
	deploymentLogs, err := a.mcpDeploymentLogs(readCtx, readHash, mcpDeploymentInput{DeploymentID: logs.DeploymentID})
	if err != nil || len(deploymentLogs.Entries) != 1 || deploymentLogs.Entries[0].Message != "Prepared release" {
		t.Fatalf("deployment logs failed: %+v %v", deploymentLogs, err)
	}
	jobs, err := a.mcpServiceJobs(readCtx, readHash, mcpServiceJobsInput{ApplicationID: app})
	if err != nil || len(jobs.Items) != 1 || !jobs.Items[0].Enabled || jobs.Items[0].LastRunState != "queued" {
		t.Fatalf("job summary failed: %+v %v", jobs, err)
	}
	if _, err := a.mcpControlApp(lifeCtx, lifeHash, mcpControlAppInput{ApplicationID: app, Action: "cancelJob", RunID: run.RunID}); err != nil {
		t.Fatalf("cancel named job failed: %v", err)
	}
	cleanup := mcpCleanupAppInput{ApplicationID: app, Target: "jobRuns", RunIDs: []string{run.RunID}}
	if _, err := a.mcpCleanupApp(lifeCtx, lifeHash, cleanup); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("lifecycle token deleted run history: %v", err)
	}
	if _, err := a.mcpCleanupApp(cleanCtx, cleanHash, cleanup); err != nil {
		t.Fatalf("eligible run cleanup failed: %v", err)
	}
	exec("UPDATE project_members SET role='viewer' WHERE project_id=$1 AND user_id=$2", project, owner)
	if _, err := a.mcpDeployApp(lifeCtx, lifeHash, mcpDeployAppInput{ApplicationID: app, RequestID: uuid.NewString()}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("demoted owner retained lifecycle access: %v", err)
	}
}
