-- +goose Up
ALTER TABLE application_state ADD COLUMN publication_projection_version integer NOT NULL DEFAULT 0 CHECK (publication_projection_version IN (0,1));
ALTER TABLE publications ADD COLUMN kind text NOT NULL DEFAULT '',ADD COLUMN author_name text NOT NULL DEFAULT '',ADD COLUMN author_avatar text NOT NULL DEFAULT '',
  ADD COLUMN duration double precision NOT NULL DEFAULT 0,ADD COLUMN aigc_label text NOT NULL DEFAULT '',ADD COLUMN schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version=1),
  ADD COLUMN series_ref text NOT NULL DEFAULT '',ADD COLUMN work_deleted boolean NOT NULL DEFAULT false,ADD COLUMN public_organization jsonb,
  ADD COLUMN content_hash text NOT NULL DEFAULT '' CHECK (length(content_hash) IN (0,64)),ADD COLUMN search_tokens text[] NOT NULL DEFAULT '{}',ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE publications DROP CONSTRAINT publications_revision_id_fkey;
ALTER TABLE publication_pages ADD COLUMN snapshot jsonb,ADD COLUMN schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version=1);
ALTER TABLE comments ADD COLUMN user_name text NOT NULL DEFAULT '',ADD COLUMN user_avatar text NOT NULL DEFAULT '',ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE reports DROP CONSTRAINT reports_publication_id_fkey;
ALTER TABLE reports ADD COLUMN reporter_name text NOT NULL DEFAULT '',ADD COLUMN publication_title text NOT NULL DEFAULT '',ADD COLUMN work_ref text NOT NULL DEFAULT '',
  ADD COLUMN evidence jsonb NOT NULL DEFAULT '[]'::jsonb,ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE publication_reviews (
  id text PRIMARY KEY,publication_id text NOT NULL,work_id text NOT NULL,title text NOT NULL,cover_url text NOT NULL DEFAULT '',author_name text NOT NULL DEFAULT '',
  status text NOT NULL,risk text NOT NULL,reason text NOT NULL DEFAULT '',submitted_at timestamptz NOT NULL,reviewed_at timestamptz,reviewer_name text NOT NULL DEFAULT '',
  source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX publication_reviews_queue_idx ON publication_reviews(status,submitted_at DESC,id);
CREATE TABLE publication_reading_progress (
  user_id text NOT NULL REFERENCES users(id),publication_id text NOT NULL,page_id text NOT NULL,page_index integer NOT NULL CHECK (page_index>=0),
  total_pages integer NOT NULL CHECK (total_pages>0),progress_percent double precision NOT NULL CHECK (progress_percent>=0 AND progress_percent<=100),
  updated_at timestamptz NOT NULL,source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb,PRIMARY KEY(user_id,publication_id)
);
CREATE INDEX publications_latest_visible_idx ON publications(work_id,published_at DESC,id) WHERE status='published' AND NOT work_deleted;
CREATE INDEX publications_search_tokens_idx ON publications USING gin(search_tokens);

-- +goose StatementBegin
CREATE FUNCTION starpage_publication_content_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF current_setting('app.repository_projection',true)='1' AND current_setting('app.community_backfill',true)='1' THEN RETURN NEW; END IF;
  IF TG_OP='DELETE' THEN
    IF current_setting('app.repository_projection',true)='1' AND current_setting('app.resource_removal',true)='1' THEN RETURN OLD; END IF;
    RAISE EXCEPTION 'publication removal requires the resource removal use case';
  END IF;
  IF ROW(NEW.id,NEW.work_id,NEW.revision_id,NEW.revision,NEW.title,NEW.summary,NEW.author_id,NEW.author_name,NEW.author_avatar,NEW.cover_url,NEW.ratio,NEW.tags,
      NEW.series_ref,NEW.style,NEW.age_range,NEW.kind,NEW.duration,NEW.aigc_label,NEW.schema_version,NEW.snapshot,NEW.content_hash,NEW.search_tokens,NEW.created_at)
    IS DISTINCT FROM ROW(OLD.id,OLD.work_id,OLD.revision_id,OLD.revision,OLD.title,OLD.summary,OLD.author_id,OLD.author_name,OLD.author_avatar,OLD.cover_url,OLD.ratio,OLD.tags,
      OLD.series_ref,OLD.style,OLD.age_range,OLD.kind,OLD.duration,OLD.aigc_label,OLD.schema_version,OLD.snapshot,OLD.content_hash,OLD.search_tokens,OLD.created_at) THEN
    RAISE EXCEPTION 'publication content and source identity are immutable';
  END IF;
  RETURN NEW;
END;
$$;
CREATE FUNCTION starpage_publication_page_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF current_setting('app.repository_projection',true)='1' AND current_setting('app.community_backfill',true)='1' THEN RETURN NEW; END IF;
  IF TG_OP='DELETE' THEN
    IF current_setting('app.resource_removal',true)='1' THEN RETURN OLD; END IF;
    RAISE EXCEPTION 'publication page cannot be removed independently';
  END IF;
  IF NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'publication page is immutable'; END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER publications_content_immutable BEFORE UPDATE OR DELETE ON publications FOR EACH ROW EXECUTE FUNCTION starpage_publication_content_immutable();
CREATE TRIGGER publication_pages_immutable BEFORE UPDATE OR DELETE ON publication_pages FOR EACH ROW EXECUTE FUNCTION starpage_publication_page_immutable();

ALTER TABLE publications ENABLE ROW LEVEL SECURITY;
ALTER TABLE publications FORCE ROW LEVEL SECURITY;
CREATE POLICY publications_public_read ON publications FOR SELECT USING (status='published' AND NOT work_deleted);
CREATE POLICY publications_owner_read ON publications FOR SELECT USING (author_id=current_setting('app.user_id',true));
CREATE POLICY publications_platform_read ON publications FOR SELECT USING (current_setting('app.platform_read_scope',true)='community');
CREATE POLICY publications_file_worker ON publications FOR SELECT USING (current_setting('app.file_worker',true)='1');
CREATE POLICY publications_projection ON publications USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY series_public_read ON series FOR SELECT USING (status='published' AND EXISTS(SELECT 1 FROM publications p WHERE p.series_ref=series.id AND p.author_id=series.owner_id AND p.status='published' AND NOT p.work_deleted));
ALTER TABLE publication_pages ENABLE ROW LEVEL SECURITY;
ALTER TABLE publication_pages FORCE ROW LEVEL SECURITY;
CREATE POLICY publication_pages_read ON publication_pages FOR SELECT USING (EXISTS(SELECT 1 FROM publications p WHERE p.id=publication_pages.publication_id));
CREATE POLICY publication_pages_projection ON publication_pages USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE likes ENABLE ROW LEVEL SECURITY;
ALTER TABLE likes FORCE ROW LEVEL SECURITY;
CREATE POLICY likes_owner_read ON likes FOR SELECT USING (user_id=current_setting('app.user_id',true));
CREATE POLICY likes_projection ON likes USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE favorites ENABLE ROW LEVEL SECURITY;
ALTER TABLE favorites FORCE ROW LEVEL SECURITY;
CREATE POLICY favorites_owner_read ON favorites FOR SELECT USING (user_id=current_setting('app.user_id',true));
CREATE POLICY favorites_projection ON favorites USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE comments ENABLE ROW LEVEL SECURITY;
ALTER TABLE comments FORCE ROW LEVEL SECURITY;
CREATE POLICY comments_visible_read ON comments FOR SELECT USING ((status='visible' OR user_id=current_setting('app.user_id',true) AND status='pending') AND EXISTS(SELECT 1 FROM publications p WHERE p.id=comments.publication_id AND p.status='published' AND NOT p.work_deleted));
CREATE POLICY comments_platform_read ON comments FOR SELECT USING (current_setting('app.platform_read_scope',true)='community');
CREATE POLICY comments_projection ON comments USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE reports ENABLE ROW LEVEL SECURITY;
ALTER TABLE reports FORCE ROW LEVEL SECURITY;
CREATE POLICY reports_owner_read ON reports FOR SELECT USING (reporter_id=current_setting('app.user_id',true));
CREATE POLICY reports_platform_read ON reports FOR SELECT USING (current_setting('app.platform_read_scope',true)='community');
CREATE POLICY reports_projection ON reports USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE publication_reviews ENABLE ROW LEVEL SECURITY;
ALTER TABLE publication_reviews FORCE ROW LEVEL SECURITY;
CREATE POLICY publication_reviews_platform_read ON publication_reviews FOR SELECT USING (current_setting('app.platform_read_scope',true)='community');
CREATE POLICY publication_reviews_projection ON publication_reviews USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE publication_reading_progress ENABLE ROW LEVEL SECURITY;
ALTER TABLE publication_reading_progress FORCE ROW LEVEL SECURITY;
CREATE POLICY publication_progress_owner_read ON publication_reading_progress FOR SELECT USING (user_id=current_setting('app.user_id',true));
CREATE POLICY publication_progress_projection ON publication_reading_progress USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE publication_projection_version<>0) OR EXISTS(SELECT 1 FROM publication_reviews)
    OR EXISTS(SELECT 1 FROM publication_reading_progress) OR EXISTS(SELECT 1 FROM publications WHERE content_hash<>'') THEN
    RAISE EXCEPTION 'community downgrade would lose source snapshots, history or reading progress';
  END IF;
