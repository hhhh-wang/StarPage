-- +goose Up
ALTER TABLE invites
  ADD COLUMN IF NOT EXISTS id text,
  ADD COLUMN IF NOT EXISTS device text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS ip text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS user_agent text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS risk text NOT NULL DEFAULT 'low',
  ADD COLUMN IF NOT EXISTS reason text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS reviewed_by text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS reviewed_at timestamptz;

UPDATE invites SET id = 'inv_' || md5(code) WHERE id IS NULL;
ALTER TABLE invites ALTER COLUMN id SET NOT NULL;
ALTER TABLE invites DROP CONSTRAINT IF EXISTS invites_pkey;
ALTER TABLE invites ADD CONSTRAINT invites_pkey PRIMARY KEY (id);
ALTER TABLE invites ADD CONSTRAINT invites_code_key UNIQUE (code);
ALTER TABLE invites DROP CONSTRAINT IF EXISTS invites_status_check;
ALTER TABLE invites ADD CONSTRAINT invites_status_check
  CHECK (status IN ('created', 'accepted', 'expired', 'blocked', 'frozen'));
ALTER TABLE invites DROP CONSTRAINT IF EXISTS invites_risk_check;
ALTER TABLE invites ADD CONSTRAINT invites_risk_check
  CHECK (risk IN ('low', 'medium', 'high'));
CREATE INDEX IF NOT EXISTS invites_status_idx ON invites (status, created_at DESC);

ALTER TABLE activity_signups
  ADD COLUMN IF NOT EXISTS name text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS note text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();

UPDATE activity_signups SET name = contact WHERE name = '';
CREATE INDEX IF NOT EXISTS activity_signups_review_idx
  ON activity_signups (activity_id, status, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS activity_signups_review_idx;
ALTER TABLE activity_signups
  DROP COLUMN IF EXISTS updated_at,
  DROP COLUMN IF EXISTS note,
  DROP COLUMN IF EXISTS name;

DROP INDEX IF EXISTS invites_status_idx;
ALTER TABLE invites DROP CONSTRAINT IF EXISTS invites_risk_check;
ALTER TABLE invites DROP CONSTRAINT IF EXISTS invites_status_check;
UPDATE invites SET status = 'blocked' WHERE status = 'frozen';
ALTER TABLE invites ADD CONSTRAINT invites_status_check
  CHECK (status IN ('created', 'accepted', 'expired', 'blocked'));
ALTER TABLE invites DROP CONSTRAINT IF EXISTS invites_code_key;
ALTER TABLE invites DROP CONSTRAINT IF EXISTS invites_pkey;
ALTER TABLE invites ADD CONSTRAINT invites_pkey PRIMARY KEY (code);
ALTER TABLE invites
  DROP COLUMN IF EXISTS reviewed_at,
  DROP COLUMN IF EXISTS reviewed_by,
  DROP COLUMN IF EXISTS reason,
  DROP COLUMN IF EXISTS risk,
  DROP COLUMN IF EXISTS user_agent,
  DROP COLUMN IF EXISTS ip,
  DROP COLUMN IF EXISTS device,
  DROP COLUMN IF EXISTS id;
