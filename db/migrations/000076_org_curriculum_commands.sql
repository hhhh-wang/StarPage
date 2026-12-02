-- +goose Up
ALTER TABLE org_templates ALTER COLUMN usage_count TYPE bigint;

-- 首次教育快照投影只负责建立原数据；初始化完成后，课程、课时和模板只能经当前机构命令修改。
-- +goose StatementBegin
CREATE FUNCTION starpage_org_curriculum_command_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  target_id text;
  target_org text;
  target_kind text;
  required_permission text;
  lesson_course_id text;
  old_row jsonb;
  new_row jsonb;
  initial_projection boolean;
BEGIN
  IF TG_TABLE_NAME='courses' THEN
    target_kind := 'course';
    required_permission := 'courses.write';
  ELSIF TG_TABLE_NAME='lessons' THEN
    target_kind := 'course';
    required_permission := 'courses.write';
  ELSIF TG_TABLE_NAME='org_templates' THEN
    target_kind := 'template';
    required_permission := current_setting('app.org_curriculum_permission',true);
  ELSE
    RAISE EXCEPTION 'curriculum command guard cannot be reused for another table';
  END IF;

  IF TG_OP<>'INSERT' THEN old_row := to_jsonb(OLD); END IF;
  IF TG_OP<>'DELETE' THEN new_row := to_jsonb(NEW); END IF;
  IF TG_OP='DELETE' THEN
    target_id := old_row->>'id';
    IF TG_TABLE_NAME='lessons' THEN
      lesson_course_id := old_row->>'course_id';
      SELECT organization_id INTO target_org FROM courses WHERE id=lesson_course_id;
    ELSE
      target_org := old_row->>'organization_id';
    END IF;
  ELSE
    target_id := new_row->>'id';
    IF TG_TABLE_NAME='lessons' THEN
      lesson_course_id := new_row->>'course_id';
      SELECT organization_id INTO target_org FROM courses WHERE id=lesson_course_id;
    ELSE
      target_org := new_row->>'organization_id';
    END IF;
  END IF;

  initial_projection := COALESCE(current_setting('app.repository_projection',true)='1',false)
    AND current_setting('app.org_curriculum_backfill',true)='1'
    AND NOT EXISTS(SELECT 1 FROM application_state WHERE id='default' AND education_projection_version=1);
  IF initial_projection THEN
    IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
  END IF;
  -- 平台公共课程及其课时不属于机构课程命令边界，继续由平台后台事务维护。
  IF target_org IS NULL THEN
    IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
  END IF;
  IF TG_OP='UPDATE' AND current_setting('app.repository_projection',true)='1'
    AND new_row-'source_timestamps'=old_row-'source_timestamps'
    AND new_row->'source_timestamps'->>'schemaVersion'='1'
    AND jsonb_typeof(new_row->'source_timestamps'->'values')='object' THEN
    RETURN NEW;
  END IF;

  IF current_setting('app.org_curriculum_command',true) IS DISTINCT FROM target_kind
    OR current_setting('app.org_command',true) IS DISTINCT FROM '1'
    OR current_setting('app.org_command_permission',true) IS DISTINCT FROM required_permission
    OR current_setting('app.org_curriculum_permission',true) IS DISTINCT FROM required_permission
    OR current_setting('app.org_curriculum_target',true) IS DISTINCT FROM (
      CASE WHEN TG_TABLE_NAME='lessons'
        THEN lesson_course_id
        ELSE target_id
      END
    )
    OR current_setting('app.organization_id',true) IS DISTINCT FROM target_org
    OR NOT (
      required_permission='courses.write'
      AND EXISTS(SELECT 1 FROM org_admins a
        WHERE a.id=current_setting('app.org_command_subject',true)
          AND a.organization_id=target_org AND a.status='active'
          AND a.role IN ('owner','org_admin','admin'))
      OR required_permission='courses.read'
      AND (
        EXISTS(SELECT 1 FROM org_admins a
          WHERE a.id=current_setting('app.org_command_subject',true)
            AND a.organization_id=target_org AND a.status='active'
            AND a.role IN ('owner','org_admin','admin'))
        OR EXISTS(SELECT 1 FROM users u JOIN org_members m
          ON m.user_id=u.id AND m.organization_id=u.organization_id
          WHERE u.id=current_setting('app.org_command_subject',true)
            AND u.organization_id=target_org AND u.role='teacher' AND u.status='active' AND u.deleted_at IS NULL
            AND m.role='teacher' AND m.status='active')
      )
    ) THEN
    RAISE EXCEPTION 'curriculum mutation requires its current scoped command (table=%, op=%, kind=%, permission=%, target=%, projection=%, initial=%, query=% old_ts=% new_ts=%)',
      TG_TABLE_NAME, TG_OP, current_setting('app.org_curriculum_command',true),
      current_setting('app.org_curriculum_permission',true), current_setting('app.org_curriculum_target',true),
      current_setting('app.repository_projection',true), initial_projection, current_query(),
      old_row->'source_timestamps', new_row->'source_timestamps';
  END IF;

  IF TG_TABLE_NAME='courses' AND TG_OP='UPDATE' THEN
    IF new_row->>'id' IS DISTINCT FROM old_row->>'id'
      OR new_row->>'organization_id' IS DISTINCT FROM old_row->>'organization_id'
      OR new_row->>'created_at' IS DISTINCT FROM old_row->>'created_at' THEN
      RAISE EXCEPTION 'institution course identity is immutable';
    END IF;
  ELSIF TG_TABLE_NAME='lessons' AND TG_OP='UPDATE' THEN
    IF new_row->>'id' IS DISTINCT FROM old_row->>'id'
      OR new_row->>'course_id' IS DISTINCT FROM old_row->>'course_id' THEN
      RAISE EXCEPTION 'institution lesson identity is immutable';
    END IF;
  ELSIF TG_TABLE_NAME='org_templates' AND TG_OP='UPDATE'
    AND current_setting('app.org_curriculum_operation',true)='use' THEN
    IF new_row->>'id' IS DISTINCT FROM old_row->>'id'
      OR new_row->>'organization_id' IS DISTINCT FROM old_row->>'organization_id'
      OR new_row->>'created_at' IS DISTINCT FROM old_row->>'created_at'
      OR new_row->>'created_by' IS DISTINCT FROM old_row->>'created_by'
      OR new_row->>'title' IS DISTINCT FROM old_row->>'title'
      OR new_row->>'type' IS DISTINCT FROM old_row->>'type'
      OR new_row->>'grade' IS DISTINCT FROM old_row->>'grade'
      OR new_row->>'subject' IS DISTINCT FROM old_row->>'subject'
      OR new_row->>'summary' IS DISTINCT FROM old_row->>'summary'
      OR new_row->>'content' IS DISTINCT FROM old_row->>'content'
      OR new_row->'tags' IS DISTINCT FROM old_row->'tags'
      OR new_row->>'status' IS DISTINCT FROM old_row->>'status'
      OR new_row->>'updated_at' IS DISTINCT FROM old_row->>'updated_at'
      OR (new_row->>'usage_count')::bigint IS DISTINCT FROM (old_row->>'usage_count')::bigint+1 THEN
      RAISE EXCEPTION 'institution template use cannot change template content';
    END IF;
  END IF;

  IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
