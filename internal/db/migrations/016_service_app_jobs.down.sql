DO $$ BEGIN
  IF EXISTS(SELECT FROM job_runs WHERE job_id<>app_id AND
    (state IN ('queued','running','retry_wait','cancelling') OR cleanup_pending)) THEN
    RAISE EXCEPTION 'cancel service application jobs and finish cleanup before downgrade';
  END IF;
END $$;
DELETE FROM jobs WHERE kind='job-reconcile' AND payload->>'runId' IN (SELECT id FROM job_runs WHERE job_id<>app_id);
DELETE FROM job_runs WHERE job_id<>app_id;
DELETE FROM job_settings WHERE job_id<>app_id;
DROP INDEX deployments_job_switch;
ALTER TABLE deployments DROP COLUMN job_switch_started_at;
DROP INDEX job_runs_definition_history;
DROP INDEX job_runs_active;
CREATE UNIQUE INDEX job_runs_active ON job_runs(app_id)
  WHERE state IN ('queued','running','retry_wait','cancelling') OR cleanup_pending;
ALTER TABLE job_runs DROP COLUMN job_id, DROP COLUMN service, DROP COLUMN command;
DROP INDEX job_settings_app;
ALTER TABLE job_settings DROP CONSTRAINT job_settings_pkey, ADD PRIMARY KEY(app_id),
  DROP COLUMN job_id, DROP COLUMN name, DROP COLUMN service, DROP COLUMN command;
