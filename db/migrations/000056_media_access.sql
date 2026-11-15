-- +goose Up
ALTER TABLE application_state ADD COLUMN media_access_projection_version integer NOT NULL DEFAULT 0 CHECK (media_access_projection_version IN (0,1));
CREATE TABLE media_access_resources (
  kind text NOT NULL CHECK (kind IN ('asset','artwork')),id text NOT NULL,
  owner_id text NOT NULL DEFAULT '',organization_id text NOT NULL DEFAULT '',status text NOT NULL,
  metadata jsonb NOT NULL,storage_key text NOT NULL,PRIMARY KEY(kind,id)
);
CREATE TABLE media_access_references (
  resource_kind text NOT NULL,resource_id text NOT NULL,scope text NOT NULL CHECK (scope IN ('public','user','admin','organization')),
  subject_id text NOT NULL DEFAULT '',organization_id text NOT NULL DEFAULT '',owner_id text NOT NULL DEFAULT '',permission text NOT NULL DEFAULT '',
  source_type text NOT NULL,source_id text NOT NULL,
  PRIMARY KEY(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id),
  FOREIGN KEY(resource_kind,resource_id) REFERENCES media_access_resources(kind,id) ON DELETE CASCADE
);
CREATE INDEX media_access_scope_idx ON media_access_references(scope,subject_id,organization_id,resource_kind,resource_id);
ALTER TABLE media_access_resources ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_access_resources FORCE ROW LEVEL SECURITY;
ALTER TABLE media_access_references ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_access_references FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
CREATE FUNCTION starpage_media_reference_visible(ref media_access_references) RETURNS boolean LANGUAGE sql STABLE AS $$
SELECT CASE ref.scope
  WHEN 'public' THEN CASE ref.source_type
    WHEN 'publications' THEN EXISTS(SELECT 1 FROM publications p WHERE p.id=ref.source_id AND p.status='published' AND NOT p.work_deleted)
    WHEN 'series' THEN EXISTS(SELECT 1 FROM series s WHERE s.id=ref.source_id AND s.status='published' AND EXISTS(SELECT 1 FROM publications p WHERE p.series_ref=s.id AND p.author_id=s.owner_id AND p.status='published' AND NOT p.work_deleted))
    WHEN 'articles' THEN EXISTS(SELECT 1 FROM articles a WHERE a.id=ref.source_id AND a.status='published')
    WHEN 'activities' THEN EXISTS(SELECT 1 FROM activities a WHERE a.id=ref.source_id AND a.status='published')
    WHEN 'topics' THEN EXISTS(SELECT 1 FROM topics t WHERE t.id=ref.source_id AND t.enabled)
    WHEN 'banners' THEN EXISTS(SELECT 1 FROM banners b WHERE b.id=ref.source_id AND b.enabled)
    WHEN 'courses' THEN EXISTS(SELECT 1 FROM courses c WHERE c.id=ref.source_id AND c.organization_id IS NULL AND c.status='published')
    WHEN 'cardThemes' THEN EXISTS(SELECT 1 FROM card_themes t WHERE t.id=ref.source_id AND t.enabled)
    ELSE ref.source_type IN ('settings','presets','music','voices','styles','printProducts') END
  WHEN 'user' THEN ref.subject_id=current_setting('app.user_id',true) AND (ref.source_type<>'courses' OR EXISTS(SELECT 1 FROM users u JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id JOIN org_member_classes mc ON mc.member_id=m.id AND mc.organization_id=m.organization_id JOIN classes cl ON cl.id=mc.class_id AND cl.organization_id=m.organization_id JOIN class_courses cc ON cc.class_id=cl.id JOIN courses c ON c.id=cc.course_id WHERE u.id=ref.subject_id AND u.status='active' AND m.status='active' AND u.role=m.role AND c.id=ref.source_id AND c.status='published' AND (c.organization_id IS NULL OR c.organization_id=m.organization_id)))
  WHEN 'admin' THEN current_setting('app.media_principal',true)='admin' AND (ref.permission=ANY(string_to_array(current_setting('app.media_permissions',true),',')) OR '*'=ANY(string_to_array(current_setting('app.media_permissions',true),',')))
  WHEN 'organization' THEN ref.organization_id=current_setting('app.organization_id',true) AND current_setting('app.media_principal',true)='organization' AND ref.permission=ANY(string_to_array(current_setting('app.media_permissions',true),',')) AND (ref.owner_id<>'' AND ref.owner_id=ANY(string_to_array(current_setting('app.media_members',true),',')) OR ref.owner_id='' AND (current_setting('app.media_teacher',true)<>'1' OR ref.source_type='orgExhibitions' OR ref.source_type='orgTemplates' AND EXISTS(SELECT 1 FROM org_templates t WHERE t.id=ref.source_id AND t.organization_id=ref.organization_id AND t.status='published')))
  ELSE false END;
$$;
-- +goose StatementEnd
CREATE POLICY media_references_visible ON media_access_references FOR SELECT USING (starpage_media_reference_visible(media_access_references));
CREATE POLICY media_references_projection ON media_access_references USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY media_resources_read ON media_access_resources FOR SELECT USING (EXISTS(SELECT 1 FROM media_access_references r WHERE r.resource_kind=kind AND r.resource_id=id));
CREATE POLICY media_resources_projection ON media_access_resources USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY assets_media_read ON assets FOR SELECT USING (EXISTS(SELECT 1 FROM media_access_references r WHERE r.resource_kind='asset' AND r.resource_id=assets.id));

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE media_access_projection_version<>0) OR EXISTS(SELECT 1 FROM media_access_resources) THEN
    RAISE EXCEPTION 'media access downgrade would remove committed permission boundaries';
  END IF;
END $$;
-- +goose StatementEnd
DROP POLICY assets_media_read ON assets;
DROP POLICY media_references_visible ON media_access_references;
DROP FUNCTION starpage_media_reference_visible(media_access_references);
DROP TABLE media_access_references,media_access_resources;
ALTER TABLE application_state DROP COLUMN media_access_projection_version;
