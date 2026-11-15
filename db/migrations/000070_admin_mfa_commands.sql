-- +goose Up
ALTER TABLE application_state ADD COLUMN admin_mfa_projection_version integer NOT NULL DEFAULT 0 CHECK (admin_mfa_projection_version IN (0,1));
ALTER TABLE admin_users ADD COLUMN two_factor_mode text NOT NULL DEFAULT '' CHECK (two_factor_mode IN ('','off','enrollment','totp'));
CREATE TABLE admin_mfa_factors (
  admin_id text PRIMARY KEY REFERENCES admin_users(id) ON DELETE CASCADE,
  ciphertext text NOT NULL DEFAULT '',
  last_counter bigint NOT NULL DEFAULT -1 CHECK (last_counter>=-1),
  required boolean NOT NULL DEFAULT false,
  legacy_config boolean NOT NULL DEFAULT false,
  enrolled_at timestamptz,
  updated_at timestamptz NOT NULL,
  CHECK (ciphertext='' OR ciphertext LIKE 'v1:%'),
  CHECK (NOT legacy_config OR ciphertext='' AND required)
);
CREATE TABLE admin_mfa_enrollments (
  id text PRIMARY KEY,
  admin_id text NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
  ciphertext text NOT NULL,
  token_hash text NOT NULL CHECK (length(token_hash)=64),
  auth_version bigint NOT NULL CHECK (auth_version>=0),
  session_version bigint NOT NULL CHECK (session_version>=0),
  purpose text NOT NULL CHECK (purpose IN ('login','enable','rotate')),
  request_key varchar(100) NOT NULL,
  request_hash text NOT NULL CHECK (length(request_hash)=64),
  status text NOT NULL CHECK (status IN ('pending','consumed','canceled','expired')),
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
  created_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  completed_at timestamptz,
  UNIQUE(admin_id,request_key),
  CHECK (expires_at>created_at),
  CHECK (status<>'pending' OR ciphertext<>'' AND completed_at IS NULL AND attempts<5),
  CHECK (status='pending' OR ciphertext='' AND completed_at IS NOT NULL)
);
CREATE INDEX admin_mfa_enrollments_pending_idx ON admin_mfa_enrollments(admin_id,status,expires_at);
CREATE TABLE admin_authentication_receipts (
  username text NOT NULL,
  request_key varchar(100) NOT NULL,
  input_hash text NOT NULL CHECK (length(input_hash)=64),
  result jsonb NOT NULL CHECK (jsonb_typeof(result)='object'),
  created_at timestamptz NOT NULL,
  PRIMARY KEY(username,request_key)
);
CREATE TABLE admin_mfa_command_receipts (
  admin_id text NOT NULL REFERENCES admin_users(id),
  request_key varchar(100) NOT NULL,
  input_hash text NOT NULL CHECK (length(input_hash)=64),
  operation text NOT NULL CHECK (operation IN ('begin','confirm','disable')),
  result jsonb NOT NULL CHECK (jsonb_typeof(result)='object'),
  created_at timestamptz NOT NULL,
  PRIMARY KEY(admin_id,request_key)
);
ALTER TABLE admin_mfa_factors ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_mfa_factors FORCE ROW LEVEL SECURITY;
ALTER TABLE admin_mfa_enrollments ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_mfa_enrollments FORCE ROW LEVEL SECURITY;
ALTER TABLE admin_authentication_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_authentication_receipts FORCE ROW LEVEL SECURITY;
ALTER TABLE admin_mfa_command_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_mfa_command_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY admin_mfa_factor_scope ON admin_mfa_factors USING (
  admin_id=current_setting('app.identity_subject',true) AND current_setting('app.identity_kind',true)='admin'
) WITH CHECK (admin_id=current_setting('app.identity_subject',true) AND current_setting('app.identity_kind',true)='admin');
CREATE POLICY admin_mfa_enrollment_scope ON admin_mfa_enrollments USING (
  admin_id=current_setting('app.identity_subject',true) AND current_setting('app.identity_kind',true)='admin'
) WITH CHECK (admin_id=current_setting('app.identity_subject',true) AND current_setting('app.identity_kind',true)='admin');
CREATE POLICY admin_mfa_factor_projection ON admin_mfa_factors USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY admin_mfa_enrollment_projection ON admin_mfa_enrollments USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY admin_authentication_scope ON admin_authentication_receipts USING (username=current_setting('app.admin_auth_username',true)) WITH CHECK (username=current_setting('app.admin_auth_username',true));
CREATE POLICY admin_authentication_projection ON admin_authentication_receipts FOR SELECT USING (current_setting('app.repository_projection',true)='1');
CREATE POLICY admin_mfa_command_scope ON admin_mfa_command_receipts USING (
  admin_id=current_setting('app.identity_subject',true) AND current_setting('app.identity_kind',true)='admin'
) WITH CHECK (admin_id=current_setting('app.identity_subject',true) AND current_setting('app.identity_kind',true)='admin');
CREATE POLICY admin_mfa_command_projection ON admin_mfa_command_receipts FOR SELECT USING (current_setting('app.repository_projection',true)='1');
-- +goose StatementBegin
CREATE FUNCTION starpage_admin_mfa_factor_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='UPDATE' AND (OLD.required AND NOT NEW.required OR OLD.legacy_config AND NOT NEW.legacy_config AND NEW.ciphertext='') THEN
    RAISE EXCEPTION 'admin MFA requirement and legacy migration cannot be bypassed';
  END IF;
  IF TG_OP='UPDATE' AND (NEW.ciphertext<>OLD.ciphertext OR NEW.last_counter<OLD.last_counter) AND COALESCE(current_setting('app.admin_mfa_transition',true),'') NOT IN ('enable','disable','backfill') THEN
    RAISE EXCEPTION 'admin MFA secret transition requires an explicit command';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER admin_mfa_factor_guard BEFORE UPDATE ON admin_mfa_factors FOR EACH ROW EXECUTE FUNCTION starpage_admin_mfa_factor_guard();
