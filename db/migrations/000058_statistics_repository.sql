-- +goose Up
ALTER TABLE application_state ADD COLUMN statistics_projection_version integer NOT NULL DEFAULT 0 CHECK (statistics_projection_version IN (0,1));
ALTER TABLE submissions DROP CONSTRAINT submissions_status_check;
ALTER TABLE submissions ADD CONSTRAINT submissions_status_check CHECK (status IN ('draft','submitted','graded','returned','reviewed'));
-- +goose StatementBegin
DO $$ DECLARE target text; BEGIN
  FOREACH target IN ARRAY ARRAY['generation_jobs','point_ledger','user_activity_events','audit_logs','orders','course_lesson_progress'] LOOP
    EXECUTE format('ALTER TABLE %I ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT ''{}''::jsonb',target);
    EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I CHECK (COALESCE(source_timestamps=''{}''::jsonb OR
      (jsonb_typeof(source_timestamps)=''object'' AND source_timestamps->''schemaVersion''=''1''::jsonb AND jsonb_typeof(source_timestamps->''values'')=''object''),false))',target,target||'_source_timestamps_check');
  END LOOP;
END $$;
CREATE FUNCTION starpage_statistics_subject_visible(subject text) RETURNS boolean LANGUAGE sql STABLE AS $$
SELECT COALESCE(current_setting('app.statistics_scope',true) IN ('platform','runtime') OR
  current_setting('app.statistics_scope',true)='organization' AND subject IN
    (SELECT jsonb_array_elements_text(COALESCE(NULLIF(current_setting('app.statistics_subjects',true),''),'[]')::jsonb)),false);
$$;
CREATE OR REPLACE FUNCTION starpage_immutable_point_ledger() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND OLD.ledger_order IS NULL AND NEW.ledger_order IS NOT NULL
    AND (to_jsonb(OLD)-'ledger_order')=(to_jsonb(NEW)-'ledger_order') THEN RETURN NEW; END IF;
  IF TG_OP='UPDATE' AND current_setting('app.repository_projection',true)='1' AND current_setting('app.statistics_backfill',true)='1'
    AND OLD.source_timestamps='{}'::jsonb AND to_jsonb(OLD)-'source_timestamps'=to_jsonb(NEW)-'source_timestamps' THEN RETURN NEW; END IF;
  RAISE EXCEPTION 'point ledger is append-only';
END $$;
CREATE OR REPLACE FUNCTION starpage_operations_history_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND TG_TABLE_NAME IN ('audit_logs','user_activity_events') AND current_setting('app.repository_projection',true)='1'
    AND current_setting('app.statistics_backfill',true)='1' AND to_jsonb(OLD)->'source_timestamps'='{}'::jsonb
    AND to_jsonb(OLD)-'source_timestamps'=to_jsonb(NEW)-'source_timestamps' THEN RETURN NEW; END IF;
  IF TG_TABLE_NAME='audit_logs' THEN
    IF TG_OP='UPDATE' AND current_setting('app.operations_initial_projection',true)='1'
      AND OLD.ip_text='' AND to_jsonb(NEW)-'ip_text'=to_jsonb(OLD)-'ip_text' THEN RETURN NEW; END IF;
  END IF;
  RAISE EXCEPTION 'operations history is append-only';
END $$;
-- +goose StatementEnd
CREATE POLICY users_statistics ON users FOR SELECT USING (starpage_statistics_subject_visible(id));
CREATE POLICY works_statistics ON works FOR SELECT USING (starpage_statistics_subject_visible(owner_id));
CREATE POLICY jobs_statistics ON generation_jobs FOR SELECT USING (starpage_statistics_subject_visible(owner_id));
CREATE POLICY point_accounts_statistics ON point_accounts FOR SELECT USING (starpage_statistics_subject_visible(user_id));
CREATE POLICY point_ledger_statistics ON point_ledger FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY publications_statistics ON publications FOR SELECT USING (starpage_statistics_subject_visible(author_id));
CREATE POLICY organizations_statistics ON organizations FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY members_statistics ON org_members FOR SELECT USING (starpage_statistics_subject_visible(user_id));
CREATE POLICY member_classes_statistics ON org_member_classes FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY classes_statistics ON classes FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY class_courses_statistics ON class_courses FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY courses_statistics ON courses FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY lessons_statistics ON lessons FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY assignments_statistics ON assignments FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY submissions_statistics ON submissions FOR SELECT USING (starpage_statistics_subject_visible(student_id));
CREATE POLICY lesson_progress_statistics ON course_lesson_progress FOR SELECT USING (starpage_statistics_subject_visible(user_id));
CREATE POLICY orders_statistics ON orders FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY user_events_statistics ON user_activity_events FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY reviews_statistics ON publication_reviews FOR SELECT USING (current_setting('app.statistics_scope',true) IN ('platform','runtime'));
CREATE POLICY reports_statistics ON reports FOR SELECT USING (current_setting('app.statistics_scope',true)='platform');
CREATE POLICY audit_statistics ON audit_logs FOR SELECT USING (current_setting('app.statistics_scope',true) IN ('platform','runtime'));
CREATE POLICY assets_statistics ON assets FOR SELECT USING (current_setting('app.statistics_scope',true)='runtime');

