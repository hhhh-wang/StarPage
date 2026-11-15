-- +goose Up
ALTER TABLE application_state ADD COLUMN org_command_projection_version integer NOT NULL DEFAULT 0 CHECK (org_command_projection_version IN (0,1));
ALTER TABLE org_operation_requests ADD COLUMN result jsonb, ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}';
ALTER TABLE org_operation_requests ADD CONSTRAINT org_operation_result_shape CHECK (result IS NULL OR jsonb_typeof(result) IN ('object','array','boolean'));
ALTER TABLE classes ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}';
ALTER TABLE org_members ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}';
ALTER TABLE class_courses ADD COLUMN business_sort integer NOT NULL DEFAULT -1 CHECK (business_sort>=-1);

-- +goose StatementBegin
CREATE FUNCTION starpage_org_command_history_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='UPDATE' AND current_setting('app.org_command_backfill',true)='1' AND OLD.source_timestamps='{}'::jsonb
    AND to_jsonb(NEW)-'source_timestamps'=to_jsonb(OLD)-'source_timestamps' THEN RETURN NEW; END IF;
  RAISE EXCEPTION 'original institution operation receipt is immutable';
END $$;
-- +goose StatementEnd
DROP TRIGGER org_operation_requests_immutable ON org_operation_requests;
CREATE TRIGGER org_operation_requests_immutable BEFORE UPDATE OR DELETE ON org_operation_requests FOR EACH ROW EXECUTE FUNCTION starpage_org_command_history_immutable();

CREATE POLICY org_command_sessions_read ON sessions FOR SELECT USING (
  current_setting('app.org_command',true)='1' AND organization_id=starpage_current_organization()
  AND principal_kind IN ('user','org_user') AND EXISTS(SELECT 1 FROM org_members m WHERE m.user_id=sessions.user_id AND m.organization_id=starpage_current_organization())
);
CREATE POLICY org_command_sessions_update ON sessions FOR UPDATE USING (
  current_setting('app.org_command',true)='1' AND organization_id=starpage_current_organization()
  AND principal_kind IN ('user','org_user') AND EXISTS(SELECT 1 FROM org_members m WHERE m.user_id=sessions.user_id AND m.organization_id=starpage_current_organization())
) WITH CHECK (current_setting('app.org_command',true)='1' AND organization_id=starpage_current_organization());

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE org_command_projection_version<>0)
    OR EXISTS(SELECT 1 FROM org_operation_requests WHERE result IS NOT NULL OR source_timestamps<>'{}'::jsonb)
    OR EXISTS(SELECT 1 FROM classes WHERE source_timestamps<>'{}'::jsonb)
    OR EXISTS(SELECT 1 FROM org_members WHERE source_timestamps<>'{}'::jsonb)
    OR EXISTS(SELECT 1 FROM class_courses WHERE business_sort<>-1) THEN
    RAISE EXCEPTION 'institution command downgrade would remove original results or precision';
  END IF;
END $$;
-- +goose StatementEnd
DROP POLICY org_command_sessions_update ON sessions;
DROP POLICY org_command_sessions_read ON sessions;
DROP TRIGGER org_operation_requests_immutable ON org_operation_requests;
CREATE TRIGGER org_operation_requests_immutable BEFORE UPDATE OR DELETE ON org_operation_requests FOR EACH ROW EXECUTE FUNCTION starpage_operations_history_immutable();
DROP FUNCTION starpage_org_command_history_immutable();
ALTER TABLE org_operation_requests DROP CONSTRAINT org_operation_result_shape, DROP COLUMN result, DROP COLUMN source_timestamps;
ALTER TABLE classes DROP COLUMN source_timestamps;
ALTER TABLE org_members DROP COLUMN source_timestamps;
ALTER TABLE class_courses DROP COLUMN business_sort;
ALTER TABLE application_state DROP COLUMN org_command_projection_version;
