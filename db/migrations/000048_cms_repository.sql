-- +goose Up
ALTER TABLE application_state ADD COLUMN cms_projection_version integer NOT NULL DEFAULT 0 CHECK (cms_projection_version IN (0,1));
ALTER TABLE articles
  ADD COLUMN author_name text NOT NULL DEFAULT '',ADD COLUMN scheduled_at timestamptz,ADD COLUMN submitted_at timestamptz,
  ADD COLUMN reviewed_at timestamptz,ADD COLUMN reviewed_by text NOT NULL DEFAULT '',ADD COLUMN review_note text NOT NULL DEFAULT '';
ALTER TABLE articles DROP CONSTRAINT articles_status_check;
ALTER TABLE articles ADD CONSTRAINT articles_status_check CHECK (status IN ('draft','pending','published','rejected','archived'));
ALTER TABLE feedback ADD COLUMN user_name text NOT NULL DEFAULT '';
CREATE TABLE feedback_replies (
  feedback_id text NOT NULL REFERENCES feedback(id) ON DELETE RESTRICT,reply_index integer NOT NULL CHECK (reply_index>=0),body text NOT NULL,actor_name text NOT NULL DEFAULT '',created_at timestamptz NOT NULL,
  PRIMARY KEY(feedback_id,reply_index)
);
CREATE TABLE topics (
  id text PRIMARY KEY,title text NOT NULL,description text NOT NULL DEFAULT '',cover_url text NOT NULL DEFAULT '',work_ids jsonb NOT NULL,schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version=1),
  sort integer NOT NULL,enabled boolean NOT NULL,created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL
);
CREATE TABLE topic_work_links (
  topic_id text NOT NULL REFERENCES topics(id) ON DELETE CASCADE,work_id text NOT NULL REFERENCES works(id) ON DELETE RESTRICT,sort_order integer NOT NULL CHECK (sort_order>=0),
  PRIMARY KEY(topic_id,work_id),UNIQUE(topic_id,sort_order) DEFERRABLE INITIALLY DEFERRED
);
CREATE UNIQUE INDEX activity_signups_user_idx ON activity_signups(activity_id,user_id) WHERE user_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION starpage_cms_history_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'CMS reply history is append-only'; END;
$$;
-- +goose StatementEnd
CREATE TRIGGER feedback_replies_immutable BEFORE UPDATE OR DELETE ON feedback_replies FOR EACH ROW EXECUTE FUNCTION starpage_cms_history_immutable();
DROP TRIGGER articles_touch_updated_at ON articles;
CREATE TRIGGER articles_touch_updated_at BEFORE UPDATE ON articles FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER banners_touch_updated_at ON banners;
CREATE TRIGGER banners_touch_updated_at BEFORE UPDATE ON banners FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER activities_touch_updated_at ON activities;
CREATE TRIGGER activities_touch_updated_at BEFORE UPDATE ON activities FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER faqs_touch_updated_at ON faqs;
CREATE TRIGGER faqs_touch_updated_at BEFORE UPDATE ON faqs FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER feedback_touch_updated_at ON feedback;
CREATE TRIGGER feedback_touch_updated_at BEFORE UPDATE ON feedback FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();

