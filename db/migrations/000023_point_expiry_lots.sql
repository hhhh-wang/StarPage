-- +goose Up
ALTER TABLE point_accounts
  ADD COLUMN IF NOT EXISTS lots jsonb NOT NULL DEFAULT '[]',
  ADD COLUMN IF NOT EXISTS expiring_soon bigint NOT NULL DEFAULT 0 CHECK (expiring_soon >= 0);

-- +goose Down
ALTER TABLE point_accounts
  DROP COLUMN IF EXISTS expiring_soon,
  DROP COLUMN IF EXISTS lots;