-- +goose Down
-- +goose StatementBegin
DO $$ DECLARE target text; populated boolean; BEGIN
  IF EXISTS(SELECT 1 FROM submissions WHERE status='reviewed') THEN
    RAISE EXCEPTION 'statistics downgrade would lose reviewed submission state'; END IF;
  IF EXISTS(SELECT 1 FROM application_state WHERE statistics_projection_version<>0) THEN
    RAISE EXCEPTION 'statistics downgrade would lose original observation precision'; END IF;
  FOREACH target IN ARRAY ARRAY['generation_jobs','point_ledger','user_activity_events','audit_logs','orders','course_lesson_progress'] LOOP
    EXECUTE format('SELECT EXISTS(SELECT 1 FROM %I WHERE source_timestamps<>''{}''::jsonb)',target) INTO populated;
    IF populated THEN RAISE EXCEPTION 'statistics downgrade would lose original observation precision'; END IF;
  END LOOP;
END $$;
CREATE OR REPLACE FUNCTION starpage_immutable_point_ledger() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND OLD.ledger_order IS NULL AND NEW.ledger_order IS NOT NULL
    AND (to_jsonb(OLD)-'ledger_order')=(to_jsonb(NEW)-'ledger_order') THEN RETURN NEW; END IF;
  RAISE EXCEPTION 'point ledger is append-only';
END $$;
CREATE OR REPLACE FUNCTION starpage_operations_history_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_TABLE_NAME='audit_logs' THEN
    IF TG_OP='UPDATE' AND current_setting('app.operations_initial_projection',true)='1'
      AND OLD.ip_text='' AND to_jsonb(NEW)-'ip_text'=to_jsonb(OLD)-'ip_text' THEN RETURN NEW; END IF;
  END IF;
  RAISE EXCEPTION 'operations history is append-only';
END $$;
-- +goose StatementEnd
DROP POLICY users_statistics ON users;
DROP POLICY works_statistics ON works;
DROP POLICY jobs_statistics ON generation_jobs;
DROP POLICY point_accounts_statistics ON point_accounts;
DROP POLICY point_ledger_statistics ON point_ledger;
DROP POLICY publications_statistics ON publications;
DROP POLICY organizations_statistics ON organizations;
DROP POLICY members_statistics ON org_members;
DROP POLICY member_classes_statistics ON org_member_classes;
DROP POLICY classes_statistics ON classes;
DROP POLICY class_courses_statistics ON class_courses;
DROP POLICY courses_statistics ON courses;
DROP POLICY lessons_statistics ON lessons;
DROP POLICY assignments_statistics ON assignments;
DROP POLICY submissions_statistics ON submissions;
DROP POLICY lesson_progress_statistics ON course_lesson_progress;
DROP POLICY orders_statistics ON orders;
DROP POLICY user_events_statistics ON user_activity_events;
DROP POLICY reviews_statistics ON publication_reviews;
DROP POLICY reports_statistics ON reports;
DROP POLICY audit_statistics ON audit_logs;
DROP POLICY assets_statistics ON assets;
DROP FUNCTION starpage_statistics_subject_visible(text);
-- +goose StatementBegin
DO $$ DECLARE target text; BEGIN
  FOREACH target IN ARRAY ARRAY['generation_jobs','point_ledger','user_activity_events','audit_logs','orders','course_lesson_progress'] LOOP
    EXECUTE format('ALTER TABLE %I DROP COLUMN source_timestamps',target);
  END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE application_state DROP COLUMN statistics_projection_version;
ALTER TABLE submissions DROP CONSTRAINT submissions_status_check;
ALTER TABLE submissions ADD CONSTRAINT submissions_status_check CHECK (status IN ('draft','submitted','graded','returned'));
