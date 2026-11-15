-- +goose Up
ALTER TABLE application_state ADD COLUMN education_projection_version integer NOT NULL DEFAULT 0 CHECK (education_projection_version IN (0,1));
ALTER TABLE courses ADD COLUMN lesson_count integer NOT NULL DEFAULT 0,ADD COLUMN duration_minutes integer NOT NULL DEFAULT 0,ADD COLUMN student_count integer NOT NULL DEFAULT 0,ADD COLUMN rating double precision NOT NULL DEFAULT 0;
ALTER TABLE classes ADD COLUMN teacher_name text NOT NULL DEFAULT '',ADD COLUMN student_count integer NOT NULL DEFAULT 0;
ALTER TABLE lessons ADD COLUMN business_sort integer NOT NULL DEFAULT 0;
ALTER TABLE assignments ADD COLUMN submitted_count integer NOT NULL DEFAULT 0,ADD COLUMN total_count integer NOT NULL DEFAULT 0;
ALTER TABLE submissions
  ADD COLUMN organization_id text REFERENCES organizations(id),ADD COLUMN class_id text REFERENCES classes(id),
  ADD COLUMN student_name text NOT NULL DEFAULT '',ADD COLUMN content text NOT NULL DEFAULT '',ADD COLUMN reviewed_by_label text NOT NULL DEFAULT '';
ALTER TABLE lessons DROP CONSTRAINT lessons_course_id_sort_order_key;
ALTER TABLE lessons ADD CONSTRAINT lessons_course_sort_key UNIQUE(course_id,sort_order) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE lessons ADD CONSTRAINT lessons_id_course_key UNIQUE(id,course_id);
CREATE TABLE course_lesson_progress (
  user_id text NOT NULL REFERENCES users(id),course_id text NOT NULL REFERENCES courses(id) ON DELETE RESTRICT,lesson_id text NOT NULL,completed_at timestamptz NOT NULL,
  PRIMARY KEY(user_id,course_id,lesson_id),FOREIGN KEY(lesson_id,course_id) REFERENCES lessons(id,course_id) ON DELETE RESTRICT
);
CREATE TABLE org_featured_works (
  organization_id text NOT NULL REFERENCES organizations(id),work_id text NOT NULL REFERENCES works(id) ON DELETE RESTRICT,
  note text NOT NULL DEFAULT '',sort integer NOT NULL,featured_by text NOT NULL DEFAULT '',featured_at timestamptz NOT NULL,
  PRIMARY KEY(organization_id,work_id)
);

DROP TRIGGER courses_touch_updated_at ON courses;
CREATE TRIGGER courses_touch_updated_at BEFORE UPDATE ON courses FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER lessons_touch_updated_at ON lessons;
CREATE TRIGGER lessons_touch_updated_at BEFORE UPDATE ON lessons FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER classes_touch_updated_at ON classes;
CREATE TRIGGER classes_touch_updated_at BEFORE UPDATE ON classes FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER assignments_touch_updated_at ON assignments;
CREATE TRIGGER assignments_touch_updated_at BEFORE UPDATE ON assignments FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER submissions_touch_updated_at ON submissions;
CREATE TRIGGER submissions_touch_updated_at BEFORE UPDATE ON submissions FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER consultations_touch_updated_at ON consultations;
CREATE TRIGGER consultations_touch_updated_at BEFORE UPDATE ON consultations FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();

CREATE POLICY courses_public_read ON courses FOR SELECT USING (organization_id IS NULL AND status='published');
CREATE POLICY courses_platform_read ON courses FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY organizations_education_read ON organizations FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY works_institution_read ON works FOR SELECT USING (current_setting('app.identity_kind',true) IN ('org_admin','org_user') AND EXISTS(SELECT 1 FROM users WHERE users.id=works.owner_id AND users.organization_id=starpage_current_organization()));
CREATE POLICY lessons_public_read ON lessons FOR SELECT USING (EXISTS(SELECT 1 FROM courses WHERE courses.id=course_id AND courses.organization_id IS NULL AND courses.status='published'));
CREATE POLICY lessons_platform_read ON lessons FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY classes_platform_read ON classes FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY assignments_platform_read ON assignments FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY submissions_platform_read ON submissions FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY class_courses_platform_read ON class_courses FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY class_members_platform_read ON class_members FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY courses_projection_write ON courses USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY lessons_projection_write ON lessons USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE course_lesson_progress ENABLE ROW LEVEL SECURITY;
ALTER TABLE course_lesson_progress FORCE ROW LEVEL SECURITY;
CREATE POLICY lesson_progress_scope ON course_lesson_progress USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='education' OR
  EXISTS(SELECT 1 FROM users WHERE users.id=user_id AND users.organization_id=starpage_current_organization())) WITH CHECK (user_id=current_setting('app.user_id',true));
