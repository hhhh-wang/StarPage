-- +goose Up
ALTER TABLE application_state ADD COLUMN library_command_projection_version integer NOT NULL DEFAULT 0 CHECK (library_command_projection_version IN (0,1));
ALTER TABLE library_characters ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(source_timestamps)='object');
ALTER TABLE library_character_versions ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(source_timestamps)='object');
CREATE INDEX content_command_library_result_idx ON content_command_receipts ((result->'libraryCharacter'->>'id'))
  WHERE operation IN ('create_library_character','patch_library_character','restore_library_character','duplicate_library_character');
CREATE POLICY library_command_backfill_scope ON library_characters FOR SELECT USING (
  current_setting('app.repository_projection',true)='1' AND current_setting('app.library_command_backfill',true)='1'
);
CREATE POLICY library_history_backfill_scope ON library_character_versions FOR SELECT USING (
  current_setting('app.repository_projection',true)='1' AND current_setting('app.library_command_backfill',true)='1'
);

-- 删除检查可见精确目标的真实引用，不授予其他作品或任务的读写范围。
CREATE POLICY book_characters_library_delete_guard ON book_characters FOR SELECT USING (
  (source_library_id=current_setting('app.library_delete_guard',true) OR id=current_setting('app.library_delete_guard',true))
  AND EXISTS(SELECT 1 FROM library_characters c WHERE c.id=current_setting('app.library_delete_guard',true) AND c.owner_id=current_setting('app.user_id',true))
);
CREATE POLICY generation_jobs_library_delete_guard ON generation_jobs FOR SELECT USING (
  capability='character' AND input#>>'{parameters,characterId}'=current_setting('app.library_delete_guard',true)
  AND EXISTS(SELECT 1 FROM library_characters c WHERE c.id=current_setting('app.library_delete_guard',true) AND c.owner_id=current_setting('app.user_id',true))
);
CREATE POLICY library_versions_verified_removal ON library_character_versions FOR DELETE USING (
  character_id=current_setting('app.library_deleted_character',true)
  AND snapshot->>'ownerId'=current_setting('app.user_id',true)
  AND NOT EXISTS(SELECT 1 FROM library_characters c WHERE c.id=character_id)
);

