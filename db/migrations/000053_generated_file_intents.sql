-- +goose Up
ALTER TABLE application_state ADD COLUMN file_projection_version integer NOT NULL DEFAULT 0 CHECK (file_projection_version IN (0,1));
CREATE TABLE generated_file_intents (
  storage_key text PRIMARY KEY,kind text NOT NULL CHECK (kind IN ('artifact','artwork','asset','thumbnail')),resource_id text NOT NULL,owner_id text NOT NULL DEFAULT '',
  resource_url text NOT NULL,sha256 text NOT NULL CHECK (length(sha256)=64),size_bytes bigint NOT NULL CHECK (size_bytes>0),
  status text NOT NULL CHECK (status IN ('staging','committed','deleting','deleted')),available_at timestamptz NOT NULL,
  lease_hash text NOT NULL DEFAULT '',lease_expires_at timestamptz,attempts integer NOT NULL DEFAULT 0,last_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),completed_at timestamptz
);
CREATE INDEX generated_file_intents_due_idx ON generated_file_intents(available_at,storage_key) WHERE status IN ('staging','committed','deleting');
ALTER TABLE generated_file_intents ENABLE ROW LEVEL SECURITY;
ALTER TABLE generated_file_intents FORCE ROW LEVEL SECURITY;
CREATE POLICY generated_files_internal ON generated_file_intents USING (current_setting('app.file_worker',true)='1' OR current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.file_worker',true)='1' OR current_setting('app.repository_projection',true)='1');
CREATE POLICY editor_documents_file_worker ON editor_documents FOR SELECT USING (current_setting('app.file_worker',true)='1');
CREATE POLICY editor_revisions_file_worker ON editor_revisions FOR SELECT USING (current_setting('app.file_worker',true)='1');
CREATE POLICY character_versions_file_worker ON library_character_versions FOR SELECT USING (current_setting('app.file_worker',true)='1');
-- +goose StatementBegin
CREATE FUNCTION starpage_generated_file_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='DELETE' OR ROW(NEW.storage_key,NEW.kind,NEW.resource_id,NEW.owner_id,NEW.resource_url,NEW.sha256,NEW.size_bytes,NEW.created_at)
    IS DISTINCT FROM ROW(OLD.storage_key,OLD.kind,OLD.resource_id,OLD.owner_id,OLD.resource_url,OLD.sha256,OLD.size_bytes,OLD.created_at) THEN
    RAISE EXCEPTION 'generated file identity is immutable';
  END IF;
  IF OLD.status='deleted' AND NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'deleted generated file cannot be reused'; END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER generated_file_intents_immutable BEFORE UPDATE OR DELETE ON generated_file_intents FOR EACH ROW EXECUTE FUNCTION starpage_generated_file_immutable();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM generated_file_intents) OR EXISTS(SELECT 1 FROM application_state WHERE file_projection_version<>0) THEN
    RAISE EXCEPTION 'file intent downgrade would lose cleanup and commit evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE generated_file_intents;
DROP FUNCTION starpage_generated_file_immutable();
DROP POLICY character_versions_file_worker ON library_character_versions;
DROP POLICY editor_revisions_file_worker ON editor_revisions;
DROP POLICY editor_documents_file_worker ON editor_documents;
ALTER TABLE application_state DROP COLUMN file_projection_version;
