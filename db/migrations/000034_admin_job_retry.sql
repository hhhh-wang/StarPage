-- +goose Up
ALTER TABLE generation_jobs ADD COLUMN retry_of text NOT NULL DEFAULT '', ADD COLUMN retry_request_key text NOT NULL DEFAULT '', ADD COLUMN retry_admin_id text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX generation_jobs_retry_request_key_uidx ON generation_jobs (retry_request_key) WHERE retry_request_key <> '';

-- +goose Down
DROP INDEX generation_jobs_retry_request_key_uidx;
ALTER TABLE generation_jobs DROP COLUMN retry_of, DROP COLUMN retry_request_key, DROP COLUMN retry_admin_id;
