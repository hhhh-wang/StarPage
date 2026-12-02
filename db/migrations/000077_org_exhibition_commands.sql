-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION starpage_org_exhibition_command_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  target_id text;
  target_org text;
  initial_projection boolean;
BEGIN
  IF TG_OP='DELETE' THEN
    target_id := OLD.id;
    target_org := OLD.organization_id;
  ELSE
    target_id := NEW.id;
    target_org := NEW.organization_id;
  END IF;
  IF TG_OP='UPDATE' THEN
    IF NEW.id IS DISTINCT FROM OLD.id OR NEW.organization_id IS DISTINCT FROM OLD.organization_id
      OR NEW.created_at IS DISTINCT FROM OLD.created_at OR NEW.created_by IS DISTINCT FROM OLD.created_by THEN
      RAISE EXCEPTION 'institution exhibition original identity is immutable';
    END IF;
    IF OLD.source_timestamps->'values'->'created_at' IS NOT NULL
      AND NEW.source_timestamps->'values'->'created_at' IS DISTINCT FROM OLD.source_timestamps->'values'->'created_at' THEN
      RAISE EXCEPTION 'institution exhibition original creation timestamp is immutable';
    END IF;
    IF to_jsonb(NEW)=to_jsonb(OLD) THEN RETURN NEW; END IF;
    IF current_setting('app.org_exhibition_backfill',true)='1' AND OLD.source_timestamps='{}'::jsonb
      AND to_jsonb(NEW)-'source_timestamps'=to_jsonb(OLD)-'source_timestamps'
      AND NEW.source_timestamps->>'schemaVersion'='1' AND jsonb_typeof(NEW.source_timestamps->'values')='object' THEN
      RETURN NEW;
    END IF;
  END IF;
  initial_projection := COALESCE(current_setting('app.repository_projection',true)='1',false)
    AND current_setting('app.org_exhibition_initial_projection',true)='1';
  -- 初始投影保留真实旧编排；历史成员迁移或作品失效不猜造或改写参展内容。
  IF initial_projection THEN
    IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
  END IF;
  IF current_setting('app.org_exhibition_command',true) IS DISTINCT FROM '1'
    OR current_setting('app.org_command',true) IS DISTINCT FROM '1'
    OR current_setting('app.org_command_permission',true) IS DISTINCT FROM 'works.write'
    OR current_setting('app.org_exhibition_target',true) IS DISTINCT FROM target_id
    OR starpage_current_organization() IS DISTINCT FROM target_org
    OR NOT EXISTS(SELECT 1 FROM org_admins a WHERE a.id=current_setting('app.org_command_subject',true)
      AND a.organization_id=target_org AND a.status='active' AND a.role IN ('owner','org_admin','admin')) THEN
    RAISE EXCEPTION 'institution exhibition mutation requires its current scoped command';
  END IF;
  IF TG_OP<>'DELETE' AND EXISTS(SELECT 1 FROM unnest(NEW.work_ids) chosen(work_id) WHERE NOT EXISTS(
    SELECT 1 FROM works w JOIN users u ON u.id=w.owner_id JOIN org_members m ON m.user_id=u.id AND m.organization_id=target_org
    WHERE w.id=chosen.work_id AND w.deleted_at IS NULL AND u.organization_id=target_org AND u.deleted_at IS NULL
      AND u.status='active' AND m.status='active' AND u.role=m.role AND m.role IN ('student','teacher'))) THEN
    RAISE EXCEPTION 'institution exhibition work requires current tenant membership';
  END IF;
  IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
END $$;
-- +goose StatementEnd
CREATE TRIGGER org_exhibitions_command_guard BEFORE INSERT OR UPDATE OR DELETE ON org_exhibitions
FOR EACH ROW EXECUTE FUNCTION starpage_org_exhibition_command_guard();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM org_operation_requests WHERE kind IN ('exhibition.create','exhibition.update','exhibition.delete') AND result IS NOT NULL) THEN
    RAISE EXCEPTION 'institution exhibition downgrade would remove committed command boundaries';
  END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER org_exhibitions_command_guard ON org_exhibitions;
DROP FUNCTION starpage_org_exhibition_command_guard();
