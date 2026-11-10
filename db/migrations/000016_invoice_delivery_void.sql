-- +goose Up
ALTER TABLE invoices
  ADD COLUMN IF NOT EXISTS delivery_type text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS tracking_no text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS void_reason text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS voided_at timestamptz,
  ADD COLUMN IF NOT EXISTS delivered_at timestamptz;

-- +goose Down
ALTER TABLE invoices
  DROP COLUMN IF EXISTS delivered_at,
  DROP COLUMN IF EXISTS voided_at,
  DROP COLUMN IF EXISTS void_reason,
  DROP COLUMN IF EXISTS tracking_no,
  DROP COLUMN IF EXISTS delivery_type;