ALTER TABLE org_featured_works ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_featured_works FORCE ROW LEVEL SECURITY;
CREATE POLICY org_featured_scope ON org_featured_works USING (organization_id=starpage_current_organization() OR current_setting('app.platform_read_scope',true)='education') WITH CHECK (organization_id=starpage_current_organization());
CREATE POLICY org_templates_platform_read ON org_templates FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');
CREATE POLICY org_exhibitions_platform_read ON org_exhibitions FOR SELECT USING (current_setting('app.platform_read_scope',true)='education');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE education_projection_version<>0) OR EXISTS(SELECT 1 FROM course_lesson_progress) OR EXISTS(SELECT 1 FROM org_featured_works) OR
     EXISTS(SELECT 1 FROM courses WHERE lesson_count<>0 OR duration_minutes<>0 OR student_count<>0 OR rating<>0) OR
     EXISTS(SELECT 1 FROM classes WHERE teacher_name<>'' OR student_count<>0) OR EXISTS(SELECT 1 FROM assignments WHERE submitted_count<>0 OR total_count<>0) OR
     EXISTS(SELECT 1 FROM submissions WHERE organization_id IS NOT NULL OR class_id IS NOT NULL OR student_name<>'' OR content<>'' OR reviewed_by_label<>'') THEN
    RAISE EXCEPTION 'education downgrade would lose learning or teaching data'; END IF;
END $$;
-- +goose StatementEnd
DROP POLICY courses_public_read ON courses;
DROP POLICY courses_platform_read ON courses;
DROP POLICY organizations_education_read ON organizations;
DROP POLICY works_institution_read ON works;
DROP POLICY lessons_public_read ON lessons;
DROP POLICY lessons_platform_read ON lessons;
DROP POLICY classes_platform_read ON classes;
DROP POLICY assignments_platform_read ON assignments;
DROP POLICY submissions_platform_read ON submissions;
DROP POLICY class_courses_platform_read ON class_courses;
DROP POLICY class_members_platform_read ON class_members;
DROP POLICY courses_projection_write ON courses;
DROP POLICY lessons_projection_write ON lessons;
DROP POLICY org_templates_platform_read ON org_templates;
DROP POLICY org_exhibitions_platform_read ON org_exhibitions;
DROP TABLE org_featured_works,course_lesson_progress;
ALTER TABLE lessons DROP CONSTRAINT lessons_id_course_key,DROP CONSTRAINT lessons_course_sort_key;
ALTER TABLE lessons ADD CONSTRAINT lessons_course_id_sort_order_key UNIQUE(course_id,sort_order);
DROP TRIGGER courses_touch_updated_at ON courses;
CREATE TRIGGER courses_touch_updated_at BEFORE UPDATE ON courses FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER lessons_touch_updated_at ON lessons;
CREATE TRIGGER lessons_touch_updated_at BEFORE UPDATE ON lessons FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER classes_touch_updated_at ON classes;
CREATE TRIGGER classes_touch_updated_at BEFORE UPDATE ON classes FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER assignments_touch_updated_at ON assignments;
CREATE TRIGGER assignments_touch_updated_at BEFORE UPDATE ON assignments FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER submissions_touch_updated_at ON submissions;
CREATE TRIGGER submissions_touch_updated_at BEFORE UPDATE ON submissions FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER consultations_touch_updated_at ON consultations;
CREATE TRIGGER consultations_touch_updated_at BEFORE UPDATE ON consultations FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
ALTER TABLE courses DROP COLUMN lesson_count,DROP COLUMN duration_minutes,DROP COLUMN student_count,DROP COLUMN rating;
ALTER TABLE lessons DROP COLUMN business_sort;
ALTER TABLE classes DROP COLUMN teacher_name,DROP COLUMN student_count;
ALTER TABLE assignments DROP COLUMN submitted_count,DROP COLUMN total_count;
ALTER TABLE submissions DROP COLUMN organization_id,DROP COLUMN class_id,DROP COLUMN student_name,DROP COLUMN content,DROP COLUMN reviewed_by_label;
ALTER TABLE application_state DROP COLUMN education_projection_version;
