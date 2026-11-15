-- +goose Up
ALTER TABLE application_state ADD COLUMN identity_projection_version integer NOT NULL DEFAULT 0 CHECK (identity_projection_version IN (0,1));
ALTER TABLE users
  ADD COLUMN channel_id text NOT NULL DEFAULT '',
  ADD COLUMN export_watermark text NOT NULL DEFAULT '',
  ADD COLUMN rate_limited_until timestamptz,
  ADD COLUMN rate_limit_reason text NOT NULL DEFAULT '',
  ADD COLUMN auth_version bigint NOT NULL DEFAULT 0 CHECK (auth_version >= 0);
ALTER TABLE organizations ADD COLUMN minor_policy jsonb, ADD COLUMN auth_version bigint NOT NULL DEFAULT 0 CHECK (auth_version >= 0);
ALTER TABLE admin_users ADD COLUMN last_login_ip_text text NOT NULL DEFAULT '', ADD COLUMN auth_version bigint NOT NULL DEFAULT 0 CHECK (auth_version >= 0);
ALTER TABLE org_admins ADD COLUMN auth_version bigint NOT NULL DEFAULT 0 CHECK (auth_version >= 0);
ALTER TABLE org_members
  ADD COLUMN guardian_name text NOT NULL DEFAULT '',
  ADD COLUMN guardian_phone text NOT NULL DEFAULT '',
  ADD COLUMN guardian_relation text NOT NULL DEFAULT '',
  ADD COLUMN auth_version bigint NOT NULL DEFAULT 0 CHECK (auth_version >= 0);

ALTER TABLE sessions
  ADD COLUMN principal_kind text NOT NULL DEFAULT '' CHECK (principal_kind IN ('','user','admin','org_admin','org_user')),
  ADD COLUMN organization_id text REFERENCES organizations(id),
  ADD COLUMN access_jti text NOT NULL DEFAULT '',
  ADD COLUMN refresh_jti text NOT NULL DEFAULT '',
  ADD COLUMN ip_text text NOT NULL DEFAULT '',
  ADD COLUMN auth_version bigint NOT NULL DEFAULT 0 CHECK (auth_version >= 0),
  ADD COLUMN organization_auth_version bigint NOT NULL DEFAULT 0 CHECK (organization_auth_version >= 0),
  ADD COLUMN member_auth_version bigint NOT NULL DEFAULT 0 CHECK (member_auth_version >= 0),
  ADD CONSTRAINT sessions_principal_check CHECK (principal_kind = '' OR
    (principal_kind = 'user' AND user_id IS NOT NULL AND admin_id IS NULL AND org_admin_id IS NULL AND token_type = 'access') OR
    (principal_kind = 'admin' AND user_id IS NULL AND admin_id IS NOT NULL AND org_admin_id IS NULL AND organization_id IS NULL AND token_type = 'admin') OR
    (principal_kind = 'org_admin' AND user_id IS NULL AND admin_id IS NULL AND org_admin_id IS NOT NULL AND organization_id IS NOT NULL AND token_type = 'org') OR
    (principal_kind = 'org_user' AND user_id IS NOT NULL AND admin_id IS NULL AND org_admin_id IS NULL AND organization_id IS NOT NULL AND token_type = 'org'));
CREATE UNIQUE INDEX sessions_access_jti_idx ON sessions(access_jti) WHERE access_jti <> '';
CREATE UNIQUE INDEX sessions_refresh_jti_idx ON sessions(refresh_jti) WHERE refresh_jti <> '';
CREATE INDEX sessions_organization_idx ON sessions(organization_id,principal_kind,revoked_at,expires_at);

CREATE TABLE identity_login_aliases (
  kind text NOT NULL CHECK (kind IN ('user','admin','organization','org_admin','org_user')),
  organization_id text NOT NULL DEFAULT '',
  alias_key text NOT NULL CHECK (alias_key ~ '^[0-9a-f]{64}$'),
  principal_id text NOT NULL,
  PRIMARY KEY(kind,organization_id,alias_key)
);
CREATE INDEX identity_login_aliases_principal_idx ON identity_login_aliases(kind,organization_id,principal_id);
CREATE TABLE identity_revoked_tokens (
  jti text PRIMARY KEY,
  expires_at timestamptz NOT NULL
);
CREATE TABLE identity_login_failures (
  key_hash text PRIMARY KEY CHECK (key_hash ~ '^[0-9a-f]{64}$'),
  failure_count integer NOT NULL CHECK (failure_count >= 0),
  locked_until timestamptz NOT NULL
);

