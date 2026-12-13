package db

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"shipyard/internal/model"
	"sync"
	"testing"
	"time"
)

func jobStoreFixture(t *testing.T) (*Store, model.Resource, model.Release) {
	t.Helper()
	return jobStoreFixtureFor(t, model.App{Workload: "job", Engine: "compose", JobService: "task"})
}

func jobStoreFixtureFor(t *testing.T, spec model.App) (*Store, model.Resource, model.Release) {
	t.Helper()
	s := testStore(t)
	ctx := context.Background()
	data, _ := json.Marshal(spec)
	app, err := s.Save(ctx, "", model.ResourceInput{Kind: "application", Name: "job", Data: data})
	if err != nil {
		t.Fatal(err)
	}
	d := uuid.NewString()
	if _, err = s.Pool.Exec(ctx, "INSERT INTO deployments(id,app_id,snapshot) VALUES($1,$2,$3)", d, app.ID, []byte{}); err != nil {
		t.Fatal(err)
	}
	release := model.Release{ID: uuid.NewString(), AppID: app.ID, DeploymentID: d, App: spec}
	if err = s.SaveRelease(ctx, release); err != nil {
		t.Fatal(err)
	}
	if err = s.Activate(ctx, release); err != nil {
		t.Fatal(err)
	}
	return s, app, release
}

