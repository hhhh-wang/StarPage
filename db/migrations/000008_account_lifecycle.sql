-- +goose Up
CREATE TABLE account_deletion_requests (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  status text NOT NULL CHECK (status IN ('pending', 'canceled', 'completed')),
  reason text NOT NULL DEFAULT '',
  requested_at timestamptz NOT NULL DEFAULT now(),
  scheduled_at timestamptz NOT NULL,
  canceled_at timestamptz,
  completed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX account_deletion_requests_user_idx ON account_deletion_requests (user_id, requested_at DESC);
CREATE UNIQUE INDEX account_deletion_requests_pending_idx ON account_deletion_requests (user_id) WHERE status = 'pending';

CREATE TRIGGER account_deletion_requests_touch_updated_at BEFORE UPDATE ON account_deletion_requests
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS account_deletion_requests;
