-- +goose Up
ALTER TABLE application_state ADD COLUMN operations_projection_version integer NOT NULL DEFAULT 0 CHECK (operations_projection_version IN (0,1));
CREATE TABLE site_settings (
  id text PRIMARY KEY CHECK (id='site'),schema_version integer NOT NULL CHECK (schema_version=1),payload jsonb NOT NULL,updated_at timestamptz NOT NULL
);
ALTER TABLE feature_flags ADD COLUMN updated_by_label text NOT NULL DEFAULT '';
ALTER TABLE audit_logs ADD COLUMN ip_text text NOT NULL DEFAULT '';
ALTER TABLE admin_export_jobs ADD COLUMN archive_url text NOT NULL DEFAULT '';
ALTER TABLE notification_broadcasts ADD COLUMN request_id text NOT NULL DEFAULT '';
ALTER TABLE user_notifications ADD COLUMN is_read boolean NOT NULL DEFAULT false;
UPDATE user_notifications SET is_read=true WHERE read_at IS NOT NULL;
ALTER TABLE outbox_events ADD COLUMN lease_key_hash text NOT NULL DEFAULT '',ADD COLUMN settled_lease_key_hash text NOT NULL DEFAULT '',ADD COLUMN lease_expires_at timestamptz,ADD COLUMN last_error text NOT NULL DEFAULT '',
  ADD COLUMN delivery_outcome text NOT NULL DEFAULT '' CHECK (delivery_outcome IN ('','delivered','skipped','failed'));
CREATE INDEX outbox_notification_claim_idx ON outbox_events(available_at,created_at) WHERE topic='notification.delivery' AND status IN ('pending','processing');
ALTER TABLE outbox_events ADD CONSTRAINT outbox_notification_attempts_check CHECK (topic<>'notification.delivery' OR attempts>=0) NOT VALID;
ALTER TABLE outbox_events ADD CONSTRAINT outbox_notification_lease_check CHECK (topic<>'notification.delivery' OR
  (status='processing' AND lease_key_hash<>'' AND lease_expires_at IS NOT NULL OR status<>'processing' AND lease_key_hash='' AND lease_expires_at IS NULL)) NOT VALID;

-- +goose StatementBegin
CREATE FUNCTION starpage_operations_history_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_TABLE_NAME='audit_logs' THEN
    IF TG_OP='UPDATE' AND current_setting('app.operations_initial_projection',true)='1'
       AND OLD.ip_text='' AND to_jsonb(NEW)-'ip_text'=to_jsonb(OLD)-'ip_text' THEN RETURN NEW; END IF;
  END IF;
  RAISE EXCEPTION 'operations history is append-only';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER audit_logs_immutable BEFORE UPDATE OR DELETE ON audit_logs FOR EACH ROW EXECUTE FUNCTION starpage_operations_history_immutable();
CREATE TRIGGER user_activity_events_immutable BEFORE UPDATE OR DELETE ON user_activity_events FOR EACH ROW EXECUTE FUNCTION starpage_operations_history_immutable();
CREATE TRIGGER org_operation_requests_immutable BEFORE UPDATE OR DELETE ON org_operation_requests FOR EACH ROW EXECUTE FUNCTION starpage_operations_history_immutable();
-- +goose StatementBegin
CREATE FUNCTION starpage_notification_delivery_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.topic='notification.delivery' THEN
    IF TG_OP='DELETE' OR ROW(NEW.id,NEW.topic,NEW.aggregate_type,NEW.aggregate_id,NEW.payload,NEW.created_at)
       IS DISTINCT FROM ROW(OLD.id,OLD.topic,OLD.aggregate_type,OLD.aggregate_id,OLD.payload,OLD.created_at) THEN
      RAISE EXCEPTION 'notification delivery request is immutable';
    END IF;
    IF OLD.status IN ('published','failed') AND NEW IS DISTINCT FROM OLD THEN
      RAISE EXCEPTION 'notification delivery outcome is terminal';
    END IF;
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER outbox_notification_immutable BEFORE UPDATE OR DELETE ON outbox_events FOR EACH ROW EXECUTE FUNCTION starpage_notification_delivery_immutable();
DROP TRIGGER feature_flags_touch_updated_at ON feature_flags;
CREATE TRIGGER feature_flags_touch_updated_at BEFORE UPDATE ON feature_flags FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();

