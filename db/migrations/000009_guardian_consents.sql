-- +goose Up
CREATE TABLE guardian_consents (
  id text PRIMARY KEY,
  minor_user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  guardian_name text NOT NULL,
  guardian_phone citext NOT NULL,
  relationship text NOT NULL CHECK (relationship IN ('parent', 'guardian', 'teacher', 'school')),
  scopes jsonb NOT NULL DEFAULT '[]'::jsonb,
  policy_version text NOT NULL,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked', 'expired')),
  verified_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX guardian_consents_minor_idx ON guardian_consents (minor_user_id, created_at DESC);
CREATE UNIQUE INDEX guardian_consents_active_idx ON guardian_consents (minor_user_id) WHERE status = 'active';

CREATE TRIGGER guardian_consents_touch_updated_at BEFORE UPDATE ON guardian_consents
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS guardian_consents;
