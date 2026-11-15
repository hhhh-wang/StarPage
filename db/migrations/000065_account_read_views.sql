-- +goose Up
ALTER TABLE application_state ADD COLUMN account_read_projection_version integer NOT NULL DEFAULT 0 CHECK (account_read_projection_version IN (0,1));
ALTER TABLE account_deletion_requests ADD COLUMN is_current boolean NOT NULL DEFAULT false;
ALTER TABLE account_deletion_requests ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE guardian_consents ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
CREATE UNIQUE INDEX account_deletion_requests_current ON account_deletion_requests(user_id) WHERE is_current;
CREATE TABLE daily_point_grants (
  user_id text PRIMARY KEY REFERENCES users(id),
  granted_at timestamptz NOT NULL,
  source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb
);
ALTER TABLE account_deletion_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE account_deletion_requests FORCE ROW LEVEL SECURITY;
ALTER TABLE guardian_consents ENABLE ROW LEVEL SECURITY;
ALTER TABLE guardian_consents FORCE ROW LEVEL SECURITY;
ALTER TABLE daily_point_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE daily_point_grants FORCE ROW LEVEL SECURITY;
CREATE POLICY account_deletion_projection ON account_deletion_requests USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY guardian_consent_projection ON guardian_consents USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY daily_point_grants_projection ON daily_point_grants USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY account_deletion_owner_read ON account_deletion_requests FOR SELECT USING (user_id=current_setting('app.user_id',true) AND current_setting('app.identity_kind',true)='user');
CREATE POLICY guardian_consent_owner_read ON guardian_consents FOR SELECT USING (minor_user_id=current_setting('app.user_id',true) AND current_setting('app.identity_kind',true)='user');
CREATE POLICY daily_point_grants_owner_read ON daily_point_grants FOR SELECT USING (user_id=current_setting('app.user_id',true) AND current_setting('app.identity_kind',true)='user');
CREATE POLICY users_reconciliation_read ON users FOR SELECT USING (current_setting('app.platform_read_scope',true)='billing' AND current_setting('app.reconciliation_read',true)='1');
CREATE POLICY works_competition_read ON works FOR SELECT USING (current_setting('app.activity_competition_read',true)='1' AND works.deleted_at IS NULL AND EXISTS(SELECT 1 FROM publications p WHERE p.work_id=works.id AND p.author_id=works.owner_id AND p.status='published'));

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM daily_point_grants g WHERE NOT EXISTS(SELECT 1 FROM application_state s WHERE s.account_read_projection_version=1 AND
    s.payload->'dailyGrants'->>g.user_id=g.source_timestamps->'values'->>'granted_at')) OR
    EXISTS(SELECT 1 FROM guardian_consents g WHERE g.source_timestamps<>'{}'::jsonb AND NOT EXISTS(
    SELECT 1 FROM application_state s,jsonb_each(COALESCE(s.payload->'guardianConsents','{}'::jsonb)) collection,jsonb_array_elements(collection.value) v WHERE s.account_read_projection_version=1 AND v->>'id'=g.id AND
    COALESCE(v->>'createdAt','')=COALESCE(g.source_timestamps->'values'->>'created_at','') AND
    COALESCE(v->>'verifiedAt','')=COALESCE(g.source_timestamps->'values'->>'verified_at','') AND
    COALESCE(v->>'expiresAt','')=COALESCE(g.source_timestamps->'values'->>'expires_at','') AND
    COALESCE(v->>'revokedAt','')=COALESCE(g.source_timestamps->'values'->>'revoked_at',''))) OR
    EXISTS(SELECT 1 FROM account_deletion_requests r WHERE r.is_current AND NOT EXISTS(
    SELECT 1 FROM application_state s,jsonb_each(COALESCE(s.payload->'deletionRequests','{}'::jsonb)) v WHERE s.account_read_projection_version=1 AND v.value->>'id'=r.id AND
    COALESCE(v.value->>'requestedAt','')=COALESCE(r.source_timestamps->'values'->>'requested_at','') AND
    COALESCE(v.value->>'scheduledAt','')=COALESCE(r.source_timestamps->'values'->>'scheduled_at','') AND
    COALESCE(v.value->>'canceledAt','')=COALESCE(r.source_timestamps->'values'->>'canceled_at','') AND
    COALESCE(v.value->>'completedAt','')=COALESCE(r.source_timestamps->'values'->>'completed_at','')))
  THEN RAISE EXCEPTION 'account read metadata differs from the compatibility snapshot'; END IF;
END $$;
-- +goose StatementEnd
DROP POLICY users_reconciliation_read ON users;
DROP POLICY works_competition_read ON works;
DROP TABLE daily_point_grants;
DROP POLICY account_deletion_projection ON account_deletion_requests;
DROP POLICY account_deletion_owner_read ON account_deletion_requests;
DROP POLICY guardian_consent_projection ON guardian_consents;
DROP POLICY guardian_consent_owner_read ON guardian_consents;
ALTER TABLE account_deletion_requests NO FORCE ROW LEVEL SECURITY;
ALTER TABLE account_deletion_requests DISABLE ROW LEVEL SECURITY;
ALTER TABLE guardian_consents NO FORCE ROW LEVEL SECURITY;
ALTER TABLE guardian_consents DISABLE ROW LEVEL SECURITY;
DROP INDEX account_deletion_requests_current;
ALTER TABLE account_deletion_requests DROP COLUMN is_current;
ALTER TABLE account_deletion_requests DROP COLUMN source_timestamps;
ALTER TABLE guardian_consents DROP COLUMN source_timestamps;
ALTER TABLE application_state DROP COLUMN account_read_projection_version;
