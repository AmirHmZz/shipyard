package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"shipyard/internal/model"
	"time"
)

const ActiveJobStates = "('queued','running','retry_wait','cancelling')"
const JobRunPageSize = 50
const PlatformUpdateKey = "platform-update"

// JobExecutionAllowed permits admitted runs to drain while scheduling is paused.
func (s *Store) JobExecutionAllowed(ctx context.Context) (bool, error) {
	var allowed bool
	err := s.Pool.QueryRow(ctx, `SELECT NOT COALESCE((SELECT value::boolean FROM settings WHERE key='maintenance'),false)
		OR COALESCE((SELECT value->>'state'='waiting' AND value->>'maintenanceEntered'='true'
			AND (value->>'drainDeadline')::timestamptz > now() FROM settings WHERE key=$1),false)`, PlatformUpdateKey).Scan(&allowed)
	return allowed, err
}

type JobBusyError struct{ RunID string }

func (e *JobBusyError) Error() string { return "Job is busy; active run: " + e.RunID }

func scanJobSettings(row pgx.Row) (model.JobSettings, error) {
	s := model.DefaultJobSettings()
	err := row.Scan(&s.Version, &s.Enabled, &s.Cron, &s.Timezone, &s.TimeoutSeconds, &s.Retries, &s.RetryDelaySeconds, &s.NextDue)
	s.Preview(time.Now())
	return s, err
}

const jobSettingsColumns = "version,enabled,cron,timezone,timeout_seconds,retries,retry_delay_seconds,next_due"

