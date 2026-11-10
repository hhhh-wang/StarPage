-- +goose Up
ALTER TABLE organizations
  ADD COLUMN plan_id text REFERENCES plans(id) ON DELETE SET NULL,
  ADD COLUMN plan_name text NOT NULL DEFAULT '',
  ADD COLUMN plan_expires_at timestamptz;

-- +goose Down
ALTER TABLE organizations
  DROP COLUMN IF EXISTS plan_expires_at,
  DROP COLUMN IF EXISTS plan_name,
  DROP COLUMN IF EXISTS plan_id;
