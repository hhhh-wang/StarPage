-- +goose Up
CREATE TABLE notification_templates (
  id text PRIMARY KEY,
  name text NOT NULL,
  title text NOT NULL,
  body text NOT NULL,
  link text NOT NULL DEFAULT '',
  kind text NOT NULL DEFAULT 'system',
  created_by text NOT NULL DEFAULT '',
  created_admin_id text NOT NULL DEFAULT '',
  request_key text NOT NULL DEFAULT '',
  request_hash text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX notification_templates_request_key_idx ON notification_templates(created_admin_id, request_key) WHERE request_key <> '';
CREATE TABLE notification_broadcasts (
  id text PRIMARY KEY,
  title text NOT NULL,
  body text NOT NULL,
  link text NOT NULL DEFAULT '',
  audience text NOT NULL CHECK (audience IN ('all', 'active', 'members', 'selected')),
  kind text NOT NULL DEFAULT 'system',
  status text NOT NULL CHECK (status IN ('scheduled', 'sent', 'failed', 'canceled')),
  recipients integer NOT NULL DEFAULT 0,
  channels text[] NOT NULL DEFAULT ARRAY['inapp']::text[],
  user_ids text[] NOT NULL DEFAULT ARRAY[]::text[],
  template_id text NOT NULL DEFAULT '',
  created_by text NOT NULL DEFAULT '',
  created_admin_id text NOT NULL DEFAULT '',
  request_key text NOT NULL DEFAULT '',
  request_hash text NOT NULL DEFAULT '',
  external_queued integer NOT NULL DEFAULT 0,
  external_skipped integer NOT NULL DEFAULT 0,
  error_message text NOT NULL DEFAULT '',
  scheduled_at timestamptz,
  sent_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX notification_broadcasts_request_key_idx ON notification_broadcasts(created_admin_id, request_key) WHERE request_key <> '';
CREATE INDEX notification_broadcasts_due_idx ON notification_broadcasts(scheduled_at) WHERE status = 'scheduled';

-- +goose Down
DROP TABLE notification_broadcasts;
DROP TABLE notification_templates;
