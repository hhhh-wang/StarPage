-- +goose Up
ALTER TABLE admin_export_jobs
  ADD COLUMN created_admin_id text NOT NULL DEFAULT '',
  ADD COLUMN request_key text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX admin_export_jobs_request_key_idx ON admin_export_jobs(created_admin_id, request_key) WHERE request_key <> '';

-- +goose Down
DROP INDEX admin_export_jobs_request_key_idx;
ALTER TABLE admin_export_jobs DROP COLUMN created_admin_id, DROP COLUMN request_key;