ALTER TABLE articles ENABLE ROW LEVEL SECURITY;
ALTER TABLE articles FORCE ROW LEVEL SECURITY;
CREATE POLICY articles_public_scope ON articles USING (status='published' OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE activities ENABLE ROW LEVEL SECURITY;
ALTER TABLE activities FORCE ROW LEVEL SECURITY;
CREATE POLICY activities_public_scope ON activities USING (status='published' OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE banners ENABLE ROW LEVEL SECURITY;
ALTER TABLE banners FORCE ROW LEVEL SECURITY;
CREATE POLICY banners_public_scope ON banners USING (enabled OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE faqs ENABLE ROW LEVEL SECURITY;
ALTER TABLE faqs FORCE ROW LEVEL SECURITY;
CREATE POLICY faqs_public_scope ON faqs USING (enabled OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE notices ENABLE ROW LEVEL SECURITY;
ALTER TABLE notices FORCE ROW LEVEL SECURITY;
CREATE POLICY notices_public_scope ON notices USING (enabled OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE topics ENABLE ROW LEVEL SECURITY;
ALTER TABLE topics FORCE ROW LEVEL SECURITY;
CREATE POLICY topics_public_scope ON topics USING (enabled OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE topic_work_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE topic_work_links FORCE ROW LEVEL SECURITY;
CREATE POLICY topic_links_scope ON topic_work_links USING (EXISTS(SELECT 1 FROM topics WHERE topics.id=topic_id)) WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE activity_signups ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity_signups FORCE ROW LEVEL SECURITY;
CREATE POLICY activity_signup_scope ON activity_signups USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE activity_submissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity_submissions FORCE ROW LEVEL SECURITY;
CREATE POLICY activity_submission_scope ON activity_submissions USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1' OR
  (status='approved' AND EXISTS(SELECT 1 FROM publications WHERE publications.id=publication_id AND publications.status='published'))) WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE activity_judge_scores ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity_judge_scores FORCE ROW LEVEL SECURITY;
CREATE POLICY activity_score_scope ON activity_judge_scores USING (EXISTS(SELECT 1 FROM activity_submissions WHERE activity_submissions.id=submission_id)) WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE feedback ENABLE ROW LEVEL SECURITY;
ALTER TABLE feedback FORCE ROW LEVEL SECURITY;
CREATE POLICY feedback_owner_scope ON feedback USING (user_id=current_setting('app.user_id',true) OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE feedback_replies ENABLE ROW LEVEL SECURITY;
ALTER TABLE feedback_replies FORCE ROW LEVEL SECURITY;
CREATE POLICY feedback_reply_scope ON feedback_replies USING (EXISTS(SELECT 1 FROM feedback WHERE feedback.id=feedback_id)) WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE cms_projection_version<>0) OR EXISTS(SELECT 1 FROM topics) OR EXISTS(SELECT 1 FROM feedback_replies) OR
     EXISTS(SELECT 1 FROM feedback WHERE user_name<>'') OR EXISTS(SELECT 1 FROM articles WHERE author_name<>'' OR scheduled_at IS NOT NULL OR submitted_at IS NOT NULL OR reviewed_at IS NOT NULL OR reviewed_by<>'' OR review_note<>'' OR status='rejected') THEN
    RAISE EXCEPTION 'CMS downgrade would lose content or review history'; END IF;
END $$;
-- +goose StatementEnd
DROP POLICY feedback_owner_scope ON feedback;
ALTER TABLE feedback NO FORCE ROW LEVEL SECURITY;
ALTER TABLE feedback DISABLE ROW LEVEL SECURITY;
DROP POLICY activity_score_scope ON activity_judge_scores;
ALTER TABLE activity_judge_scores NO FORCE ROW LEVEL SECURITY;
ALTER TABLE activity_judge_scores DISABLE ROW LEVEL SECURITY;
DROP POLICY activity_submission_scope ON activity_submissions;
ALTER TABLE activity_submissions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE activity_submissions DISABLE ROW LEVEL SECURITY;
DROP POLICY activity_signup_scope ON activity_signups;
ALTER TABLE activity_signups NO FORCE ROW LEVEL SECURITY;
ALTER TABLE activity_signups DISABLE ROW LEVEL SECURITY;
DROP POLICY articles_public_scope ON articles;
ALTER TABLE articles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE articles DISABLE ROW LEVEL SECURITY;
DROP POLICY activities_public_scope ON activities;
ALTER TABLE activities NO FORCE ROW LEVEL SECURITY;
ALTER TABLE activities DISABLE ROW LEVEL SECURITY;
DROP POLICY banners_public_scope ON banners;
ALTER TABLE banners NO FORCE ROW LEVEL SECURITY;
ALTER TABLE banners DISABLE ROW LEVEL SECURITY;
DROP POLICY faqs_public_scope ON faqs;
ALTER TABLE faqs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE faqs DISABLE ROW LEVEL SECURITY;
DROP POLICY notices_public_scope ON notices;
ALTER TABLE notices NO FORCE ROW LEVEL SECURITY;
ALTER TABLE notices DISABLE ROW LEVEL SECURITY;
DROP INDEX activity_signups_user_idx;
DROP TRIGGER feedback_replies_immutable ON feedback_replies;
DROP FUNCTION starpage_cms_history_immutable();
DROP TABLE feedback_replies,topic_work_links,topics;
DROP TRIGGER articles_touch_updated_at ON articles;
CREATE TRIGGER articles_touch_updated_at BEFORE UPDATE ON articles FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER banners_touch_updated_at ON banners;
CREATE TRIGGER banners_touch_updated_at BEFORE UPDATE ON banners FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER activities_touch_updated_at ON activities;
CREATE TRIGGER activities_touch_updated_at BEFORE UPDATE ON activities FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER faqs_touch_updated_at ON faqs;
CREATE TRIGGER faqs_touch_updated_at BEFORE UPDATE ON faqs FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER feedback_touch_updated_at ON feedback;
CREATE TRIGGER feedback_touch_updated_at BEFORE UPDATE ON feedback FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
ALTER TABLE feedback DROP COLUMN user_name;
ALTER TABLE articles DROP CONSTRAINT articles_status_check;
ALTER TABLE articles ADD CONSTRAINT articles_status_check CHECK (status IN ('draft','pending','published','archived'));
ALTER TABLE articles DROP COLUMN author_name,DROP COLUMN scheduled_at,DROP COLUMN submitted_at,DROP COLUMN reviewed_at,DROP COLUMN reviewed_by,DROP COLUMN review_note;
ALTER TABLE application_state DROP COLUMN cms_projection_version;
