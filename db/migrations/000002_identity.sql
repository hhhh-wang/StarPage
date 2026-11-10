-- +goose Up
CREATE OR REPLACE FUNCTION starpage_touch_updated_at()
RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TABLE organizations (
  id text PRIMARY KEY,
  name text NOT NULL,
  code citext NOT NULL UNIQUE,
  contact text NOT NULL DEFAULT '',
  phone text NOT NULL DEFAULT '',
  brand_color text NOT NULL DEFAULT '#2D6A4F',
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'pending')),
  quota_points bigint NOT NULL DEFAULT 0 CHECK (quota_points >= 0),
  used_points bigint NOT NULL DEFAULT 0 CHECK (used_points >= 0),
  storage_quota_mb bigint NOT NULL DEFAULT 0 CHECK (storage_quota_mb >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
  id text PRIMARY KEY,
  phone citext NOT NULL UNIQUE,
  email citext,
  password_hash text NOT NULL,
  nickname text NOT NULL,
  avatar_url text NOT NULL DEFAULT '',
  bio text NOT NULL DEFAULT '',
  role text NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'member', 'teacher', 'student', 'org_admin')),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'pending')),
  kid_mode boolean NOT NULL DEFAULT false,
  minor boolean NOT NULL DEFAULT false,
  invite_code citext UNIQUE,
  invited_by text REFERENCES users(id) ON DELETE SET NULL,
  organization_id text REFERENCES organizations(id) ON DELETE SET NULL,
  agreement_version text NOT NULL DEFAULT '',
  agreement_accepted_at timestamptz,
  last_daily_checkin_at timestamptz,
  consecutive_checkin_days integer NOT NULL DEFAULT 0 CHECK (consecutive_checkin_days >= 0),
  preferred_content_language text NOT NULL DEFAULT 'zh-CN',
  failed_login_attempts integer NOT NULL DEFAULT 0 CHECK (failed_login_attempts >= 0),
  locked_until timestamptz,
  last_login_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE INDEX users_organization_idx ON users (organization_id) WHERE deleted_at IS NULL;
CREATE INDEX users_status_role_idx ON users (status, role);

CREATE TABLE identities (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider text NOT NULL CHECK (provider IN ('phone', 'email', 'wechat', 'school')),
  subject citext NOT NULL,
  verified_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, subject)
);
CREATE INDEX identities_user_idx ON identities (user_id);

CREATE TABLE sessions (
  id text PRIMARY KEY,
  user_id text REFERENCES users(id) ON DELETE CASCADE,
  admin_id text,
  org_admin_id text,
  token_type text NOT NULL CHECK (token_type IN ('access', 'refresh', 'admin', 'org')),
  device text NOT NULL DEFAULT '',
  ip inet,
  user_agent text NOT NULL DEFAULT '',
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  last_active_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions (user_id, revoked_at, expires_at);
CREATE INDEX sessions_admin_idx ON sessions (admin_id, revoked_at, expires_at);
CREATE INDEX sessions_org_admin_idx ON sessions (org_admin_id, revoked_at, expires_at);

CREATE TABLE admin_users (
  id text PRIMARY KEY,
  username citext NOT NULL UNIQUE,
  password_hash text NOT NULL,
  display_name text NOT NULL,
  role text NOT NULL CHECK (role IN ('super_admin', 'reviewer', 'finance', 'operator', 'auditor')),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  two_factor_enabled boolean NOT NULL DEFAULT true,
  two_factor_secret_ciphertext text,
  data_scope text NOT NULL DEFAULT 'all',
  last_login_at timestamptz,
  last_login_ip inet,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE org_admins (
  id text PRIMARY KEY,
  organization_id text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  username citext NOT NULL,
  password_hash text NOT NULL,
  display_name text NOT NULL,
  role text NOT NULL CHECK (role IN ('owner', 'org_admin', 'admin')),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  last_login_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, username)
);

CREATE TABLE org_members (
  id text PRIMARY KEY,
  organization_id text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role text NOT NULL CHECK (role IN ('teacher', 'student')),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'pending')),
  title text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, user_id)
);
CREATE INDEX org_members_tenant_role_idx ON org_members (organization_id, role, status);

CREATE TABLE org_member_classes (
  organization_id text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  member_id text NOT NULL REFERENCES org_members(id) ON DELETE CASCADE,
  class_id text NOT NULL,
  PRIMARY KEY (member_id, class_id)
);

CREATE TABLE user_notifications (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('system', 'review', 'billing', 'job', 'invite', 'report', 'feedback')),
  title text NOT NULL,
  body text NOT NULL,
  link text NOT NULL DEFAULT '',
  read_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_unread_idx ON user_notifications (user_id, read_at, created_at DESC);

CREATE TRIGGER organizations_touch_updated_at BEFORE UPDATE ON organizations
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER users_touch_updated_at BEFORE UPDATE ON users
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER admin_users_touch_updated_at BEFORE UPDATE ON admin_users
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER org_admins_touch_updated_at BEFORE UPDATE ON org_admins
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER org_members_touch_updated_at BEFORE UPDATE ON org_members
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS user_notifications;
DROP TABLE IF EXISTS org_member_classes;
DROP TABLE IF EXISTS org_members;
DROP TABLE IF EXISTS org_admins;
DROP TABLE IF EXISTS admin_users;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS identities;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS organizations;
DROP FUNCTION IF EXISTS starpage_touch_updated_at();