-- +goose StatementBegin
CREATE FUNCTION starpage_identity_auth_version() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE changed boolean;
BEGIN
  CASE TG_TABLE_NAME
    WHEN 'users' THEN changed := (NEW.phone,NEW.password_hash,CASE WHEN NEW.role IN ('user','member') THEN 'consumer' ELSE NEW.role END,NEW.status,NEW.organization_id,NEW.deleted_at,NEW.password_change_required)
      IS DISTINCT FROM (OLD.phone,OLD.password_hash,CASE WHEN OLD.role IN ('user','member') THEN 'consumer' ELSE OLD.role END,OLD.status,OLD.organization_id,OLD.deleted_at,OLD.password_change_required);
    WHEN 'admin_users' THEN changed := (NEW.username,NEW.password_hash,NEW.role,NEW.status,NEW.two_factor_enabled,NEW.data_scope,NEW.session_version)
      IS DISTINCT FROM (OLD.username,OLD.password_hash,OLD.role,OLD.status,OLD.two_factor_enabled,OLD.data_scope,OLD.session_version);
    WHEN 'org_admins' THEN changed := (NEW.organization_id,NEW.username,NEW.password_hash,NEW.role,NEW.status)
      IS DISTINCT FROM (OLD.organization_id,OLD.username,OLD.password_hash,OLD.role,OLD.status);
    WHEN 'organizations' THEN changed := (NEW.code,NEW.status,NEW.minor_policy) IS DISTINCT FROM (OLD.code,OLD.status,OLD.minor_policy);
    WHEN 'org_members' THEN changed := (NEW.organization_id,NEW.user_id,NEW.role,NEW.status) IS DISTINCT FROM (OLD.organization_id,OLD.user_id,OLD.role,OLD.status);
  END CASE;
  IF changed THEN NEW.auth_version := OLD.auth_version + 1; END IF;
  IF NOT changed AND NEW.auth_version < OLD.auth_version THEN RAISE EXCEPTION 'identity authorization version cannot decrease'; END IF;
  RETURN NEW;
END;
$$;
CREATE FUNCTION starpage_identity_class_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP <> 'INSERT' THEN UPDATE org_members SET auth_version=auth_version+1 WHERE id=OLD.member_id AND organization_id=OLD.organization_id; END IF;
  IF TG_OP <> 'DELETE' THEN UPDATE org_members SET auth_version=auth_version+1 WHERE id=NEW.member_id AND organization_id=NEW.organization_id; END IF;
  RETURN NULL;
END;
$$;
CREATE FUNCTION starpage_identity_session_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.principal_kind <> '' AND
     ((to_jsonb(NEW)-'revoked_at'-'last_active_at') IS DISTINCT FROM (to_jsonb(OLD)-'revoked_at'-'last_active_at') OR
      (OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at) OR NEW.last_active_at < OLD.last_active_at) THEN
    RAISE EXCEPTION 'registered identity session is immutable';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER users_auth_version BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION starpage_identity_auth_version();
CREATE TRIGGER admin_users_auth_version BEFORE UPDATE ON admin_users FOR EACH ROW EXECUTE FUNCTION starpage_identity_auth_version();
CREATE TRIGGER org_admins_auth_version BEFORE UPDATE ON org_admins FOR EACH ROW EXECUTE FUNCTION starpage_identity_auth_version();
CREATE TRIGGER organizations_auth_version BEFORE UPDATE ON organizations FOR EACH ROW EXECUTE FUNCTION starpage_identity_auth_version();
CREATE TRIGGER org_members_auth_version BEFORE UPDATE ON org_members FOR EACH ROW EXECUTE FUNCTION starpage_identity_auth_version();
CREATE TRIGGER org_member_classes_auth_version AFTER INSERT OR UPDATE OR DELETE ON org_member_classes FOR EACH ROW EXECUTE FUNCTION starpage_identity_class_version();
CREATE TRIGGER sessions_identity_immutable BEFORE UPDATE ON sessions FOR EACH ROW EXECUTE FUNCTION starpage_identity_session_immutable();
DROP TRIGGER organizations_touch_updated_at ON organizations;
CREATE TRIGGER organizations_touch_updated_at BEFORE UPDATE ON organizations FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER users_touch_updated_at ON users;
CREATE TRIGGER users_touch_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER admin_users_touch_updated_at ON admin_users;
CREATE TRIGGER admin_users_touch_updated_at BEFORE UPDATE ON admin_users FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER org_admins_touch_updated_at ON org_admins;
CREATE TRIGGER org_admins_touch_updated_at BEFORE UPDATE ON org_admins FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER org_members_touch_updated_at ON org_members;
CREATE TRIGGER org_members_touch_updated_at BEFORE UPDATE ON org_members FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();

ALTER TABLE identity_login_aliases ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_login_aliases FORCE ROW LEVEL SECURITY;
CREATE POLICY identity_alias_scope ON identity_login_aliases USING (
  current_setting('app.repository_projection',true)='1' OR
  (kind=current_setting('app.identity_kind',true) AND organization_id=COALESCE(current_setting('app.organization_id',true),'') AND alias_key=current_setting('app.identity_alias',true)))
  WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE identity_revoked_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_revoked_tokens FORCE ROW LEVEL SECURITY;
