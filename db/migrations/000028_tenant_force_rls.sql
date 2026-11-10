-- +goose Up
CREATE FUNCTION starpage_current_organization() RETURNS text
LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting('app.organization_id', true), '')
$$;

ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE organizations FORCE ROW LEVEL SECURITY;
CREATE POLICY organizations_tenant_isolation ON organizations
  USING (id = starpage_current_organization())
  WITH CHECK (id = starpage_current_organization());

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;
CREATE POLICY users_tenant_isolation ON users
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE org_admins ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_admins FORCE ROW LEVEL SECURITY;
CREATE POLICY org_admins_tenant_isolation ON org_admins
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE org_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_members FORCE ROW LEVEL SECURITY;
CREATE POLICY org_members_tenant_isolation ON org_members
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE org_member_classes ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_member_classes FORCE ROW LEVEL SECURITY;
CREATE POLICY org_member_classes_tenant_isolation ON org_member_classes
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE assets FORCE ROW LEVEL SECURITY;
CREATE POLICY assets_tenant_isolation ON assets
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY audit_logs_tenant_isolation ON audit_logs
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE schools ENABLE ROW LEVEL SECURITY;
ALTER TABLE schools FORCE ROW LEVEL SECURITY;
CREATE POLICY schools_tenant_isolation ON schools
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE courses ENABLE ROW LEVEL SECURITY;
ALTER TABLE courses FORCE ROW LEVEL SECURITY;
CREATE POLICY courses_tenant_isolation ON courses
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE classes ENABLE ROW LEVEL SECURITY;
ALTER TABLE classes FORCE ROW LEVEL SECURITY;
CREATE POLICY classes_tenant_isolation ON classes
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY assignments_tenant_isolation ON assignments
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE org_quotas ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_quotas FORCE ROW LEVEL SECURITY;
CREATE POLICY org_quotas_tenant_isolation ON org_quotas
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE org_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_templates FORCE ROW LEVEL SECURITY;
CREATE POLICY org_templates_tenant_isolation ON org_templates
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE org_exhibitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_exhibitions FORCE ROW LEVEL SECURITY;
CREATE POLICY org_exhibitions_tenant_isolation ON org_exhibitions
  USING (organization_id = starpage_current_organization())
  WITH CHECK (organization_id = starpage_current_organization());

ALTER TABLE lessons ENABLE ROW LEVEL SECURITY;
ALTER TABLE lessons FORCE ROW LEVEL SECURITY;
CREATE POLICY lessons_tenant_isolation ON lessons
  USING (EXISTS (
    SELECT 1 FROM courses
    WHERE courses.id = lessons.course_id
      AND courses.organization_id = starpage_current_organization()
  ))
  WITH CHECK (EXISTS (
    SELECT 1 FROM courses
    WHERE courses.id = lessons.course_id
      AND courses.organization_id = starpage_current_organization()
  ));

ALTER TABLE class_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE class_members FORCE ROW LEVEL SECURITY;
CREATE POLICY class_members_tenant_isolation ON class_members
  USING (EXISTS (
    SELECT 1 FROM classes
    WHERE classes.id = class_members.class_id
      AND classes.organization_id = starpage_current_organization()
  ))
  WITH CHECK (EXISTS (
    SELECT 1 FROM classes
    WHERE classes.id = class_members.class_id
      AND classes.organization_id = starpage_current_organization()
  ));

ALTER TABLE submissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE submissions FORCE ROW LEVEL SECURITY;
CREATE POLICY submissions_tenant_isolation ON submissions
  USING (EXISTS (
    SELECT 1 FROM assignments
    WHERE assignments.id = submissions.assignment_id
      AND assignments.organization_id = starpage_current_organization()
  ))
  WITH CHECK (EXISTS (
    SELECT 1 FROM assignments
    WHERE assignments.id = submissions.assignment_id
      AND assignments.organization_id = starpage_current_organization()
  ));

-- +goose Down
DROP POLICY IF EXISTS submissions_tenant_isolation ON submissions;
ALTER TABLE submissions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE submissions DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS class_members_tenant_isolation ON class_members;
ALTER TABLE class_members NO FORCE ROW LEVEL SECURITY;
ALTER TABLE class_members DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS lessons_tenant_isolation ON lessons;
ALTER TABLE lessons NO FORCE ROW LEVEL SECURITY;
ALTER TABLE lessons DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS org_exhibitions_tenant_isolation ON org_exhibitions;
ALTER TABLE org_exhibitions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE org_exhibitions DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS org_templates_tenant_isolation ON org_templates;
ALTER TABLE org_templates NO FORCE ROW LEVEL SECURITY;
ALTER TABLE org_templates DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS org_quotas_tenant_isolation ON org_quotas;
ALTER TABLE org_quotas NO FORCE ROW LEVEL SECURITY;
ALTER TABLE org_quotas DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS assignments_tenant_isolation ON assignments;
ALTER TABLE assignments NO FORCE ROW LEVEL SECURITY;
ALTER TABLE assignments DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS classes_tenant_isolation ON classes;
ALTER TABLE classes NO FORCE ROW LEVEL SECURITY;
ALTER TABLE classes DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS courses_tenant_isolation ON courses;
ALTER TABLE courses NO FORCE ROW LEVEL SECURITY;
ALTER TABLE courses DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS schools_tenant_isolation ON schools;
ALTER TABLE schools NO FORCE ROW LEVEL SECURITY;
ALTER TABLE schools DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS audit_logs_tenant_isolation ON audit_logs;
ALTER TABLE audit_logs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE audit_logs DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS assets_tenant_isolation ON assets;
ALTER TABLE assets NO FORCE ROW LEVEL SECURITY;
ALTER TABLE assets DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS org_member_classes_tenant_isolation ON org_member_classes;
ALTER TABLE org_member_classes NO FORCE ROW LEVEL SECURITY;
ALTER TABLE org_member_classes DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS org_members_tenant_isolation ON org_members;
ALTER TABLE org_members NO FORCE ROW LEVEL SECURITY;
ALTER TABLE org_members DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS org_admins_tenant_isolation ON org_admins;
ALTER TABLE org_admins NO FORCE ROW LEVEL SECURITY;
ALTER TABLE org_admins DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS users_tenant_isolation ON users;
ALTER TABLE users NO FORCE ROW LEVEL SECURITY;
ALTER TABLE users DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS organizations_tenant_isolation ON organizations;
ALTER TABLE organizations NO FORCE ROW LEVEL SECURITY;
ALTER TABLE organizations DISABLE ROW LEVEL SECURITY;
DROP FUNCTION IF EXISTS starpage_current_organization();
