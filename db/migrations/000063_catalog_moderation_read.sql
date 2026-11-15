-- +goose Up
ALTER TABLE application_state ADD COLUMN catalog_projection_version integer NOT NULL DEFAULT 0 CHECK (catalog_projection_version IN (0,1));
ALTER TABLE admin_tags ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE asset_moderation_items ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE admin_tags ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_tags FORCE ROW LEVEL SECURITY;
ALTER TABLE asset_moderation_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_moderation_items FORCE ROW LEVEL SECURITY;
CREATE POLICY admin_tags_projection ON admin_tags USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY moderation_items_projection ON asset_moderation_items USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY admin_tags_catalog_read ON admin_tags FOR SELECT USING (current_setting('app.platform_read_scope',true)='catalog' AND current_setting('app.catalog_permission',true)='cms.read');
CREATE POLICY moderation_items_catalog_read ON asset_moderation_items FOR SELECT USING (current_setting('app.platform_read_scope',true)='catalog' AND current_setting('app.catalog_permission',true)='reviews.read');
CREATE POLICY assets_moderation_catalog_read ON assets FOR SELECT USING (current_setting('app.platform_read_scope',true)='catalog' AND current_setting('app.catalog_permission',true)='reviews.read');
CREATE POLICY works_tag_catalog_read ON works FOR SELECT USING (current_setting('app.platform_read_scope',true)='catalog' AND current_setting('app.catalog_permission',true)='cms.read');
CREATE POLICY publications_tag_catalog_read ON publications FOR SELECT USING (current_setting('app.platform_read_scope',true)='catalog' AND current_setting('app.catalog_permission',true)='cms.read');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM admin_tags t WHERE t.source_timestamps<>'{}'::jsonb AND NOT EXISTS(
    SELECT 1 FROM application_state s,jsonb_each(COALESCE(s.payload->'tags','{}'::jsonb)) v WHERE s.catalog_projection_version=1 AND v.value->>'id'=t.id AND
    COALESCE(t.source_timestamps->'values'->>'created_at','')=COALESCE(v.value->>'createdAt','') AND
    COALESCE(t.source_timestamps->'values'->>'updated_at','')=COALESCE(v.value->>'updatedAt',''))) OR
    EXISTS(SELECT 1 FROM asset_moderation_items m WHERE m.source_timestamps<>'{}'::jsonb AND NOT EXISTS(
    SELECT 1 FROM application_state s,jsonb_each(COALESCE(s.payload->'moderation','{}'::jsonb)) v WHERE s.catalog_projection_version=1 AND v.value->>'id'=m.id AND
    COALESCE(m.source_timestamps->'values'->>'created_at','')=COALESCE(v.value->>'createdAt','') AND
    COALESCE(m.source_timestamps->'values'->>'reviewed_at','')=COALESCE(v.value->>'reviewedAt','')))
  THEN RAISE EXCEPTION 'catalog original timestamps are not retained in the compatibility snapshot'; END IF;
END $$;
-- +goose StatementEnd
DROP POLICY admin_tags_projection ON admin_tags;
DROP POLICY moderation_items_projection ON asset_moderation_items;
DROP POLICY admin_tags_catalog_read ON admin_tags;
DROP POLICY moderation_items_catalog_read ON asset_moderation_items;
DROP POLICY assets_moderation_catalog_read ON assets;
DROP POLICY works_tag_catalog_read ON works;
DROP POLICY publications_tag_catalog_read ON publications;
ALTER TABLE admin_tags NO FORCE ROW LEVEL SECURITY;
ALTER TABLE admin_tags DISABLE ROW LEVEL SECURITY;
ALTER TABLE asset_moderation_items NO FORCE ROW LEVEL SECURITY;
ALTER TABLE asset_moderation_items DISABLE ROW LEVEL SECURITY;
ALTER TABLE asset_moderation_items DROP COLUMN source_timestamps;
ALTER TABLE admin_tags DROP COLUMN source_timestamps;
ALTER TABLE application_state DROP COLUMN catalog_projection_version;
