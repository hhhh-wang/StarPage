-- +goose Up
ALTER TABLE application_state ADD COLUMN creative_command_projection_version integer NOT NULL DEFAULT 0 CHECK (creative_command_projection_version IN (0,1));
ALTER TABLE content_command_receipts ALTER COLUMN owner_id DROP NOT NULL;
ALTER TABLE content_command_receipts ADD CONSTRAINT content_command_resource_owner CHECK (
  (actor_kind='admin' AND operation IN ('upsert_card_theme','delete_card_theme') AND owner_id IS NULL AND cardinality(work_ids)=0 AND COALESCE(result->>'themeId','')<>'')
  OR (operation NOT IN ('upsert_card_theme','delete_card_theme') AND owner_id IS NOT NULL)
);

-- +goose StatementBegin
CREATE FUNCTION starpage_creative_identity_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_TABLE_NAME='video_projects' THEN
    IF ROW(NEW.work_id,NEW.owner_id,NEW.created_at) IS DISTINCT FROM ROW(OLD.work_id,OLD.owner_id,OLD.created_at) THEN RAISE EXCEPTION 'video project identity is immutable'; END IF;
  ELSIF TG_TABLE_NAME='video_shots' THEN
    IF ROW(NEW.id,NEW.work_id) IS DISTINCT FROM ROW(OLD.id,OLD.work_id) THEN RAISE EXCEPTION 'video shot identity is immutable'; END IF;
  ELSIF TG_TABLE_NAME='card_sets' THEN
    IF ROW(NEW.id,NEW.work_id,NEW.owner_id,NEW.theme_id,NEW.mode,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.work_id,OLD.owner_id,OLD.theme_id,OLD.mode,OLD.created_at) THEN RAISE EXCEPTION 'card set identity and source are immutable'; END IF;
  ELSIF TG_TABLE_NAME='cards' THEN
    IF ROW(NEW.id,NEW.set_id,NEW.owner_id,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.set_id,OLD.owner_id,OLD.created_at) THEN RAISE EXCEPTION 'card identity is immutable'; END IF;
  ELSIF TG_TABLE_NAME='card_themes' THEN
    IF ROW(NEW.id,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.created_at) THEN RAISE EXCEPTION 'card theme identity is immutable'; END IF;
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER video_project_identity_immutable BEFORE UPDATE ON video_projects FOR EACH ROW EXECUTE FUNCTION starpage_creative_identity_immutable();
CREATE TRIGGER video_shot_identity_immutable BEFORE UPDATE ON video_shots FOR EACH ROW EXECUTE FUNCTION starpage_creative_identity_immutable();
CREATE TRIGGER card_set_identity_immutable BEFORE UPDATE ON card_sets FOR EACH ROW EXECUTE FUNCTION starpage_creative_identity_immutable();
CREATE TRIGGER card_identity_immutable BEFORE UPDATE ON cards FOR EACH ROW EXECUTE FUNCTION starpage_creative_identity_immutable();
CREATE TRIGGER card_theme_identity_immutable BEFORE UPDATE ON card_themes FOR EACH ROW EXECUTE FUNCTION starpage_creative_identity_immutable();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION starpage_card_theme_version_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='INSERT' THEN
    IF NEW.theme_id IS DISTINCT FROM NEW.snapshot->>'id' OR NEW.version IS DISTINCT FROM (NEW.snapshot->>'version')::integer THEN
      RAISE EXCEPTION 'card theme history identity or version is invalid';
    END IF;
    RETURN NEW;
  END IF;
  IF TG_OP='UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN RETURN NEW; END IF;
  IF TG_OP='UPDATE' AND current_setting('app.repository_projection',true)='1' AND current_setting('app.creative_backfill',true)='1'
    AND OLD.source_timestamps='{}'::jsonb AND (to_jsonb(NEW)-'source_timestamps')=(to_jsonb(OLD)-'source_timestamps')
    AND NEW.source_timestamps->>'schemaVersion'='1' AND jsonb_typeof(NEW.source_timestamps->'values')='object'
    AND ((NEW.source_timestamps->'values')-'created_at')='{}'::jsonb
    AND regexp_replace(NEW.source_timestamps#>>'{values,created_at}', '(\.[0-9]{6})[0-9]+', '\1')::timestamptz=OLD.created_at THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'card theme history is immutable';
END;
$$;
-- +goose StatementEnd
DROP TRIGGER card_theme_versions_immutable ON card_theme_versions;
CREATE TRIGGER card_theme_versions_immutable BEFORE INSERT OR UPDATE OR DELETE ON card_theme_versions FOR EACH ROW EXECUTE FUNCTION starpage_card_theme_version_immutable();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE creative_command_projection_version<>0)
    OR EXISTS(SELECT 1 FROM content_command_receipts WHERE owner_id IS NULL OR operation IN ('create_video','patch_video','create_card_set','patch_card_set','patch_card','add_card','delete_card','upsert_card_theme','delete_card_theme')) THEN
    RAISE EXCEPTION 'creative command downgrade would discard original request or global resource evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER card_theme_versions_immutable ON card_theme_versions;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION starpage_card_theme_version_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND current_setting('app.repository_projection',true)='1' AND current_setting('app.creative_backfill',true)='1' THEN RETURN NEW; END IF;
  IF TG_OP='DELETE' OR NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'card theme history is immutable'; END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER card_theme_versions_immutable BEFORE UPDATE OR DELETE ON card_theme_versions FOR EACH ROW EXECUTE FUNCTION starpage_card_theme_version_immutable();
DROP TRIGGER card_theme_identity_immutable ON card_themes;
DROP TRIGGER card_identity_immutable ON cards;
DROP TRIGGER card_set_identity_immutable ON card_sets;
DROP TRIGGER video_shot_identity_immutable ON video_shots;
DROP TRIGGER video_project_identity_immutable ON video_projects;
DROP FUNCTION starpage_creative_identity_immutable();
ALTER TABLE content_command_receipts DROP CONSTRAINT content_command_resource_owner;
ALTER TABLE content_command_receipts ALTER COLUMN owner_id SET NOT NULL;
ALTER TABLE application_state DROP COLUMN creative_command_projection_version;
