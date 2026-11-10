-- +goose Up
CREATE TABLE admin_export_jobs (
  id text PRIMARY KEY,
  export_table text NOT NULL,
  status text NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
  file_name text NOT NULL DEFAULT '',
  size_bytes bigint NOT NULL DEFAULT 0,
  artifact_id text,
  error_message text NOT NULL DEFAULT '',
  created_by text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  completed_at timestamptz
);
CREATE INDEX admin_export_jobs_status_idx ON admin_export_jobs (status, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS admin_export_jobs;
