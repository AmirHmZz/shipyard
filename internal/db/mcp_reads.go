package db

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"shipyard/internal/model"
)

// Scope is resolved from the current application ancestry, inside the same
// query as the protected data. Match the presented token hash so a request
// authenticated before recreation cannot use the replacement credential's grants.
const mcpScope = `WITH scoped_apps AS (
	SELECT a.id,a.name,env.id AS environment_id,env.name AS environment_name,
		p.id AS project_id,p.name AS project_name,a.data->>'workload' AS workload,p.permissions,p.token_id
	FROM (` + mcpAuthorizedProjects + `) p
	JOIN resources env ON env.parent_id=p.id AND env.kind='environment' AND env.team_id=p.team_id
	JOIN resources a ON a.parent_id=env.id AND a.kind='application' AND a.team_id=p.team_id
)`

type MCPApplication struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	ProjectID     string   `json:"projectId"`
	ProjectName   string   `json:"projectName"`
	EnvironmentID string   `json:"environmentId"`
	Environment   string   `json:"environmentName"`
	Type          string   `json:"type"`
	Permissions   []string `json:"permissions"`
	DashboardURL  string   `json:"dashboardUrl"`
}

type MCPApplicationFilter struct {
	ProjectID, ProjectName, EnvironmentID, EnvironmentName, Name, After string
	Limit                                                               int
}

func (s *Store) MCPApplications(ctx context.Context, tokenHash string, f MCPApplicationFilter) ([]MCPApplication, error) {
	rows, err := s.Pool.Query(ctx, mcpScope+`
		SELECT id,name,project_id,project_name,environment_id,environment_name,CASE WHEN workload='job' THEN 'job' ELSE 'application' END,permissions
		FROM scoped_apps WHERE ($2='' OR project_id=$2) AND ($3='' OR environment_id=$3)
		AND ($4='' OR strpos(lower(name),lower($4))>0)
		AND ($5='' OR lower(project_name)=lower($5)) AND ($6='' OR lower(environment_name)=lower($6))
		AND id>$7 ORDER BY id LIMIT $8`,
		tokenHash, f.ProjectID, f.EnvironmentID, f.Name, f.ProjectName, f.EnvironmentName, f.After, f.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (MCPApplication, error) {
		var item MCPApplication
		err := row.Scan(&item.ID, &item.Name, &item.ProjectID, &item.ProjectName, &item.EnvironmentID, &item.Environment, &item.Type, &item.Permissions)
		return item, err
	})
}

type MCPRun struct {
	ID           string       `json:"id"`
	AppID        string       `json:"applicationId"`
	JobID        string       `json:"jobId,omitempty"`
	ReleaseID    string       `json:"releaseId,omitempty"`
	DeploymentID string       `json:"deploymentId,omitempty"`
	ProjectID    string       `json:"projectId"`
	Status       string       `json:"status"`
	Commit       *string      `json:"commit,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    *time.Time   `json:"updatedAt,omitempty"`
	FinishedAt   *time.Time   `json:"finishedAt,omitempty"`
	Attempts     []MCPAttempt `json:"attempts,omitempty"`
	DashboardURL string       `json:"dashboardUrl"`
}

type MCPAttempt struct {
	Number       int        `json:"number"`
	Status       string     `json:"status"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	ExitCode     *int       `json:"exitCode,omitempty"`
	LogsComplete bool       `json:"logsComplete"`
}

type MCPRunFilter struct {
	ProjectID, AppID, Status, JobID string
	Since, Until                    *time.Time
	Before                          *time.Time
	BeforeID                        string
	Limit                           int
}

const jobRunReleaseJoin = " LEFT JOIN releases rel ON rel.id=r.release_id AND rel.app_id=r.app_id"

func (s *Store) MCPRuns(ctx context.Context, tokenHash string, job bool, f MCPRunFilter) ([]MCPRun, error) {
	table, fields := "deployments", "r.commit_sha,r.updated_at,NULL,NULL,'','',''"
	join, jobFilter := "", ""
	args := []any{tokenHash, f.ProjectID, f.AppID, f.Status, f.Since, f.Until, f.Before, f.BeforeID, f.Limit}
	if job {
		table, fields = "job_runs", `NULL,NULL,r.finished_at,(SELECT jsonb_agg(jsonb_build_object(
			'number',a.number,'status',a.state,'startedAt',a.started_at,'finishedAt',a.finished_at,
			'exitCode',a.exit_code,'logsComplete',a.logs_complete) ORDER BY a.number) FROM job_attempts a WHERE a.run_id=r.id),
			COALESCE(r.job_id,r.app_id),r.release_id,COALESCE(rel.deployment_id,'')`
		join = jobRunReleaseJoin
		jobFilter = " AND ($10='' OR COALESCE(r.job_id,r.app_id)=$10)"
		args = append(args, f.JobID)
	}
	rows, err := s.Pool.Query(ctx, mcpScope+`
		SELECT r.id,r.app_id,app.project_id,r.state,r.created_at,`+fields+`
		FROM `+table+` r JOIN scoped_apps app ON app.id=r.app_id`+join+`
		WHERE ($2='' OR app.project_id=$2) AND ($3='' OR r.app_id=$3) AND ($4='' OR r.state=$4)
		AND ($5::timestamptz IS NULL OR r.created_at >= $5) AND ($6::timestamptz IS NULL OR r.created_at < $6)
		AND ($7::timestamptz IS NULL OR (r.created_at,r.id)<($7,$8))`+jobFilter+`
		ORDER BY r.created_at DESC,r.id DESC LIMIT $9`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (MCPRun, error) {
		var item MCPRun
		var attempts []byte
		err := row.Scan(&item.ID, &item.AppID, &item.ProjectID, &item.Status, &item.CreatedAt, &item.Commit,
			&item.UpdatedAt, &item.FinishedAt, &attempts, &item.JobID, &item.ReleaseID, &item.DeploymentID)
		if err == nil && attempts != nil {
			err = json.Unmarshal(attempts, &item.Attempts)
		}
		return item, err
	})
}

