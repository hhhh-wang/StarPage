-- +goose Up
SELECT set_config('app.repository_projection','1',true);

ALTER TABLE articles
  DROP CONSTRAINT articles_status_check,
  ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  ADD COLUMN scheduled_revision bigint,
  ADD CONSTRAINT articles_status_check CHECK (status IN ('draft','pending','review','scheduled','published','rejected','archived')),
  ADD CONSTRAINT articles_scheduled_revision_check CHECK (
    (status='scheduled' AND scheduled_at IS NOT NULL AND scheduled_revision IS NOT NULL AND scheduled_revision=revision)
    OR (status<>'scheduled' AND scheduled_revision IS NULL)
  );

-- 公开查询只读在线投影。编辑稿、审核意见及操作员标识仍受后台读取范围限制。
CREATE TABLE article_publications (
  id text PRIMARY KEY REFERENCES articles(id) ON DELETE CASCADE,
  revision bigint NOT NULL CHECK (revision > 0),
  type text NOT NULL CHECK (type IN ('blog','changelog','tutorial')),
  title text NOT NULL,
  slug citext NOT NULL UNIQUE,
  summary text NOT NULL,
  content text NOT NULL,
  cover_url text NOT NULL,
  tags jsonb NOT NULL,
  seo_keywords text NOT NULL,
  author_name text NOT NULL,
  published_at timestamptz,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX article_publications_date_idx ON article_publications(published_at DESC NULLS LAST,id);
CREATE INDEX article_publications_type_idx ON article_publications(type,published_at DESC NULLS LAST,id);

INSERT INTO article_publications(id,revision,type,title,slug,summary,content,cover_url,tags,seo_keywords,
                                 author_name,published_at,created_at,updated_at,source_timestamps)
SELECT id,revision,type,title,slug,summary,content,cover_url,tags,seo_keywords,
       CASE WHEN author_name=created_by THEN '' ELSE author_name END,published_at,created_at,updated_at,
       jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)
                           - ARRAY['scheduled_at','submitted_at','reviewed_at'])
FROM articles WHERE status='published';

ALTER POLICY articles_public_scope ON articles
  USING (current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1');
ALTER TABLE article_publications ENABLE ROW LEVEL SECURITY;
ALTER TABLE article_publications FORCE ROW LEVEL SECURITY;
CREATE POLICY article_publications_read ON article_publications FOR SELECT USING (true);
CREATE POLICY article_publications_projection ON article_publications
  USING (current_setting('app.repository_projection',true)='1')
  WITH CHECK (current_setting('app.repository_projection',true)='1');

-- 非文章媒体沿用既有权限判断。重绑策略以便 RLS 也调用新的函数。
ALTER FUNCTION starpage_media_reference_visible(media_access_references) RENAME TO starpage_media_reference_visible_before_articles;
-- +goose StatementBegin
CREATE FUNCTION starpage_media_reference_visible(ref media_access_references) RETURNS boolean LANGUAGE sql STABLE AS $$
SELECT CASE WHEN ref.scope='public' AND ref.source_type='articles'
  THEN EXISTS (SELECT 1 FROM article_publications p WHERE p.id=ref.source_id)
  ELSE starpage_media_reference_visible_before_articles(ref) END;
$$;
-- +goose StatementEnd
ALTER POLICY media_references_visible ON media_access_references
  USING (starpage_media_reference_visible(media_access_references));

-- +goose Down
SELECT set_config('app.repository_projection','1',true);
-- 从校验到删表阻止并发改稿或发布，避免丢失刚写入的在线版。
LOCK TABLE articles, article_publications IN SHARE ROW EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$ BEGIN
  -- 仅允许 Up 能原样重建的在线版。按回填规则脱敏，保留 slug 大小写与原始时间精度。
  IF EXISTS (
    SELECT 1 FROM articles a LEFT JOIN article_publications p ON p.id=a.id
    WHERE a.status IN ('review','scheduled') OR a.revision<>1
       OR (p.id IS NOT NULL)<>(a.status='published')
       OR (p.id IS NOT NULL AND
           ROW(p.revision,p.type,p.title,p.slug::text,p.summary,p.content,p.cover_url,p.tags,p.seo_keywords,
               p.author_name,p.published_at,p.created_at,p.updated_at,p.source_timestamps)
           IS DISTINCT FROM
           ROW(a.revision,a.type,a.title,a.slug::text,a.summary,a.content,a.cover_url,a.tags,a.seo_keywords,
               CASE WHEN a.author_name=a.created_by THEN '' ELSE a.author_name END,
               a.published_at,a.created_at,a.updated_at,
               jsonb_build_object('schemaVersion',1,'values',COALESCE(a.source_timestamps->'values','{}'::jsonb)
                                   - ARRAY['scheduled_at','submitted_at','reviewed_at'])))
  ) THEN
    RAISE EXCEPTION 'article downgrade would discard independent publications, revisions or schedules';
  END IF;
END $$;
-- +goose StatementEnd
ALTER POLICY media_references_visible ON media_access_references
  USING (starpage_media_reference_visible_before_articles(media_access_references));
DROP FUNCTION starpage_media_reference_visible(media_access_references);
ALTER FUNCTION starpage_media_reference_visible_before_articles(media_access_references) RENAME TO starpage_media_reference_visible;
ALTER POLICY articles_public_scope ON articles
  USING (status='published' OR current_setting('app.platform_read_scope',true)='cms' OR current_setting('app.repository_projection',true)='1');
DROP TABLE article_publications;
ALTER TABLE articles
  DROP CONSTRAINT articles_scheduled_revision_check,
  DROP CONSTRAINT articles_status_check,
  DROP COLUMN scheduled_revision,
  DROP COLUMN revision,
  ADD CONSTRAINT articles_status_check CHECK (status IN ('draft','pending','published','rejected','archived'));