END $$;
-- +goose StatementEnd

CREATE TRIGGER courses_org_curriculum_command_guard BEFORE INSERT OR UPDATE OR DELETE ON courses
FOR EACH ROW EXECUTE FUNCTION starpage_org_curriculum_command_guard();
CREATE TRIGGER lessons_org_curriculum_command_guard BEFORE INSERT OR UPDATE OR DELETE ON lessons
FOR EACH ROW EXECUTE FUNCTION starpage_org_curriculum_command_guard();
CREATE TRIGGER org_templates_org_curriculum_command_guard BEFORE INSERT OR UPDATE OR DELETE ON org_templates
FOR EACH ROW EXECUTE FUNCTION starpage_org_curriculum_command_guard();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM org_operation_requests WHERE kind IN ('course.create','course.update','template.create','template.update','template.use'))
    OR EXISTS(SELECT 1 FROM org_templates WHERE usage_count>2147483647) THEN
    RAISE EXCEPTION 'institution curriculum downgrade would remove committed command boundaries or count precision';
  END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER org_templates_org_curriculum_command_guard ON org_templates;
DROP TRIGGER lessons_org_curriculum_command_guard ON lessons;
DROP TRIGGER courses_org_curriculum_command_guard ON courses;
DROP FUNCTION starpage_org_curriculum_command_guard();
ALTER TABLE org_templates ALTER COLUMN usage_count TYPE integer USING usage_count::integer;