-- +goose StatementBegin
CREATE FUNCTION starpage_admin_mfa_enrollment_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF (NEW.id,NEW.admin_id,NEW.token_hash,NEW.auth_version,NEW.session_version,NEW.purpose,NEW.request_key,NEW.request_hash,NEW.created_at,NEW.expires_at)
    IS DISTINCT FROM (OLD.id,OLD.admin_id,OLD.token_hash,OLD.auth_version,OLD.session_version,OLD.purpose,OLD.request_key,OLD.request_hash,OLD.created_at,OLD.expires_at)
    OR NEW.attempts<OLD.attempts OR OLD.status<>'pending' AND NEW IS DISTINCT FROM OLD
    OR NEW.status='pending' AND NEW.ciphertext<>OLD.ciphertext THEN
    RAISE EXCEPTION 'original admin MFA enrollment cannot change';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER admin_mfa_enrollment_guard BEFORE UPDATE ON admin_mfa_enrollments FOR EACH ROW EXECUTE FUNCTION starpage_admin_mfa_enrollment_guard();
-- +goose StatementBegin
CREATE FUNCTION starpage_admin_authentication_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  RAISE EXCEPTION 'original administrator authentication receipts are immutable';
END $$;
-- +goose StatementEnd
CREATE TRIGGER admin_authentication_immutable BEFORE UPDATE OR DELETE ON admin_authentication_receipts FOR EACH ROW EXECUTE FUNCTION starpage_admin_authentication_immutable();
CREATE TRIGGER admin_mfa_command_immutable BEFORE UPDATE OR DELETE ON admin_mfa_command_receipts FOR EACH ROW EXECUTE FUNCTION starpage_admin_authentication_immutable();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM admin_mfa_factors WHERE ciphertext<>'' OR required OR legacy_config)
    OR EXISTS(SELECT 1 FROM admin_mfa_enrollments)
    OR EXISTS(SELECT 1 FROM admin_authentication_receipts)
    OR EXISTS(SELECT 1 FROM admin_mfa_command_receipts) THEN
    RAISE EXCEPTION 'administrator MFA downgrade would remove authentication protections and original evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE admin_mfa_command_receipts,admin_authentication_receipts,admin_mfa_enrollments,admin_mfa_factors;
DROP FUNCTION starpage_admin_authentication_immutable();
DROP FUNCTION starpage_admin_mfa_factor_guard();
DROP FUNCTION starpage_admin_mfa_enrollment_guard();
ALTER TABLE admin_users DROP COLUMN two_factor_mode;
ALTER TABLE application_state DROP COLUMN admin_mfa_projection_version;