func (s *Store) MCPJobRun(ctx context.Context, tokenHash, app, id string) (model.JobRun, string, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return model.JobRun{}, "", err
	}
	defer tx.Rollback(ctx)
	var deployment string
	err = tx.QueryRow(ctx, mcpScope+`
		SELECT COALESCE(rel.deployment_id,'') FROM job_runs r
		JOIN scoped_apps a ON a.id=r.app_id`+jobRunReleaseJoin+`
		WHERE r.app_id=$2 AND r.id=$3`, tokenHash, app, id).Scan(&deployment)
	if err != nil {
		return model.JobRun{}, "", err
	}
	run, err := readJobRun(ctx, tx, app, id)
	if err != nil {
		return model.JobRun{}, "", err
	}
	return run, deployment, tx.Commit(ctx)
}

type MCPLogLine struct {
	ID        int64     `json:"id"`
	Source    string    `json:"source"`
	SourceID  string    `json:"sourceId"`
	AppID     string    `json:"applicationId"`
	Attempt   *int      `json:"attempt,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	Message   string    `json:"message"`
}

type MCPLogPage struct {
	AppID        string
	JobID        string
	DeploymentID string
	CaptureOpen  bool
	Entries      []MCPLogLine
}

func (s *Store) MCPReadLogs(ctx context.Context, tokenHash, app, id string, job bool, attempt *int, after int64, limit int) (MCPLogPage, error) {
	var result MCPLogPage
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	parentSQL := `SELECT d.app_id,d.state NOT IN ('healthy','failed','recovery_failed','cancelled'),'',''
		FROM deployments d JOIN scoped_apps a ON a.id=d.app_id WHERE d.id=$2`
	logSQL := `SELECT id,'deployment',deployment_id,$4::text,NULL::integer,created_at,message
		FROM events WHERE deployment_id=$1 AND id>$2 AND $5::int IS NULL ORDER BY id LIMIT $3`
	args := []any{tokenHash, id}
	if job {
		parentSQL = `SELECT r.app_id, CASE WHEN $4::int IS NULL THEN (
			r.state IN ` + ActiveJobStates + ` OR EXISTS(SELECT 1 FROM job_attempts a WHERE a.run_id=r.id AND NOT a.logs_complete)
		) ELSE EXISTS(SELECT 1 FROM job_attempts a WHERE a.run_id=r.id AND a.number=$4 AND NOT a.logs_complete) END,
			COALESCE(r.job_id,r.app_id),COALESCE(rel.deployment_id,'')
			FROM job_runs r JOIN scoped_apps app ON app.id=r.app_id` + jobRunReleaseJoin + ` WHERE r.id=$2 AND r.app_id=$3
			AND ($4::int IS NULL OR EXISTS(SELECT 1 FROM job_attempts a WHERE a.run_id=r.id AND a.number=$4))`
		logSQL = `SELECT id,'job',run_id,$4::text,attempt,created_at,message FROM job_run_events
			WHERE run_id=$1 AND id>$2 AND ($5::int IS NULL OR attempt=$5) ORDER BY id LIMIT $3`
		args = append(args, app, attempt)
	}
	if err := tx.QueryRow(ctx, mcpScope+parentSQL, args...).Scan(&result.AppID, &result.CaptureOpen, &result.JobID, &result.DeploymentID); err != nil {
		return result, err
	}
	rows, err := tx.Query(ctx, logSQL, id, after, limit, result.AppID, attempt)
	if err != nil {
		return result, err
	}
	result.Entries, err = pgx.CollectRows(rows, scanMCPLogLine)
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

type MCPSearchFilter struct {
	ProjectID, AppID, Text string
	Since, Until           time.Time
	Before                 *time.Time
	BeforeSource           string
	BeforeID               int64
	Limit                  int
}

func (s *Store) MCPSearch(ctx context.Context, tokenHash string, f MCPSearchFilter) ([]MCPLogLine, error) {
	rows, err := s.Pool.Query(ctx, mcpScope+`, match_apps AS (
		SELECT id FROM scoped_apps WHERE ($2='' OR project_id=$2) AND ($3='' OR id=$3)
	), log_lines AS (
		SELECT e.id,'deployment'::text AS source,d.id AS source_id,d.app_id,NULL::integer AS attempt,e.created_at,e.message
		FROM events e JOIN deployments d ON d.id=e.deployment_id JOIN match_apps a ON a.id=d.app_id
		WHERE e.created_at >= $5 AND e.created_at < $6 AND strpos(lower(e.message),lower($4))>0
		UNION ALL
		SELECT e.id,'job',r.id,r.app_id,e.attempt,e.created_at,e.message
		FROM job_run_events e JOIN job_runs r ON r.id=e.run_id JOIN match_apps a ON a.id=r.app_id
		WHERE e.created_at >= $5 AND e.created_at < $6 AND strpos(lower(e.message),lower($4))>0
	)
	SELECT id,source,source_id,app_id,attempt,created_at,message FROM log_lines
	WHERE ($7::timestamptz IS NULL OR (created_at,source,id)<($7,$8,$9))
	ORDER BY created_at DESC,source DESC,id DESC LIMIT $10`,
		tokenHash, f.ProjectID, f.AppID, f.Text, f.Since, f.Until, f.Before, f.BeforeSource, f.BeforeID, f.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMCPLogLine)
}

func scanMCPLogLine(row pgx.CollectableRow) (MCPLogLine, error) {
	var line MCPLogLine
	err := row.Scan(&line.ID, &line.Source, &line.SourceID, &line.AppID, &line.Attempt, &line.CreatedAt, &line.Message)
	return line, err
}

func (s *Store) MCPCheckApplication(ctx context.Context, tokenHash, app string) error {
	var id string
	return s.Pool.QueryRow(ctx, mcpScope+" SELECT id FROM scoped_apps WHERE id=$2", tokenHash, app).Scan(&id)
}

type MCPApplicationOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	ServerID string `json:"serverId,omitempty"`
}

func (s *Store) MCPApplicationOptions(ctx context.Context, tokenHash, projectID, after string, limit int) ([]MCPApplicationOption, error) {
	rows, err := s.Pool.Query(ctx, `WITH project AS (`+mcpAuthorizedProjects+`),
	options AS (
		SELECT env.id,env.name,env.kind,'' AS server_id FROM project p JOIN resources env ON env.parent_id=p.id AND env.team_id=p.team_id
		WHERE p.id=$2 AND env.kind='environment' AND env.data->>'deleting' IS DISTINCT FROM 'true'
		UNION
		SELECT r.id,r.name,r.kind,'' FROM project p JOIN resource_grants g ON g.team_id=p.team_id
		JOIN resources r ON r.id=g.resource_id
		WHERE p.id=$2 AND r.kind IN ('server','git','registry','network','zone') AND r.data->>'deleting' IS DISTINCT FROM 'true'
		AND (r.kind<>'git' OR r.team_id='')
		UNION
		SELECT r.id,r.name,r.kind,'' FROM project p JOIN resources r ON r.team_id=p.team_id
		WHERE p.id=$2 AND r.kind='git' AND r.data->>'status'='ready' AND r.data->>'deleting' IS DISTINCT FROM 'true'
		UNION
		SELECT r.id,r.name,r.kind,r.parent_id FROM project p JOIN resource_grants g ON g.team_id=p.team_id
		JOIN resources r ON r.id=g.resource_id JOIN resources host ON host.id=r.parent_id AND host.kind='server'
		WHERE p.id=$2 AND r.kind='ingress-address' AND host.data->>'deleting' IS DISTINCT FROM 'true'
		AND EXISTS(SELECT FROM resource_grants sg WHERE sg.resource_id=host.id AND sg.team_id=p.team_id)
	) SELECT id,name,kind,server_id FROM options WHERE id>$3 ORDER BY id LIMIT $4`, tokenHash, projectID, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (MCPApplicationOption, error) {
		var item MCPApplicationOption
		err := row.Scan(&item.ID, &item.Name, &item.Kind, &item.ServerID)
		return item, err
	})
}

func (s *Store) MCPApplicationDetails(ctx context.Context, tokenHash, app string) (model.Resource, []string, error) {
	var permissions []string
	err := s.Pool.QueryRow(ctx, mcpScope+" SELECT permissions FROM scoped_apps WHERE id=$2", tokenHash, app).Scan(&permissions)
	if err != nil {
		return model.Resource{}, nil, err
	}
	resource, err := s.Resource(ctx, app)
	if err != nil {
		return model.Resource{}, nil, err
	}
	if err := s.MCPCheckApplication(ctx, tokenHash, app); err != nil {
		return model.Resource{}, nil, err
	}
	return s.Public(resource), permissions, nil
}

func (s *Store) MCPReadOwner(ctx context.Context, tokenHash, app string) (model.User, error) {
	var owner model.User
	err := s.Pool.QueryRow(ctx, mcpScope+` SELECT u.id,u.admin FROM scoped_apps app
		JOIN mcp_tokens token ON token.id=app.token_id JOIN users u ON u.id=token.owner_id WHERE app.id=$2`,
		tokenHash, app).Scan(&owner.ID, &owner.Admin)
	return owner, err
}
