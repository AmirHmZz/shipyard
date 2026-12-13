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

func (s *Store) ServiceJobs(ctx context.Context, app string) ([]model.ServiceJob, error) {
	rows, err := s.Pool.Query(ctx, "SELECT job_id,version,name,service,command FROM job_settings WHERE app_id=$1 AND job_id<>app_id ORDER BY name,job_id", app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []model.ServiceJob{}
	for rows.Next() {
		var job model.ServiceJob
		var command []byte
		if err := rows.Scan(&job.ID, &job.Version, &job.Name, &job.Service, &command); err != nil {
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
		job.ID = uuid.NewString()
		err = tx.QueryRow(ctx, "INSERT INTO job_settings(app_id,job_id,name,service,command) VALUES($1,$2,$3,$4,$5) RETURNING version", app, job.ID, job.Name, job.Service, command).Scan(&job.Version)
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
