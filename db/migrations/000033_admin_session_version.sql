-- +goose Up
ALTER TABLE admin_users ADD COLUMN session_version bigint NOT NULL DEFAULT 0 CHECK (session_version >= 0);

-- +goose Down
ALTER TABLE admin_users DROP COLUMN session_version;