-- +goose StatementBegin
CREATE FUNCTION starpage_library_character_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' THEN
    IF ROW(NEW.id,NEW.owner_id,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.owner_id,OLD.created_at) THEN
      RAISE EXCEPTION 'library character identity is immutable';
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.owner_id IS DISTINCT FROM current_setting('app.user_id',true) THEN
    RAISE EXCEPTION 'library removal requires its current owner';
  END IF;
  PERFORM set_config('app.library_delete_guard',OLD.id,true);
  IF current_setting('app.repository_projection',true)='1'
    AND EXISTS(SELECT 1 FROM users u WHERE u.id=OLD.owner_id AND u.deleted_at IS NOT NULL) THEN
    PERFORM set_config('app.library_deleted_character',OLD.id,true);
    RETURN OLD;
  END IF;
  IF EXISTS(SELECT 1 FROM book_characters b WHERE b.source_library_id=OLD.id OR b.id=OLD.id) THEN
    RAISE EXCEPTION 'library character is referenced by a book';
  END IF;
  IF EXISTS(SELECT 1 FROM generation_jobs j WHERE j.capability='character' AND j.status IN ('queued','running') AND j.input#>>'{parameters,characterId}'=OLD.id) THEN
    RAISE EXCEPTION 'library character has active generation';
  END IF;
  PERFORM set_config('app.library_deleted_character',OLD.id,true);
  RETURN OLD;
END $$;
-- +goose StatementEnd
CREATE TRIGGER library_character_guard BEFORE UPDATE OR DELETE ON library_characters FOR EACH ROW EXECUTE FUNCTION starpage_library_character_guard();

-- +goose StatementBegin
CREATE FUNCTION starpage_library_history_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='INSERT' THEN
    IF NEW.character_id IS DISTINCT FROM NEW.snapshot->>'id' OR NEW.version IS DISTINCT FROM (NEW.snapshot->>'version')::integer
      OR NOT EXISTS(SELECT 1 FROM library_characters c WHERE c.id=NEW.character_id AND c.owner_id=NEW.snapshot->>'ownerId') THEN
      RAISE EXCEPTION 'library history ownership or version is invalid';
    END IF;
    RETURN NEW;
  END IF;
  IF TG_OP='DELETE' AND OLD.character_id=current_setting('app.library_deleted_character',true)
    AND OLD.snapshot->>'ownerId'=current_setting('app.user_id',true)
    AND NOT EXISTS(SELECT 1 FROM library_characters c WHERE c.id=OLD.character_id) THEN
    RETURN OLD;
  END IF;
  IF TG_OP='UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN RETURN NEW; END IF;
  IF TG_OP='UPDATE' AND current_setting('app.repository_projection',true)='1'
    AND current_setting('app.library_command_backfill',true)='1' AND OLD.source_timestamps='{}'::jsonb
    AND (to_jsonb(NEW)-'source_timestamps')=(to_jsonb(OLD)-'source_timestamps')
    AND NEW.source_timestamps->>'schemaVersion'='1' AND jsonb_typeof(NEW.source_timestamps->'values')='object'
    AND ((NEW.source_timestamps->'values')-'created_at')='{}'::jsonb
    AND regexp_replace(NEW.source_timestamps#>>'{values,created_at}', '(\.[0-9]{6})[0-9]+', '\1')::timestamptz=OLD.created_at
    AND EXISTS(SELECT 1 FROM library_characters c WHERE c.id=OLD.character_id AND c.owner_id=current_setting('app.user_id',true)) THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'library character history is immutable';
END $$;
-- +goose StatementEnd
CREATE TRIGGER library_history_immutable BEFORE INSERT OR UPDATE OR DELETE ON library_character_versions FOR EACH ROW EXECUTE FUNCTION starpage_library_history_immutable();

DROP POLICY content_command_removal ON content_command_receipts;
CREATE POLICY content_command_removal ON content_command_receipts FOR DELETE USING (
  current_setting('app.repository_projection',true)='1' AND (
    current_setting('app.editor_purge_work',true)=ANY(work_ids) OR current_setting('app.content_purge_subject',true)=owner_id OR (
      actor_kind='user' AND actor_id=owner_id AND owner_id=current_setting('app.user_id',true)
      AND operation IN ('create_library_character','patch_library_character','restore_library_character','duplicate_library_character')
      AND result->'libraryCharacter'->>'id'=current_setting('app.content_purge_library',true)
      AND NOT EXISTS(SELECT 1 FROM library_characters c WHERE c.id=current_setting('app.content_purge_library',true))
    )
  )
);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION starpage_content_command_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='DELETE' AND current_setting('app.repository_projection',true)='1' AND (
    current_setting('app.editor_purge_work',true)=ANY(OLD.work_ids) OR current_setting('app.content_purge_subject',true)=OLD.owner_id OR (
      OLD.actor_kind='user' AND OLD.actor_id=OLD.owner_id AND OLD.owner_id=current_setting('app.user_id',true)
      AND OLD.operation IN ('create_library_character','patch_library_character','restore_library_character','duplicate_library_character')
      AND OLD.result->'libraryCharacter'->>'id'=current_setting('app.content_purge_library',true)
      AND NOT EXISTS(SELECT 1 FROM library_characters c WHERE c.id=current_setting('app.content_purge_library',true))
    )
  ) THEN RETURN OLD; END IF;
  RAISE EXCEPTION 'original content command receipts are immutable';
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM library_characters WHERE source_timestamps<>'{}'::jsonb)
    OR EXISTS(SELECT 1 FROM library_character_versions WHERE source_timestamps<>'{}'::jsonb)
    OR EXISTS(SELECT 1 FROM content_command_receipts WHERE operation IN ('create_library_character','patch_library_character','delete_library_character','restore_library_character','duplicate_library_character')) THEN
    RAISE EXCEPTION 'library command downgrade would discard original time or request evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP POLICY content_command_removal ON content_command_receipts;
CREATE POLICY content_command_removal ON content_command_receipts FOR DELETE USING (
  current_setting('app.repository_projection',true)='1' AND (
    current_setting('app.editor_purge_work',true)=ANY(work_ids) OR current_setting('app.content_purge_subject',true)=owner_id
  )
);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION starpage_content_command_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='DELETE' AND current_setting('app.repository_projection',true)='1' AND (
    current_setting('app.editor_purge_work',true)=ANY(OLD.work_ids) OR current_setting('app.content_purge_subject',true)=OLD.owner_id
  ) THEN RETURN OLD; END IF;
  RAISE EXCEPTION 'original content command receipts are immutable';
END $$;
-- +goose StatementEnd
DROP TRIGGER library_history_immutable ON library_character_versions;
DROP FUNCTION starpage_library_history_immutable();
DROP TRIGGER library_character_guard ON library_characters;
DROP FUNCTION starpage_library_character_guard();
DROP POLICY library_versions_verified_removal ON library_character_versions;
DROP POLICY generation_jobs_library_delete_guard ON generation_jobs;
DROP POLICY book_characters_library_delete_guard ON book_characters;
DROP POLICY library_history_backfill_scope ON library_character_versions;
DROP POLICY library_command_backfill_scope ON library_characters;
DROP INDEX content_command_library_result_idx;
ALTER TABLE library_character_versions DROP COLUMN source_timestamps;
ALTER TABLE library_characters DROP COLUMN source_timestamps;
ALTER TABLE application_state DROP COLUMN library_command_projection_version;