func (s *Store) JobSettings(ctx context.Context, app string, jobIDs ...string) (model.JobSettings, error) {
	job := jobScope(app, jobIDs)
	p, err := scanJobSettings(s.Pool.QueryRow(ctx, "SELECT "+jobSettingsColumns+" FROM job_settings WHERE app_id=$1 AND job_id=$2", app, job))
	if job == app && errors.Is(err, pgx.ErrNoRows) {
		return model.DefaultJobSettings(), nil
	}
	return p, err
}
func (s *Store) SaveJobSettings(ctx context.Context, app string, p model.JobSettings, jobIDs ...string) (model.JobSettings, error) {
	job := jobScope(app, jobIDs)
	if err := p.Validate(); err != nil {
		return p, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return p, err
	}
	defer tx.Rollback(ctx)
	if err = lockJobApp(ctx, tx, app, job == app); err != nil {
		return p, err
	}
	if p.Enabled {
		var ready bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app_runtime WHERE app_id=$1)", app).Scan(&ready); err != nil {
			return p, err
		}
		if !ready {
			return p, errors.New("deploy a Job release before enabling its schedule")
		}
	}
	p.NextDue = nil
	if p.Enabled {
		schedule, _ := p.Schedule()
		next := schedule.Next(time.Now())
		p.NextDue = &next
	}
	if p.Version == 0 && job != app {
		return p, ErrConflict
	}
	if p.Version == 0 {
		tag, e := tx.Exec(ctx, "INSERT INTO job_settings(app_id,job_id,enabled,cron,timezone,timeout_seconds,retries,retry_delay_seconds,next_due) VALUES($1,$1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING", app, p.Enabled, p.Cron, p.Timezone, p.TimeoutSeconds, p.Retries, p.RetryDelaySeconds, p.NextDue)
		err = e
		if err == nil && tag.RowsAffected() != 1 {
			return p, ErrConflict
		}
		if err != nil {
			return p, err
		}
		var version int64
		err = tx.QueryRow(ctx, "SELECT version FROM job_settings WHERE app_id=$1 AND job_id=$1", app).Scan(&version)
		if version != 1 {
			return p, ErrConflict
		}
	} else {
		tag, e := tx.Exec(ctx, "UPDATE job_settings SET version=version+1,enabled=$2,cron=$3,timezone=$4,timeout_seconds=$5,retries=$6,retry_delay_seconds=$7,next_due=$8,checked_at=now() WHERE app_id=$1 AND version=$9 AND job_id=$10", app, p.Enabled, p.Cron, p.Timezone, p.TimeoutSeconds, p.Retries, p.RetryDelaySeconds, p.NextDue, p.Version, job)
		if e != nil {
			return p, e
		}
		if tag.RowsAffected() != 1 {
			return p, ErrConflict
		}
	}
	if err != nil {
		return p, err
	}
	p.Version++
	p.Preview(time.Now())
	return p, tx.Commit(ctx)
}
func lockJobApp(ctx context.Context, tx pgx.Tx, app string, standalone ...bool) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('resource-tree',0))"); err != nil {
		return err
	}
	if err := CheckMCPWrite(ctx, tx); err != nil {
		return err
	}
	var maintenance bool
	if err := tx.QueryRow(ctx, "SELECT COALESCE((SELECT value::text='true' FROM settings WHERE key='maintenance'),false)").Scan(&maintenance); err != nil {
		return err
	}
	if maintenance {
		return errors.New("Shipyard is in maintenance mode")
	}
	var data []byte
	if err := tx.QueryRow(ctx, "SELECT data FROM resources WHERE id=$1 AND kind='application' FOR UPDATE", app).Scan(&data); err != nil {
		return err
	}
	var a model.App
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	if a.PreviewOf != "" || (len(standalone) != 0 && standalone[0] != a.IsJob()) {
		return errors.New("Application does not support this job operation")
	}
	var deleting bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM resources WHERE (id=$1 OR id=$2) AND data->>'deleting'='true')", app, a.ServerID).Scan(&deleting); err != nil {
		return err
	}
	if deleting {
		return ErrDeleting
	}
	return nil
}
func (s *Store) QueueJobRun(ctx context.Context, app, actor, key string, jobIDs ...string) (model.JobRun, error) {
	job := jobScope(app, jobIDs)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return model.JobRun{}, err
	}
	defer tx.Rollback(ctx)
	if err = lockJobApp(ctx, tx, app, job == app); err != nil {
		return model.JobRun{}, err
	}
	if key != "" {
		key = "manual:" + job + ":" + key
		var id string
		err = tx.QueryRow(ctx, "SELECT id FROM job_runs WHERE dedupe=$1", key).Scan(&id)
		if err == nil {
			return readJobRun(ctx, tx, app, id)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return model.JobRun{}, err
		}
	}
	p, err := scanJobSettings(tx.QueryRow(ctx, "SELECT "+jobSettingsColumns+" FROM job_settings WHERE app_id=$1 AND job_id=$2", app, job))
	if job == app && errors.Is(err, pgx.ErrNoRows) {
		p = model.DefaultJobSettings()
	} else if err != nil {
		return model.JobRun{}, err
	}
	run, err := insertJobRun(ctx, tx, app, job, actor, key, "manual", p, false, nil)
	if err != nil {
		return run, err
	}
	return run, tx.Commit(ctx)
}
func insertJobRun(ctx context.Context, tx pgx.Tx, app, job, actor, key, trigger string, p model.JobSettings, skip bool, due *time.Time) (model.JobRun, error) {
	r := model.JobRun{ID: uuid.NewString(), AppID: app, JobID: job, Actor: actor, State: "queued", Trigger: trigger, Policy: p, CreatedAt: time.Now(), Attempts: []model.JobAttempt{}}
	if job != app {
		var command []byte
		if err := tx.QueryRow(ctx, "SELECT service,command FROM job_settings WHERE app_id=$1 AND job_id=$2", app, job).Scan(&r.Service, &command); err != nil {
			return r, err
		}
		if err := json.Unmarshal(command, &r.Command); err != nil {
			return r, err
		}
		var switching bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deployments WHERE app_id=$1
			AND job_switch_started_at IS NOT NULL AND
			(state IN ('queued','building','deploying') OR $2::timestamptz BETWEEN job_switch_started_at AND updated_at))`, app, due).Scan(&switching); err != nil {
			return r, err
		}
		if switching {
			if trigger == "manual" {
				return r, ErrJobReleaseSwitch
			}
			skip = true
			r.Error = "Skipped: application is switching releases"
		}
	}
	err := tx.QueryRow(ctx, "SELECT release_id FROM app_runtime WHERE app_id=$1", app).Scan(&r.ReleaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, errors.New("deploy an application release before running the job")
	}
	if err != nil {
		return r, err
	}
	var active string
	err = tx.QueryRow(ctx, "SELECT id FROM job_runs WHERE app_id=$1 AND COALESCE(job_id,app_id)=$2 AND (state IN "+ActiveJobStates+" OR cleanup_pending)", app, job).Scan(&active)
	if err == nil {
		if trigger == "manual" {
			return r, &JobBusyError{active}
		}
		skip = true
		if r.Error == "" {
			r.Error = "Skipped: another run is active"
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return r, err
	}
	if skip {
		r.State = "skipped"
		r.FinishedAt = &r.CreatedAt
		if r.Error == "" {
			r.Error = "Skipped missed schedule window"
		}
	}
	policy, _ := json.Marshal(p)
	command, _ := json.Marshal(r.Command)
	_, err = tx.Exec(ctx, "INSERT INTO job_runs(id,app_id,release_id,state,trigger,actor,dedupe,policy,finished_at,error,job_id,service,command) VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,''),$8,$9,$10,NULLIF($11,$2),$12,$13)", r.ID, app, r.ReleaseID, r.State, trigger, actor, key, policy, r.FinishedAt, r.Error, job, r.Service, command)
	if err == nil && !skip {
		_, err = tx.Exec(ctx, "INSERT INTO jobs(id,kind,resource_id,payload,dedupe) VALUES($1,'job-reconcile',$2,jsonb_build_object('runId',$3::text),$4)", "job-reconcile-"+r.ID, app, r.ID, "job-run:"+r.ID)
	}
	return r, err
}

const runColumns = "id,app_id,release_id,state,trigger,actor,policy,created_at,finished_at,retry_at,error,cleanup_pending,COALESCE(job_id,app_id),service,command"

func scanJobRun(row pgx.Row) (model.JobRun, error) {
	var r model.JobRun
	var policy, command []byte
	err := row.Scan(&r.ID, &r.AppID, &r.ReleaseID, &r.State, &r.Trigger, &r.Actor, &policy, &r.CreatedAt, &r.FinishedAt, &r.RetryAt, &r.Error, &r.CleanupPending, &r.JobID, &r.Service, &command)
	if err == nil {
		err = json.Unmarshal(policy, &r.Policy)
	}
	if err == nil {
		err = json.Unmarshal(command, &r.Command)
	}
	r.Attempts = []model.JobAttempt{}
	return r, err
}
func (s *Store) JobRun(ctx context.Context, app, id string) (model.JobRun, error) {
	return readJobRun(ctx, s.Pool, app, id)
}

func readJobRun(ctx context.Context, reader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, app, id string) (model.JobRun, error) {
	r, err := scanJobRun(reader.QueryRow(ctx, "SELECT "+runColumns+" FROM job_runs WHERE app_id=$1 AND id=$2", app, id))
	if err != nil {
		return r, err
	}
	rows, err := reader.Query(ctx, "SELECT number,container,state,started_at,deadline,finished_at,exit_code,log_bytes,log_lines,logs_complete,cleaned FROM job_attempts WHERE run_id=$1 ORDER BY number", id)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var a model.JobAttempt
		if err = rows.Scan(&a.Number, &a.Container, &a.State, &a.StartedAt, &a.Deadline, &a.FinishedAt, &a.ExitCode, &a.LogBytes, &a.LogLines, &a.LogsComplete, &a.Cleaned); err != nil {
			return r, err
		}
		r.Attempts = append(r.Attempts, a)
	}
	return r, rows.Err()
}

// JobRuns includes one lookahead row when there is another page.
func (s *Store) JobRuns(ctx context.Context, app, before string, jobIDs ...string) ([]model.JobRun, error) {
	job := jobScope(app, jobIDs)
	rows, err := s.Pool.Query(ctx, "SELECT "+runColumns+" FROM job_runs WHERE app_id=$1 AND COALESCE(job_id,app_id)=$4 AND ($2='' OR (created_at,id)<(SELECT created_at,id FROM job_runs WHERE id=$2 AND app_id=$1 AND COALESCE(job_id,app_id)=$4)) ORDER BY created_at DESC,id DESC LIMIT $3", app, before, JobRunPageSize+1, job)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.JobRun{}
	for rows.Next() {
		r, e := scanJobRun(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) ActiveJobRun(ctx context.Context, app string, jobIDs ...string) (*model.JobRun, error) {
	job := jobScope(app, jobIDs)
	var id string
	err := s.Pool.QueryRow(ctx, "SELECT id FROM job_runs WHERE app_id=$1 AND COALESCE(job_id,app_id)=$2 AND (state IN "+ActiveJobStates+" OR cleanup_pending)", app, job).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r, err := s.JobRun(ctx, app, id)
	return &r, err
}
func (s *Store) JobEvents(ctx context.Context, run string, after int64) ([]model.JobRunEvent, error) {
	rows, err := s.Pool.Query(ctx, "SELECT id,run_id,attempt,message,created_at FROM job_run_events WHERE run_id=$1 AND id>$2 ORDER BY id LIMIT 500", run, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.JobRunEvent{}
	for rows.Next() {
		var e model.JobRunEvent
		if err = rows.Scan(&e.ID, &e.RunID, &e.Attempt, &e.Message, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (s *Store) CancelJobRun(ctx context.Context, app, id string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := CheckMCPWrite(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE job_runs SET state=CASE WHEN state IN ('queued','retry_wait') THEN 'cancelled' ELSE 'cancelling' END,finished_at=CASE WHEN state IN ('queued','retry_wait') THEN now() ELSE finished_at END,cleanup_pending=EXISTS(SELECT 1 FROM job_attempts WHERE run_id=$2 AND NOT cleaned) WHERE app_id=$1 AND id=$2 AND state IN "+ActiveJobStates, app, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DispatchJobSchedules atomically advances cursors and reserves execution slots.
func (s *Store) DispatchJobSchedules(ctx context.Context, startup bool) error {
	rows, err := s.Pool.Query(ctx, "SELECT app_id,job_id FROM job_settings WHERE enabled")
	if err != nil {
		return err
	}
	type scheduleID struct{ app, job string }
	ids := []scheduleID{}
	for rows.Next() {
		var id scheduleID
		if err = rows.Scan(&id.app, &id.job); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var failures []error
	for _, id := range ids {
		if err = s.dispatchJobSchedule(ctx, id.app, id.job, startup); err != nil && !errors.Is(err, ErrDeleting) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
func (s *Store) dispatchJobSchedule(ctx context.Context, app, job string, startup bool) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockJobApp(ctx, tx, app, job == app); err != nil {
		return err
	}
	p, err := scanJobSettings(tx.QueryRow(ctx, "SELECT "+jobSettingsColumns+" FROM job_settings WHERE app_id=$1 AND job_id=$2 AND enabled FOR UPDATE", app, job))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now := time.Now()
	var checked time.Time
	if err = tx.QueryRow(ctx, "SELECT checked_at FROM job_settings WHERE app_id=$1 AND job_id=$2", app, job).Scan(&checked); err != nil {
		return err
	}
	if p.NextDue != nil && !p.NextDue.After(now) {
		key := fmt.Sprintf("schedule:%s:%d:%d", job, p.Version, p.NextDue.Unix())
		if _, err = insertJobRun(ctx, tx, app, job, "scheduler", key, "schedule", p, startup || now.Sub(checked) > 75*time.Second, p.NextDue); err != nil {
			return err
		}
		schedule, e := p.Schedule()
		if e != nil {
			return e
		}
		next := schedule.Next(now)
		p.NextDue = &next
	}
	_, err = tx.Exec(ctx, "UPDATE job_settings SET next_due=$2,checked_at=$3 WHERE app_id=$1 AND job_id=$4", app, p.NextDue, now, job)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
