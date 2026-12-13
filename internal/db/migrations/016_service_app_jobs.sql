ALTER TABLE job_settings ADD COLUMN job_id text, ADD COLUMN name text NOT NULL DEFAULT '',
  ADD COLUMN service text NOT NULL DEFAULT '', ADD COLUMN command jsonb NOT NULL DEFAULT '[]';
UPDATE job_settings SET job_id=app_id;
ALTER TABLE job_settings DROP CONSTRAINT job_settings_pkey, ADD PRIMARY KEY(job_id);
CREATE INDEX job_settings_app ON job_settings(app_id);

ALTER TABLE job_runs ADD COLUMN job_id text, ADD COLUMN service text NOT NULL DEFAULT '',
  ADD COLUMN command jsonb NOT NULL DEFAULT '[]';
DROP INDEX job_runs_active;
CREATE UNIQUE INDEX job_runs_active ON job_runs(app_id,(COALESCE(job_id,app_id)))
  WHERE state IN ('queued','running','retry_wait','cancelling') OR cleanup_pending;
CREATE INDEX job_runs_definition_history ON job_runs(app_id,(COALESCE(job_id,app_id)),created_at DESC,id DESC);

ALTER TABLE deployments ADD COLUMN job_switch_started_at timestamptz;
CREATE INDEX deployments_job_switch ON deployments(app_id,job_switch_started_at)
  WHERE job_switch_started_at IS NOT NULL;
