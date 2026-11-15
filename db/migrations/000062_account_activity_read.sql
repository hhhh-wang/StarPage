-- +goose Up
ALTER TABLE application_state ADD COLUMN account_activity_projection_version integer NOT NULL DEFAULT 0 CHECK (account_activity_projection_version IN (0,1));
ALTER TABLE invites ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE pricing_versions ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
DROP POLICY invites_owner_scope ON invites;
CREATE POLICY invites_owner_scope ON invites USING (inviter_id=current_setting('app.user_id',true) OR invitee_id=current_setting('app.user_id',true)) WITH CHECK (inviter_id=current_setting('app.user_id',true));
CREATE POLICY invites_projection ON invites USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY invites_platform_read ON invites FOR SELECT USING (current_setting('app.platform_read_scope',true)='billing');
CREATE POLICY point_accounts_billing_read ON point_accounts FOR SELECT USING (current_setting('app.platform_read_scope',true)='billing');
CREATE POLICY point_ledger_billing_read ON point_ledger FOR SELECT USING (current_setting('app.platform_read_scope',true)='billing');
ALTER TABLE pricing_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE pricing_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY pricing_versions_projection ON pricing_versions USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY pricing_versions_platform_read ON pricing_versions FOR SELECT USING (current_setting('app.platform_read_scope',true)='billing');

-- +goose StatementBegin
CREATE FUNCTION starpage_pricing_history_metadata() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='UPDATE' AND current_setting('app.repository_projection',true)='1' AND
     to_jsonb(NEW)-'source_timestamps'=to_jsonb(OLD)-'source_timestamps' AND
     (NEW.source_timestamps=OLD.source_timestamps OR OLD.source_timestamps='{}'::jsonb AND
      NEW.source_timestamps->>'schemaVersion'='1' AND jsonb_typeof(NEW.source_timestamps->'values')='object' AND
      (NEW.source_timestamps->'values')-'created_at'='{}'::jsonb) THEN RETURN NEW; END IF;
  RAISE EXCEPTION 'pricing history is append-only';
END $$;
-- +goose StatementEnd
DROP TRIGGER pricing_versions_immutable ON pricing_versions;
CREATE TRIGGER pricing_versions_immutable BEFORE UPDATE OR DELETE ON pricing_versions FOR EACH ROW EXECUTE FUNCTION starpage_pricing_history_metadata();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM pricing_versions p WHERE p.source_timestamps<>'{}'::jsonb AND NOT EXISTS(
    SELECT 1 FROM application_state s,jsonb_array_elements(COALESCE(s.payload->'pricingVersions','[]'::jsonb)) v WHERE s.account_activity_projection_version=1 AND v->>'id'=p.id AND
    p.source_timestamps->'values'->>'created_at'=v->>'createdAt')) OR
    EXISTS(SELECT 1 FROM invites i WHERE i.source_timestamps<>'{}'::jsonb AND NOT EXISTS(
    SELECT 1 FROM application_state s,jsonb_each(COALESCE(s.payload->'invites','{}'::jsonb)) v WHERE s.account_activity_projection_version=1 AND v.value->>'id'=i.id AND
    COALESCE(i.source_timestamps->'values'->>'created_at','')=COALESCE(v.value->>'createdAt','') AND
    COALESCE(i.source_timestamps->'values'->>'accepted_at','')=COALESCE(v.value->>'acceptedAt','') AND
    COALESCE(i.source_timestamps->'values'->>'reviewed_at','')=COALESCE(v.value->>'reviewedAt','')))
  THEN RAISE EXCEPTION 'account activity source times are not retained in the compatibility snapshot'; END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER pricing_versions_immutable ON pricing_versions;
CREATE TRIGGER pricing_versions_immutable BEFORE UPDATE OR DELETE ON pricing_versions FOR EACH ROW EXECUTE FUNCTION starpage_commerce_immutable();
DROP FUNCTION starpage_pricing_history_metadata();
DROP POLICY pricing_versions_projection ON pricing_versions;
DROP POLICY pricing_versions_platform_read ON pricing_versions;
ALTER TABLE pricing_versions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE pricing_versions DISABLE ROW LEVEL SECURITY;
DROP POLICY point_accounts_billing_read ON point_accounts;
DROP POLICY point_ledger_billing_read ON point_ledger;
DROP POLICY invites_owner_scope ON invites;
DROP POLICY invites_projection ON invites;
DROP POLICY invites_platform_read ON invites;
CREATE POLICY invites_owner_scope ON invites USING (inviter_id=current_setting('app.user_id',true) OR invitee_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='billing') WITH CHECK (inviter_id=current_setting('app.user_id',true));
ALTER TABLE pricing_versions DROP COLUMN source_timestamps;
ALTER TABLE invites DROP COLUMN source_timestamps;
ALTER TABLE application_state DROP COLUMN account_activity_projection_version;