CREATE POLICY identity_revocation_scope ON identity_revoked_tokens USING (current_setting('app.repository_projection',true)='1' OR jti=current_setting('app.identity_jti',true))
  WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE identity_login_failures ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_login_failures FORCE ROW LEVEL SECURITY;
CREATE POLICY identity_failure_scope ON identity_login_failures USING (current_setting('app.repository_projection',true)='1' OR key_hash=current_setting('app.identity_failure',true))
  WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY sessions_identity_scope ON sessions USING (current_setting('app.repository_projection',true)='1' OR
  (principal_kind=current_setting('app.identity_kind',true) AND
   COALESCE(user_id,admin_id,org_admin_id)=current_setting('app.identity_subject',true) AND
   (principal_kind IN ('user','admin') OR organization_id=current_setting('app.organization_id',true))))
  WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE admin_users ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_users FORCE ROW LEVEL SECURITY;
CREATE POLICY admin_users_identity_scope ON admin_users USING (current_setting('app.repository_projection',true)='1' OR id=current_setting('app.identity_subject',true))
  WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE identity_projection_version<>0) OR
     EXISTS(SELECT 1 FROM sessions WHERE principal_kind<>'') OR EXISTS(SELECT 1 FROM identity_login_aliases) OR
     EXISTS(SELECT 1 FROM identity_revoked_tokens) OR EXISTS(SELECT 1 FROM identity_login_failures) OR
     EXISTS(SELECT 1 FROM users WHERE channel_id<>'' OR export_watermark<>'' OR rate_limited_until IS NOT NULL OR rate_limit_reason<>'' OR auth_version<>0) OR
     EXISTS(SELECT 1 FROM organizations WHERE minor_policy IS NOT NULL OR auth_version<>0) OR
     EXISTS(SELECT 1 FROM admin_users WHERE auth_version<>0 OR last_login_ip_text<>'') OR
     EXISTS(SELECT 1 FROM org_admins WHERE auth_version<>0) OR
     EXISTS(SELECT 1 FROM org_members WHERE auth_version<>0 OR guardian_name<>'' OR guardian_phone<>'' OR guardian_relation<>'') THEN
    RAISE EXCEPTION 'identity repository downgrade would lose registered identities or authorization history';
  END IF;
END $$;
-- +goose StatementEnd
DROP POLICY admin_users_identity_scope ON admin_users;
ALTER TABLE admin_users NO FORCE ROW LEVEL SECURITY;
ALTER TABLE admin_users DISABLE ROW LEVEL SECURITY;
DROP POLICY sessions_identity_scope ON sessions;
ALTER TABLE sessions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE sessions DISABLE ROW LEVEL SECURITY;
DROP TABLE identity_login_failures,identity_revoked_tokens,identity_login_aliases;
DROP TRIGGER sessions_identity_immutable ON sessions;
DROP TRIGGER org_member_classes_auth_version ON org_member_classes;
DROP TRIGGER users_auth_version ON users;
DROP TRIGGER admin_users_auth_version ON admin_users;
DROP TRIGGER org_admins_auth_version ON org_admins;
DROP TRIGGER organizations_auth_version ON organizations;
DROP TRIGGER org_members_auth_version ON org_members;
DROP FUNCTION starpage_identity_session_immutable(),starpage_identity_class_version(),starpage_identity_auth_version();
DROP TRIGGER organizations_touch_updated_at ON organizations;
CREATE TRIGGER organizations_touch_updated_at BEFORE UPDATE ON organizations FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER users_touch_updated_at ON users;
CREATE TRIGGER users_touch_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER admin_users_touch_updated_at ON admin_users;
CREATE TRIGGER admin_users_touch_updated_at BEFORE UPDATE ON admin_users FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER org_admins_touch_updated_at ON org_admins;
CREATE TRIGGER org_admins_touch_updated_at BEFORE UPDATE ON org_admins FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER org_members_touch_updated_at ON org_members;
CREATE TRIGGER org_members_touch_updated_at BEFORE UPDATE ON org_members FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
ALTER TABLE sessions DROP CONSTRAINT sessions_principal_check, DROP COLUMN principal_kind, DROP COLUMN organization_id, DROP COLUMN access_jti, DROP COLUMN refresh_jti, DROP COLUMN ip_text, DROP COLUMN auth_version, DROP COLUMN organization_auth_version, DROP COLUMN member_auth_version;
ALTER TABLE users DROP COLUMN channel_id,DROP COLUMN export_watermark,DROP COLUMN rate_limited_until,DROP COLUMN rate_limit_reason,DROP COLUMN auth_version;
ALTER TABLE organizations DROP COLUMN minor_policy,DROP COLUMN auth_version;
ALTER TABLE admin_users DROP COLUMN last_login_ip_text,DROP COLUMN auth_version;
ALTER TABLE org_admins DROP COLUMN auth_version;
ALTER TABLE org_members DROP COLUMN guardian_name,DROP COLUMN guardian_phone,DROP COLUMN guardian_relation,DROP COLUMN auth_version;
ALTER TABLE application_state DROP COLUMN identity_projection_version;
