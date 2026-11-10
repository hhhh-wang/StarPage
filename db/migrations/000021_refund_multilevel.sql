-- +goose Up
ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS original_amount_cents bigint NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS discount_cents bigint NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS coupon_id text,
  ADD COLUMN IF NOT EXISTS coupon_code text,
  ADD COLUMN IF NOT EXISTS channel_id text,
  ADD COLUMN IF NOT EXISTS channel_code text,
  ADD COLUMN IF NOT EXISTS channel_commission_cents bigint NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS refund_requested_at timestamptz,
  ADD COLUMN IF NOT EXISTS refund_request_reason text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS refund_reviewed_at timestamptz,
  ADD COLUMN IF NOT EXISTS refund_reviewed_by text,
  ADD COLUMN IF NOT EXISTS refund_review_note text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS refund_first_approved_by_id text,
  ADD COLUMN IF NOT EXISTS refund_first_approved_by text,
  ADD COLUMN IF NOT EXISTS refund_first_approved_at timestamptz,
  ADD COLUMN IF NOT EXISTS refund_first_approval_note text NOT NULL DEFAULT '';

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check
  CHECK (status IN ('pending', 'paid', 'refunded', 'closed', 'refund_requested', 'refund_finance_approved'));

-- +goose Down
UPDATE orders SET status = 'paid' WHERE status IN ('refund_requested', 'refund_finance_approved');
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check
  CHECK (status IN ('pending', 'paid', 'refunded', 'closed'));
ALTER TABLE orders
  DROP COLUMN IF EXISTS refund_first_approval_note,
  DROP COLUMN IF EXISTS refund_first_approved_at,
  DROP COLUMN IF EXISTS refund_first_approved_by,
  DROP COLUMN IF EXISTS refund_first_approved_by_id,
  DROP COLUMN IF EXISTS refund_review_note,
  DROP COLUMN IF EXISTS refund_reviewed_by,
  DROP COLUMN IF EXISTS refund_reviewed_at,
  DROP COLUMN IF EXISTS refund_request_reason,
  DROP COLUMN IF EXISTS refund_requested_at,
  DROP COLUMN IF EXISTS channel_commission_cents,
  DROP COLUMN IF EXISTS channel_code,
  DROP COLUMN IF EXISTS channel_id,
  DROP COLUMN IF EXISTS coupon_code,
  DROP COLUMN IF EXISTS coupon_id,
  DROP COLUMN IF EXISTS discount_cents,
  DROP COLUMN IF EXISTS original_amount_cents;
