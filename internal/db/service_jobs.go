package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"shipyard/internal/model"
)

var ErrJobReleaseSwitch = errors.New("Application is switching releases; try again when it finishes")

func jobScope(app string, jobs []string) string {
	if len(jobs) > 0 && jobs[0] != "" {
		return jobs[0]
	}
	return app
}

func (s *Store) ServiceJobs(ctx context.Context, app string) ([]model.ServiceJobSummary, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT j.job_id,j.version,j.name,j.service,j.command,j.enabled,j.cron,j.timezone,COALESCE(latest.state,'')
		FROM job_settings j
		LEFT JOIN LATERAL (
			SELECT r.state FROM job_runs r
			WHERE r.app_id=j.app_id AND COALESCE(r.job_id,r.app_id)=j.job_id
			ORDER BY r.created_at DESC,r.id DESC LIMIT 1
		) latest ON true
		WHERE j.app_id=$1 AND j.job_id<>j.app_id ORDER BY j.name,j.job_id`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []model.ServiceJobSummary{}
	for rows.Next() {
		var job model.ServiceJobSummary
		var command []byte
		if err := rows.Scan(&job.ID, &job.Version, &job.Name, &job.Service, &command,
			&job.Enabled, &job.Cron, &job.Timezone, &job.LastRunState); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(command, &job.Command); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (s *Store) SaveServiceJob(ctx context.Context, app string, job model.ServiceJob) (model.ServiceJob, error) {
	return s.SaveServiceJobWithCreateID(ctx, app, job, "")
}

func (s *Store) SaveServiceJobWithCreateID(ctx context.Context, app string, job model.ServiceJob, createID string) (model.ServiceJob, error) {
	job.Name = strings.TrimSpace(job.Name)
	if job.Name == "" || len(job.Name) > 100 || len(job.Service) > 255 {
		return job, errors.New("Enter a job name up to 100 bytes and a valid service name")
	}
	if len(job.Command) == 0 || strings.TrimSpace(job.Command[0]) == "" {
		return job, errors.New("Enter a job executable")
	}
	command, err := json.Marshal(job.Command)
	if err != nil {
		return job, err
	}
	if len(command) > 16384 {
		return job, errors.New("Job command is too long")
	}
	for _, arg := range job.Command {
		if strings.ContainsRune(arg, 0) {
			return job, errors.New("Job command cannot contain null characters")
		}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return job, err
	}
	defer tx.Rollback(ctx)
	if err = lockJobApp(ctx, tx, app, false); err != nil {
		return job, err
	}
	if job.ID == "" {
		job.ID = createID
		if job.ID == "" {
			job.ID = uuid.NewString()
		}
		err = tx.QueryRow(ctx, `INSERT INTO job_settings(app_id,job_id,name,service,command)
			VALUES($1,$2,$3,$4,$5) ON CONFLICT (job_id) DO NOTHING RETURNING version`,
			app, job.ID, job.Name, job.Service, command).Scan(&job.Version)
		if createID != "" && errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `SELECT name,service,command,version FROM job_settings
				WHERE app_id=$1 AND job_id=$2 AND job_id<>app_id`, app, job.ID).
				Scan(&job.Name, &job.Service, &command, &job.Version)
			if err == nil {
				err = json.Unmarshal(command, &job.Command)
			}
		}
	} else {
		err = tx.QueryRow(ctx, "UPDATE job_settings SET name=$3,service=$4,command=$5,version=version+1 WHERE app_id=$1 AND job_id=$2 AND version=$6 AND job_id<>app_id RETURNING version", app, job.ID, job.Name, job.Service, command, job.Version).Scan(&job.Version)
		if errors.Is(err, pgx.ErrNoRows) {
			return job, ErrConflict
		}
	}
	if err != nil {
		return job, err
	}
	return job, tx.Commit(ctx)
}

// BeginJobReleaseSwitch serializes the start of a switch with run admission.
func (s *Store) BeginJobReleaseSwitch(ctx context.Context, app, deployment string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var resource string
	if err = tx.QueryRow(ctx, "SELECT id FROM resources WHERE id=$1 FOR UPDATE", app).Scan(&resource); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "UPDATE deployments SET job_switch_started_at=COALESCE(job_switch_started_at,clock_timestamp()) WHERE id=$1 AND app_id=$2 AND state IN ('queued','building','deploying')", deployment, app)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}