END $$;
-- +goose StatementEnd
DROP POLICY series_public_read ON series;
DROP TABLE publication_reading_progress,publication_reviews;
DROP TRIGGER publication_pages_immutable ON publication_pages;
DROP TRIGGER publications_content_immutable ON publications;
DROP FUNCTION starpage_publication_page_immutable(),starpage_publication_content_immutable();
DROP POLICY publications_public_read ON publications;
DROP POLICY publications_owner_read ON publications;
DROP POLICY publications_platform_read ON publications;
DROP POLICY publications_file_worker ON publications;
DROP POLICY publications_projection ON publications;
DROP POLICY publication_pages_read ON publication_pages;
DROP POLICY publication_pages_projection ON publication_pages;
DROP POLICY likes_owner_read ON likes;
DROP POLICY likes_projection ON likes;
DROP POLICY favorites_owner_read ON favorites;
DROP POLICY favorites_projection ON favorites;
DROP POLICY comments_visible_read ON comments;
DROP POLICY comments_platform_read ON comments;
DROP POLICY comments_projection ON comments;
DROP POLICY reports_owner_read ON reports;
DROP POLICY reports_platform_read ON reports;
DROP POLICY reports_projection ON reports;
ALTER TABLE publications DISABLE ROW LEVEL SECURITY;
ALTER TABLE publications NO FORCE ROW LEVEL SECURITY;
ALTER TABLE publication_pages DISABLE ROW LEVEL SECURITY;
ALTER TABLE publication_pages NO FORCE ROW LEVEL SECURITY;
ALTER TABLE likes DISABLE ROW LEVEL SECURITY;
ALTER TABLE likes NO FORCE ROW LEVEL SECURITY;
ALTER TABLE favorites DISABLE ROW LEVEL SECURITY;
ALTER TABLE favorites NO FORCE ROW LEVEL SECURITY;
ALTER TABLE comments DISABLE ROW LEVEL SECURITY;
ALTER TABLE comments NO FORCE ROW LEVEL SECURITY;
ALTER TABLE reports DISABLE ROW LEVEL SECURITY;
ALTER TABLE reports NO FORCE ROW LEVEL SECURITY;
ALTER TABLE publications DROP COLUMN kind,DROP COLUMN author_name,DROP COLUMN author_avatar,DROP COLUMN duration,DROP COLUMN aigc_label,DROP COLUMN schema_version,
  DROP COLUMN series_ref,DROP COLUMN work_deleted,DROP COLUMN public_organization,DROP COLUMN content_hash,DROP COLUMN search_tokens,DROP COLUMN source_timestamps;
ALTER TABLE publication_pages DROP COLUMN snapshot,DROP COLUMN schema_version;
ALTER TABLE comments DROP COLUMN user_name,DROP COLUMN user_avatar,DROP COLUMN source_timestamps;
ALTER TABLE reports DROP COLUMN reporter_name,DROP COLUMN publication_title,DROP COLUMN work_ref,DROP COLUMN evidence,DROP COLUMN source_timestamps;
ALTER TABLE publications ADD CONSTRAINT publications_revision_id_fkey FOREIGN KEY(revision_id) REFERENCES editor_revisions(id) ON DELETE RESTRICT;
ALTER TABLE reports ADD CONSTRAINT reports_publication_id_fkey FOREIGN KEY(publication_id) REFERENCES publications(id) ON DELETE CASCADE;
ALTER TABLE application_state DROP COLUMN publication_projection_version;