ALTER TABLE site_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE site_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY site_settings_read ON site_settings FOR SELECT USING (true);
CREATE POLICY site_settings_projection ON site_settings FOR ALL USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE feature_flags ENABLE ROW LEVEL SECURITY;
ALTER TABLE feature_flags FORCE ROW LEVEL SECURITY;
CREATE POLICY feature_flags_read ON feature_flags FOR SELECT USING (current_setting('app.platform_read_scope',true)='operations' OR current_setting('app.repository_projection',true)='1');
CREATE POLICY feature_flags_projection ON feature_flags FOR ALL USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY audit_logs_scope ON audit_logs USING (current_setting('app.platform_read_scope',true)='operations' OR organization_id=starpage_current_organization() OR
  organization_id IS NULL AND action LIKE 'org.%' AND (EXISTS(SELECT 1 FROM org_admins a WHERE a.id=actor_id AND a.organization_id=starpage_current_organization()) OR
    EXISTS(SELECT 1 FROM org_members m WHERE m.user_id=actor_id AND m.organization_id=starpage_current_organization())) OR
  current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE user_activity_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE user_activity_events FORCE ROW LEVEL SECURITY;
CREATE POLICY user_events_scope ON user_activity_events USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='operations' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE notification_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_templates FORCE ROW LEVEL SECURITY;
CREATE POLICY notification_templates_read ON notification_templates FOR SELECT USING (current_setting('app.platform_read_scope',true)='operations' OR current_setting('app.repository_projection',true)='1');
CREATE POLICY notification_templates_projection ON notification_templates FOR ALL USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE notification_broadcasts ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_broadcasts FORCE ROW LEVEL SECURITY;
CREATE POLICY notification_broadcasts_read ON notification_broadcasts FOR SELECT USING (current_setting('app.platform_read_scope',true)='operations' OR current_setting('app.repository_projection',true)='1');
CREATE POLICY notification_broadcasts_projection ON notification_broadcasts FOR ALL USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE admin_export_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_export_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY admin_export_jobs_read ON admin_export_jobs FOR SELECT USING (current_setting('app.platform_read_scope',true)='operations' OR current_setting('app.repository_projection',true)='1');
CREATE POLICY admin_export_jobs_projection ON admin_export_jobs FOR ALL USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE outbox_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE outbox_events FORCE ROW LEVEL SECURITY;
CREATE POLICY outbox_internal_read ON outbox_events FOR SELECT USING (current_setting('app.outbox_worker',true)='1' OR current_setting('app.repository_projection',true)='1' OR current_setting('app.platform_read_scope',true)='operations');
CREATE POLICY outbox_worker_update ON outbox_events FOR UPDATE USING (current_setting('app.outbox_worker',true)='1' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.outbox_worker',true)='1' OR current_setting('app.repository_projection',true)='1');
CREATE POLICY outbox_projection_insert ON outbox_events FOR INSERT WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY outbox_projection_delete ON outbox_events FOR DELETE USING (current_setting('app.repository_projection',true)='1');
ALTER TABLE user_notifications ENABLE ROW LEVEL SECURITY;
ALTER TABLE user_notifications FORCE ROW LEVEL SECURITY;
CREATE POLICY user_notifications_read ON user_notifications FOR SELECT USING (user_id=current_setting('app.user_id',true) OR current_setting('app.repository_projection',true)='1');
CREATE POLICY user_notifications_projection ON user_notifications FOR ALL USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE operations_projection_version<>0) OR EXISTS(SELECT 1 FROM site_settings) OR EXISTS(SELECT 1 FROM outbox_events WHERE topic='notification.delivery' OR lease_key_hash<>'') OR
     EXISTS(SELECT 1 FROM feature_flags WHERE updated_by_label<>'') OR EXISTS(SELECT 1 FROM audit_logs WHERE ip_text<>'') OR EXISTS(SELECT 1 FROM admin_export_jobs WHERE archive_url<>'') OR
     EXISTS(SELECT 1 FROM notification_broadcasts WHERE request_id<>'') OR EXISTS(SELECT 1 FROM user_notifications WHERE is_read AND read_at IS NULL) THEN
    RAISE EXCEPTION 'operations downgrade would lose settings, requests or deliveries'; END IF;
END $$;
-- +goose StatementEnd
DROP POLICY user_notifications_read ON user_notifications;
DROP POLICY user_notifications_projection ON user_notifications;
ALTER TABLE user_notifications NO FORCE ROW LEVEL SECURITY;
ALTER TABLE user_notifications DISABLE ROW LEVEL SECURITY;
DROP POLICY audit_logs_scope ON audit_logs;
ALTER TABLE audit_logs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE audit_logs DISABLE ROW LEVEL SECURITY;
DROP POLICY user_events_scope ON user_activity_events;
ALTER TABLE user_activity_events NO FORCE ROW LEVEL SECURITY;
ALTER TABLE user_activity_events DISABLE ROW LEVEL SECURITY;
DROP POLICY notification_templates_read ON notification_templates;
DROP POLICY notification_templates_projection ON notification_templates;
ALTER TABLE notification_templates NO FORCE ROW LEVEL SECURITY;
ALTER TABLE notification_templates DISABLE ROW LEVEL SECURITY;
DROP POLICY notification_broadcasts_read ON notification_broadcasts;
DROP POLICY notification_broadcasts_projection ON notification_broadcasts;
ALTER TABLE notification_broadcasts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE notification_broadcasts DISABLE ROW LEVEL SECURITY;
DROP POLICY admin_export_jobs_read ON admin_export_jobs;
DROP POLICY admin_export_jobs_projection ON admin_export_jobs;
ALTER TABLE admin_export_jobs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE admin_export_jobs DISABLE ROW LEVEL SECURITY;
DROP POLICY outbox_internal_read ON outbox_events;
DROP POLICY outbox_worker_update ON outbox_events;
DROP POLICY outbox_projection_insert ON outbox_events;
DROP POLICY outbox_projection_delete ON outbox_events;
ALTER TABLE outbox_events NO FORCE ROW LEVEL SECURITY;
ALTER TABLE outbox_events DISABLE ROW LEVEL SECURITY;
DROP TRIGGER audit_logs_immutable ON audit_logs;
DROP TRIGGER user_activity_events_immutable ON user_activity_events;
DROP TRIGGER org_operation_requests_immutable ON org_operation_requests;
DROP FUNCTION starpage_operations_history_immutable();
DROP TRIGGER outbox_notification_immutable ON outbox_events;
DROP FUNCTION starpage_notification_delivery_immutable();
DROP TRIGGER feature_flags_touch_updated_at ON feature_flags;
CREATE TRIGGER feature_flags_touch_updated_at BEFORE UPDATE ON feature_flags FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP INDEX outbox_notification_claim_idx;
ALTER TABLE outbox_events DROP CONSTRAINT outbox_notification_attempts_check,DROP CONSTRAINT outbox_notification_lease_check;
ALTER TABLE outbox_events DROP COLUMN lease_key_hash,DROP COLUMN settled_lease_key_hash,DROP COLUMN lease_expires_at,DROP COLUMN last_error,DROP COLUMN delivery_outcome;
ALTER TABLE notification_broadcasts DROP COLUMN request_id;
ALTER TABLE user_notifications DROP COLUMN is_read;
ALTER TABLE feature_flags DROP COLUMN updated_by_label;
ALTER TABLE audit_logs DROP COLUMN ip_text;
ALTER TABLE admin_export_jobs DROP COLUMN archive_url;
DROP POLICY feature_flags_read ON feature_flags;
DROP POLICY feature_flags_projection ON feature_flags;
ALTER TABLE feature_flags NO FORCE ROW LEVEL SECURITY;
ALTER TABLE feature_flags DISABLE ROW LEVEL SECURITY;
DROP TABLE site_settings;
ALTER TABLE application_state DROP COLUMN operations_projection_version;