func TestServiceJobReleaseSwitchAndIndependentRunSlots(t *testing.T) {
	s, app, release := jobStoreFixtureFor(t, model.App{Workload: "service", Source: "compose", Engine: "compose"})
	ctx := context.Background()
	refresh, err := s.SaveServiceJob(ctx, app.ID, model.ServiceJob{Name: "Refresh", Service: "api", Command: []string{"refresh", "--all"}})
	if err != nil {
		t.Fatal(err)
	}
	backup, err := s.SaveServiceJob(ctx, app.ID, model.ServiceJob{Name: "Backup", Service: "api", Command: []string{"backup"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE app_runtime SET status='stopped' WHERE app_id=$1", app.ID); err != nil {
		t.Fatal(err)
	}
	first, err := s.QueueJobRun(ctx, app.ID, "operator", "same-client-key", refresh.ID)
	if err != nil || first.ReleaseID != release.ID || first.Command[0] != "refresh" {
		t.Fatal(first, err)
	}
	second, err := s.QueueJobRun(ctx, app.ID, "operator", "same-client-key", backup.ID)
	if err != nil || first.ID == second.ID {
		t.Fatal(second, err)
	}
	if _, err = s.QueueJobRun(ctx, app.ID, "operator", "", refresh.ID); err == nil {
		t.Fatal("overlapping run admitted")
	}
	settings, err := s.JobSettings(ctx, app.ID, refresh.ID)
	if err != nil {
		t.Fatal(err)
	}
	settings.Enabled, settings.Cron = true, "* * * * *"
	if _, err = s.SaveJobSettings(ctx, app.ID, settings, refresh.ID); err != nil {
		t.Fatal(err)
	}
	next := release
	next.ID = uuid.NewString()
	next.DeploymentID = next.ID
	if _, err = s.Pool.Exec(ctx, "INSERT INTO deployments(id,app_id,snapshot) VALUES($1,$2,$3)", next.ID, app.ID, []byte{}); err != nil {
		t.Fatal(err)
	}
	if err = s.BeginJobReleaseSwitch(ctx, app.ID, next.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.QueueJobRun(ctx, app.ID, "operator", "", backup.ID); !errors.Is(err, ErrJobReleaseSwitch) {
		t.Fatal("manual start was not fenced", err)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE job_settings SET next_due=(SELECT job_switch_started_at FROM deployments WHERE id=$1) WHERE job_id=$2", next.ID, refresh.ID); err != nil {
		t.Fatal(err)
	}
	for _, run := range []model.JobRun{first, second} {
		if err = s.CancelJobRun(ctx, app.ID, run.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.SaveRelease(ctx, next); err != nil {
		t.Fatal(err)
	}
	if err = s.Activate(ctx, next); err != nil {
		t.Fatal(err)
	}
	// The switch can finish between scheduler polls. Its due occurrence is
	// still skipped after the new release has become current.
	if err = s.DispatchJobSchedules(ctx, false); err != nil {
		t.Fatal(err)
	}
	runs, err := s.JobRuns(ctx, app.ID, "", refresh.ID)
	if err != nil || len(runs) != 2 || runs[0].State != "skipped" || runs[0].Error != "Skipped: application is switching releases" {
		t.Fatal(runs, err)
	}
	newRun, err := s.QueueJobRun(ctx, app.ID, "operator", "", backup.ID)
	if err != nil || newRun.ReleaseID != next.ID {
		t.Fatal(newRun, err)
	}
	if err = ApplyMigrations(ctx, s.Pool, 15, true); err == nil {
		t.Fatal("downgrade accepted while a service job was active")
	}
	if err = s.CancelJobRun(ctx, app.ID, newRun.ID); err != nil {
		t.Fatal(err)
	}
	if err = ApplyMigrations(ctx, s.Pool, 15, true); err != nil {
		t.Fatal(err)
	}
	if active, err := s.Active(ctx, app.ID); err != nil || active.ID != next.ID {
		t.Fatal("downgrade did not preserve the current service release", active.ID, err)
	}
}
func TestJobSingleRunIdempotencyAndPolicySnapshot(t *testing.T) {
	s, app, release := jobStoreFixture(t)
	ctx := context.Background()
	p := model.DefaultJobSettings()
	p.Retries = 2
	saved, err := s.SaveJobSettings(ctx, app.ID, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveJobSettings(ctx, app.ID, p); !errors.Is(err, ErrConflict) {
		t.Fatal("stale initial save accepted", err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := []model.JobRun{}
	failures := []error{}
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := s.QueueJobRun(ctx, app.ID, "operator", uuid.NewString())
			mu.Lock()
			defer mu.Unlock()
			if e != nil {
				failures = append(failures, e)
			} else {
				success = append(success, r)
			}
		}()
	}
	wg.Wait()
	if len(success) != 1 || len(failures) != 7 {
		t.Fatal(len(success), failures)
	}
	for _, e := range failures {
		var busy *JobBusyError
		if !errors.As(e, &busy) || busy.RunID != success[0].ID {
			t.Fatal(e)
		}
	}
	if success[0].ReleaseID != release.ID || success[0].Policy.Retries != 2 {
		t.Fatal(success[0])
	}
	var jobs int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE kind='job-reconcile'").Scan(&jobs); err != nil || jobs != 1 {
		t.Fatal("run and queue were not committed together", jobs, err)
	}
	saved.Retries = 0
	if _, err = s.SaveJobSettings(ctx, app.ID, saved); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Pool.Exec(ctx, "UPDATE job_runs SET state='retry_wait' WHERE id=$1", success[0].ID)
	if _, err = s.QueueJobRun(ctx, app.ID, "operator", "busy"); err == nil {
		t.Fatal("retry wait released concurrency slot")
	}
	if err = s.CancelJobRun(ctx, app.ID, success[0].ID); err != nil {
		t.Fatal(err)
	}
	r, err := s.QueueJobRun(ctx, app.ID, "operator", "same-request")
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.QueueJobRun(ctx, app.ID, "operator", "same-request")
	if err != nil || again.ID != r.ID {
		t.Fatal("idempotency failed", again, err)
	}
	if r.Policy.Retries != 0 {
		t.Fatal("new policy not applied")
	}
	_, _ = s.Pool.Exec(ctx, "UPDATE job_runs SET state='failed',cleanup_pending=true WHERE id=$1", r.ID)
	if _, err = s.QueueJobRun(ctx, app.ID, "operator", "pending-cleanup"); err == nil {
		t.Fatal("pending cleanup released the execution slot")
	}
}
func TestJobScheduleMissedBusyAndCursor(t *testing.T) {
	s, app, _ := jobStoreFixture(t)
	ctx := context.Background()
	p := model.DefaultJobSettings()
	p.Enabled = true
	p.Cron = "* * * * *"
	p, err := s.SaveJobSettings(ctx, app.ID, p)
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(-time.Second)
	if _, err = s.Pool.Exec(ctx, "UPDATE job_settings SET next_due=$2 WHERE app_id=$1", app.ID, due); err != nil {
		t.Fatal(err)
	}
	if err = s.DispatchJobSchedules(ctx, false); err != nil {
		t.Fatal(err)
	}
	runs, err := s.JobRuns(ctx, app.ID, "")
	if err != nil || len(runs) != 1 || runs[0].State != "queued" {
		t.Fatal(runs, err)
	}
	if err = s.DispatchJobSchedules(ctx, false); err != nil {
		t.Fatal(err)
	}
	runs, _ = s.JobRuns(ctx, app.ID, "")
	if len(runs) != 1 {
		t.Fatal("duplicate dispatch")
	}
	_, _ = s.Pool.Exec(ctx, "UPDATE job_settings SET next_due=$2 WHERE app_id=$1", app.ID, due.Add(-time.Minute))
	if err = s.DispatchJobSchedules(ctx, false); err != nil {
		t.Fatal(err)
	}
	runs, _ = s.JobRuns(ctx, app.ID, "")
	if len(runs) != 2 || runs[0].State != "skipped" {
		t.Fatal(runs)
	}
	_ = s.CancelJobRun(ctx, app.ID, runs[1].ID)
	_, _ = s.Pool.Exec(ctx, "UPDATE job_settings SET next_due=now()-interval '1 day',checked_at=now()-interval '1 day' WHERE app_id=$1", app.ID)
	if err = s.DispatchJobSchedules(ctx, true); err != nil {
		t.Fatal(err)
	}
	runs, _ = s.JobRuns(ctx, app.ID, "")
	if len(runs) != 3 || runs[0].State != "skipped" || runs[0].Error != "Skipped missed schedule window" {
		t.Fatal(runs)
	}
	p.Enabled = false
	if _, err = s.SaveJobSettings(ctx, app.ID, p); err != nil {
		t.Fatal(err)
	}
	settings, _ := s.JobSettings(ctx, app.ID)
	if settings.NextDue != nil {
		t.Fatal("disabled schedule retained cursor")
	}
}
func TestJobWorkloadImmutabilityAndMaintenance(t *testing.T) {
	s, app, _ := jobStoreFixture(t)
	ctx := context.Background()
	if _, err := s.Save(ctx, app.ID, model.ResourceInput{Kind: "application", Name: app.Name, Version: app.Version, Data: json.RawMessage(`{"workload":"service"}`)}); err == nil {
		t.Fatal("workload changed")
	}
	_, _ = s.Pool.Exec(ctx, "UPDATE settings SET value='true' WHERE key='maintenance'")
	if _, err := s.QueueJobRun(ctx, app.ID, "operator", ""); err == nil {
		t.Fatal("run admitted during maintenance")
	}
	allowed, err := s.JobExecutionAllowed(ctx)
	if err != nil || allowed {
		t.Fatalf("ordinary maintenance must pause starts: allowed=%v, error=%v", allowed, err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO settings(key,value) VALUES ($1,jsonb_build_object(
		'state','waiting','maintenanceEntered',true,'drainDeadline',now()+interval '15 minutes'))`, PlatformUpdateKey); err != nil {
		t.Fatal(err)
	}
	allowed, err = s.JobExecutionAllowed(ctx)
	if err != nil || !allowed {
		t.Fatalf("update drain must allow admitted Jobs: allowed=%v, error=%v", allowed, err)
	}
	if _, err = s.QueueJobRun(ctx, app.ID, "operator", ""); err == nil {
		t.Fatal("update drain admitted a new Job")
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE settings SET value=value||jsonb_build_object('drainDeadline',now()-interval '1 second') WHERE key=$1`, PlatformUpdateKey); err != nil {
		t.Fatal(err)
	}
	allowed, err = s.JobExecutionAllowed(ctx)
	if err != nil || allowed {
		t.Fatalf("expired drain must pause starts: allowed=%v, error=%v", allowed, err)
	}
}

func TestIdempotentJobRunWithOneConnection(t *testing.T) {
	s, app, _ := jobStoreFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	run, err := s.QueueJobRun(ctx, app.ID, "operator", "same-request")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, "INSERT INTO job_attempts(run_id,number,container) VALUES($1,1,'first-attempt')", run.ID); err != nil {
		t.Fatal(err)
	}
	config := s.Pool.Config()
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	limited := &Store{Pool: pool, Vault: s.Vault}
	replayed, err := limited.QueueJobRun(ctx, app.ID, "operator", "same-request")
	if err != nil || replayed.ID != run.ID || len(replayed.Attempts) != 1 {
		t.Fatalf("idempotent replay did not return the existing run with its attempt: %+v, %v", replayed, err)
	}
}
