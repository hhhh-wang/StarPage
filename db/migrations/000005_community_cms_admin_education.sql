-- +goose Up
CREATE TABLE publications (
  id text PRIMARY KEY,
  work_id text NOT NULL REFERENCES works(id) ON DELETE RESTRICT,
  revision_id text NOT NULL REFERENCES editor_revisions(id) ON DELETE RESTRICT,
  revision bigint NOT NULL,
  title text NOT NULL,
  summary text NOT NULL DEFAULT '',
  author_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  cover_url text NOT NULL DEFAULT '',
  ratio text NOT NULL,
  tags jsonb NOT NULL DEFAULT '[]'::jsonb,
  series_id text REFERENCES series(id) ON DELETE SET NULL,
  style text NOT NULL DEFAULT '',
  age_range text NOT NULL DEFAULT '',
  snapshot jsonb NOT NULL,
  status text NOT NULL CHECK (status IN ('pending', 'published', 'rejected', 'unpublished', 'removed', 'superseded', 'archived')),
  review_note text NOT NULL DEFAULT '',
  like_count bigint NOT NULL DEFAULT 0 CHECK (like_count >= 0),
  favorite_count bigint NOT NULL DEFAULT 0 CHECK (favorite_count >= 0),
  view_count bigint NOT NULL DEFAULT 0 CHECK (view_count >= 0),
  published_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX publications_public_idx ON publications (status, published_at DESC);
CREATE INDEX publications_author_idx ON publications (author_id, created_at DESC);
CREATE INDEX publications_work_idx ON publications (work_id, revision DESC);

CREATE TABLE publication_pages (
  publication_id text NOT NULL REFERENCES publications(id) ON DELETE CASCADE,
  page_id text NOT NULL,
  page_index integer NOT NULL,
  kind text NOT NULL,
  ratio text NOT NULL,
  background_url text NOT NULL DEFAULT '',
  narration text NOT NULL DEFAULT '',
  objects jsonb NOT NULL DEFAULT '[]'::jsonb,
  audio_asset_id text REFERENCES assets(id) ON DELETE SET NULL,
  PRIMARY KEY (publication_id, page_id)
);
CREATE INDEX publication_pages_order_idx ON publication_pages (publication_id, page_index);

CREATE TABLE likes (
  publication_id text NOT NULL REFERENCES publications(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (publication_id, user_id)
);

CREATE TABLE favorites (
  publication_id text NOT NULL REFERENCES publications(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (publication_id, user_id)
);

CREATE TABLE comments (
  id text PRIMARY KEY,
  publication_id text NOT NULL REFERENCES publications(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  content text NOT NULL,
  status text NOT NULL CHECK (status IN ('visible', 'pending', 'hidden', 'deleted')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX comments_publication_idx ON comments (publication_id, status, created_at);

CREATE TABLE reports (
  id text PRIMARY KEY,
  reporter_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  publication_id text NOT NULL REFERENCES publications(id) ON DELETE CASCADE,
  reason text NOT NULL,
  detail text NOT NULL DEFAULT '',
  status text NOT NULL CHECK (status IN ('pending', 'processing', 'resolved', 'rejected')),
  resolution text NOT NULL DEFAULT '',
  handled_by text REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  resolved_at timestamptz
);
CREATE INDEX reports_status_idx ON reports (status, created_at);

CREATE TABLE view_events (
  id text PRIMARY KEY,
  publication_id text NOT NULL REFERENCES publications(id) ON DELETE CASCADE,
  user_id text REFERENCES users(id) ON DELETE SET NULL,
  session_hash text NOT NULL DEFAULT '',
  ip_hash text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX view_events_publication_idx ON view_events (publication_id, created_at DESC);

CREATE TABLE articles (
  id text PRIMARY KEY,
  type text NOT NULL CHECK (type IN ('blog', 'changelog', 'tutorial')),
  title text NOT NULL,
  slug citext NOT NULL UNIQUE,
  summary text NOT NULL DEFAULT '',
  content text NOT NULL DEFAULT '',
  cover_url text NOT NULL DEFAULT '',
  tags jsonb NOT NULL DEFAULT '[]'::jsonb,
  status text NOT NULL CHECK (status IN ('draft', 'pending', 'published', 'archived')),
  seo_keywords text NOT NULL DEFAULT '',
  published_at timestamptz,
  created_by text REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX articles_public_idx ON articles (status, type, published_at DESC);

CREATE TABLE banners (
  id text PRIMARY KEY,
  title text NOT NULL,
  subtitle text NOT NULL DEFAULT '',
  image_url text NOT NULL DEFAULT '',
  link text NOT NULL DEFAULT '',
  placement text NOT NULL,
  sort integer NOT NULL DEFAULT 0,
  enabled boolean NOT NULL DEFAULT true,
  starts_at timestamptz,
  ends_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE activities (
  id text PRIMARY KEY,
  title text NOT NULL,
  cover_url text NOT NULL DEFAULT '',
  level text NOT NULL DEFAULT '',
  kind text NOT NULL DEFAULT '',
  summary text NOT NULL DEFAULT '',
  content text NOT NULL DEFAULT '',
  location text NOT NULL DEFAULT '',
  start_at timestamptz NOT NULL,
  end_at timestamptz NOT NULL,
  signup_count integer NOT NULL DEFAULT 0,
  capacity integer NOT NULL DEFAULT 0,
  status text NOT NULL CHECK (status IN ('draft', 'published', 'closed', 'archived')),
  featured boolean NOT NULL DEFAULT false,
  created_by text REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX activities_public_idx ON activities (status, start_at);

CREATE TABLE activity_signups (
  id text primary key,
  activity_id text NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
  user_id text REFERENCES users(id) ON DELETE SET NULL,
  school text NOT NULL DEFAULT '',
  contact text NOT NULL,
  phone text NOT NULL,
  status text NOT NULL CHECK (status IN ('pending', 'approved', 'rejected', 'waitlisted')),
  form_data jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE notices (
  id text PRIMARY KEY,
  title text NOT NULL,
  body text NOT NULL,
  level text NOT NULL DEFAULT 'info',
  link text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE faqs (
  id text PRIMARY KEY,
  category text NOT NULL,
  question text NOT NULL,
  answer text NOT NULL,
  sort integer NOT NULL DEFAULT 0,
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE feedback (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  content text NOT NULL,
  contact text NOT NULL DEFAULT '',
  images jsonb NOT NULL DEFAULT '[]'::jsonb,
  status text NOT NULL CHECK (status IN ('pending', 'processing', 'resolved', 'rejected')),
  reply text NOT NULL DEFAULT '',
  replied_by text REFERENCES admin_users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX feedback_status_idx ON feedback (status, created_at);

CREATE TABLE audit_logs (
  id text PRIMARY KEY,
  actor_id text NOT NULL,
  actor_type text NOT NULL CHECK (actor_type IN ('user', 'admin', 'organization', 'system')),
  actor_name text NOT NULL DEFAULT '',
  organization_id text REFERENCES organizations(id) ON DELETE SET NULL,
  action text NOT NULL,
  resource_type text NOT NULL,
  resource_id text NOT NULL,
  summary text NOT NULL DEFAULT '',
  before_value jsonb,
  after_value jsonb,
  ip inet,
  request_id text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_actor_idx ON audit_logs (actor_id, created_at DESC);
CREATE INDEX audit_logs_resource_idx ON audit_logs (resource_type, resource_id, created_at DESC);
CREATE INDEX audit_logs_org_idx ON audit_logs (organization_id, created_at DESC) WHERE organization_id IS NOT NULL;

CREATE TABLE feature_flags (
  key text PRIMARY KEY,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT false,
  scope text NOT NULL DEFAULT 'global',
  rollout integer NOT NULL DEFAULT 0 CHECK (rollout BETWEEN 0 AND 100),
  updated_by text REFERENCES admin_users(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE export_jobs (
  id text PRIMARY KEY,
  provider text NOT NULL,
  repository_name text NOT NULL,
  repository_owner text NOT NULL,
  format text NOT NULL CHECK (format IN ('pdf', 'png', 'ppt', 'saddle', 'capcut', 'mp4')),
  status text NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'canceled')),
  attempts integer NOT NULL DEFAULT 0,
  manifest jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE schools (
  id text PRIMARY KEY,
  organization_id text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  name text NOT NULL,
  code text NOT NULL UNIQUE,
  region text NOT NULL DEFAULT '',
  level text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE courses (
  id text PRIMARY KEY,
  school_id text REFERENCES schools(id) ON DELETE SET NULL,
  organization_id text REFERENCES organizations(id) ON DELETE SET NULL,
  title text NOT NULL,
  summary text NOT NULL DEFAULT '',
  cover_url text NOT NULL DEFAULT '',
  grade text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT '',
  level text NOT NULL DEFAULT '',
  teacher_name text NOT NULL DEFAULT '',
  teacher_title text NOT NULL DEFAULT '',
  status text NOT NULL CHECK (status IN ('draft', 'published', 'archived')),
  featured boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX courses_public_idx ON courses (status, featured, created_at DESC);

CREATE TABLE lessons (
  id text PRIMARY KEY,
  course_id text NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  title text NOT NULL,
  summary text NOT NULL DEFAULT '',
  duration_minutes integer NOT NULL DEFAULT 0,
  video_url text NOT NULL DEFAULT '',
  content text NOT NULL DEFAULT '',
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (course_id, sort_order)
);

CREATE TABLE classes (
  id text PRIMARY KEY,
  organization_id text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  name text NOT NULL,
  grade text NOT NULL DEFAULT '',
  teacher_id text REFERENCES users(id) ON DELETE SET NULL,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX classes_org_idx ON classes (organization_id, created_at DESC);
ALTER TABLE org_member_classes
  ADD CONSTRAINT org_member_classes_class_fk FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE CASCADE;

CREATE TABLE class_members (
  class_id text NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role text NOT NULL CHECK (role IN ('teacher', 'student')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (class_id, user_id)
);

CREATE TABLE class_courses (
  class_id text NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
  course_id text NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (class_id, course_id)
);

CREATE TABLE assignments (
  id text PRIMARY KEY,
  organization_id text NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  class_id text NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
  course_id text REFERENCES courses(id) ON DELETE SET NULL,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  due_at timestamptz NOT NULL,
  status text NOT NULL CHECK (status IN ('draft', 'active', 'closed', 'archived')),
  created_by text REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX assignments_class_idx ON assignments (class_id, due_at DESC);

CREATE TABLE submissions (
  id text PRIMARY KEY,
  assignment_id text NOT NULL REFERENCES assignments(id) ON DELETE CASCADE,
  student_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  work_id text REFERENCES works(id) ON DELETE SET NULL,
  status text NOT NULL CHECK (status IN ('draft', 'submitted', 'graded', 'returned')),
  comment text NOT NULL DEFAULT '',
  score numeric,
  submitted_at timestamptz,
  graded_at timestamptz,
  graded_by text REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (assignment_id, student_id)
);

CREATE TABLE consultations (
  id text PRIMARY KEY,
  school text NOT NULL,
  contact text NOT NULL,
  phone text NOT NULL,
  needs text NOT NULL DEFAULT '',
  status text NOT NULL CHECK (status IN ('new', 'contacted', 'qualified', 'closed')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE org_quotas (
  organization_id text PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
  year integer NOT NULL,
  total_points bigint NOT NULL DEFAULT 0 CHECK (total_points >= 0),
  used_points bigint NOT NULL DEFAULT 0 CHECK (used_points >= 0),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE webhook_events (
  id text PRIMARY KEY,
  provider text NOT NULL,
  event_id text NOT NULL,
  event_type text NOT NULL,
  payload jsonb NOT NULL,
  signature_valid boolean NOT NULL DEFAULT false,
  processed_at timestamptz,
  error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, event_id)
);

CREATE TABLE idempotency_keys (
  key text PRIMARY KEY,
  actor_id text NOT NULL,
  endpoint text NOT NULL,
  request_hash text NOT NULL,
  response_status integer,
  response_body jsonb,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idempotency_expiry_idx ON idempotency_keys (expires_at);

CREATE TABLE outbox_events (
  id text PRIMARY KEY,
  topic text NOT NULL,
  aggregate_type text NOT NULL,
  aggregate_id text NOT NULL,
  payload jsonb NOT NULL,
  status text NOT NULL CHECK (status IN ('pending', 'processing', 'published', 'failed')),
  attempts integer NOT NULL DEFAULT 0,
  available_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz
);
CREATE INDEX outbox_pending_idx ON outbox_events (status, available_at);

CREATE TRIGGER publications_touch_updated_at BEFORE UPDATE ON publications
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER comments_touch_updated_at BEFORE UPDATE ON comments
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER reports_touch_updated_at BEFORE UPDATE ON reports
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER articles_touch_updated_at BEFORE UPDATE ON articles
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER banners_touch_updated_at BEFORE UPDATE ON banners
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER activities_touch_updated_at BEFORE UPDATE ON activities
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER faqs_touch_updated_at BEFORE UPDATE ON faqs
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER feedback_touch_updated_at BEFORE UPDATE ON feedback
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER feature_flags_touch_updated_at BEFORE UPDATE ON feature_flags
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER courses_touch_updated_at BEFORE UPDATE ON courses
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER lessons_touch_updated_at BEFORE UPDATE ON lessons
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER classes_touch_updated_at BEFORE UPDATE ON classes
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER assignments_touch_updated_at BEFORE UPDATE ON assignments
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER submissions_touch_updated_at BEFORE UPDATE ON submissions
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER consultations_touch_updated_at BEFORE UPDATE ON consultations
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER org_quotas_touch_updated_at BEFORE UPDATE ON org_quotas
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS outbox_events;
DROP TABLE IF EXISTS idempotency_keys;
DROP TABLE IF EXISTS webhook_events;
DROP TABLE IF EXISTS org_quotas;
DROP TABLE IF EXISTS consultations;
DROP TABLE IF EXISTS submissions;
DROP TABLE IF EXISTS assignments;
DROP TABLE IF EXISTS class_courses;
DROP TABLE IF EXISTS class_members;
ALTER TABLE org_member_classes DROP CONSTRAINT IF EXISTS org_member_classes_class_fk;
DROP TABLE IF EXISTS classes;
DROP TABLE IF EXISTS lessons;
DROP TABLE IF EXISTS courses;
DROP TABLE IF EXISTS schools;
DROP TABLE IF EXISTS export_jobs;
DROP TABLE IF EXISTS feature_flags;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS feedback;
DROP TABLE IF EXISTS faqs;
DROP TABLE IF EXISTS notices;
DROP TABLE IF EXISTS activity_signups;
DROP TABLE IF EXISTS activities;
DROP TABLE IF EXISTS banners;
DROP TABLE IF EXISTS articles;
DROP TABLE IF EXISTS view_events;
DROP TABLE IF EXISTS reports;
DROP TABLE IF EXISTS comments;
DROP TABLE IF EXISTS favorites;
DROP TABLE IF EXISTS likes;
DROP TABLE IF EXISTS publication_pages;
DROP TABLE IF EXISTS publications;
