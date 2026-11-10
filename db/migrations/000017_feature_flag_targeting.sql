-- +goose Up
ALTER TABLE feature_flags
  ADD COLUMN tenant_ids text[] NOT NULL DEFAULT '{}',
  ADD COLUMN environments text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE feature_flags
  DROP COLUMN IF EXISTS environments,
  DROP COLUMN IF EXISTS tenant_ids;
