-- +goose Up
CREATE TABLE user_activity_events (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind text NOT NULL,
  source text NOT NULL DEFAULT '',
  occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_activity_events_user_day_idx ON user_activity_events (user_id, occurred_at DESC);
CREATE INDEX user_activity_events_kind_day_idx ON user_activity_events (kind, occurred_at DESC);

-- +goose Down
DROP TABLE IF EXISTS user_activity_events;
