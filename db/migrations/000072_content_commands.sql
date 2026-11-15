-- +goose Up
ALTER TABLE application_state ADD COLUMN content_command_projection_version integer NOT NULL DEFAULT 0 CHECK (content_command_projection_version IN (0,1));
ALTER TABLE video_projects DROP CONSTRAINT video_projects_ratio_check;
ALTER TABLE video_projects ADD CONSTRAINT video_projects_ratio_check CHECK (ratio IN ('16:9','9:16','1:1','4:3','3:4'));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION starpage_generated_file_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND OLD.kind='artwork' AND OLD.status='committed' AND OLD.owner_id='' AND NEW.owner_id<>''
    AND current_setting('app.file_worker',true)='1' AND current_setting('app.generated_file_owner_backfill',true)='1'
    AND (to_jsonb(NEW)-'owner_id')=(to_jsonb(OLD)-'owner_id')
    AND EXISTS(SELECT 1 FROM media_access_resources r WHERE r.kind='artwork' AND r.id=OLD.resource_id
      AND r.owner_id=NEW.owner_id AND r.storage_key=OLD.storage_key AND r.status='ready'
      AND r.metadata->>'id'=OLD.resource_id AND r.metadata->>'ownerId'=NEW.owner_id
      AND r.metadata->>'url'=OLD.resource_url AND r.metadata->>'hash'=OLD.sha256
      AND (r.metadata->>'size')::bigint=OLD.size_bytes) THEN
    RETURN NEW;
  END IF;
  IF TG_OP='DELETE' OR ROW(NEW.storage_key,NEW.kind,NEW.resource_id,NEW.owner_id,NEW.resource_url,NEW.sha256,NEW.size_bytes,NEW.created_at)
    IS DISTINCT FROM ROW(OLD.storage_key,OLD.kind,OLD.resource_id,OLD.owner_id,OLD.resource_url,OLD.sha256,OLD.size_bytes,OLD.created_at) THEN
    RAISE EXCEPTION 'generated file identity is immutable';
  END IF;
  IF OLD.status='deleted' AND NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'deleted generated file cannot be reused'; END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TABLE content_command_receipts (
  actor_kind text NOT NULL CHECK (actor_kind IN ('user','admin')),
  actor_id text NOT NULL,
  request_key varchar(100) NOT NULL,
  owner_id text NOT NULL REFERENCES users(id),
  operation text NOT NULL,
  input_hash text NOT NULL CHECK (length(input_hash)=64),
  work_ids text[] NOT NULL DEFAULT '{}',
  result jsonb NOT NULL CHECK (jsonb_typeof(result)='object'),
  created_at timestamptz NOT NULL,
  PRIMARY KEY(actor_kind,actor_id,request_key)
);
CREATE INDEX content_command_work_ids_idx ON content_command_receipts USING gin(work_ids);
ALTER TABLE content_command_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE content_command_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY content_command_actor_scope ON content_command_receipts USING (
  actor_kind=current_setting('app.content_command_kind',true) AND actor_id=current_setting('app.content_command_actor',true)
) WITH CHECK (actor_kind=current_setting('app.content_command_kind',true) AND actor_id=current_setting('app.content_command_actor',true));
CREATE POLICY content_command_projection ON content_command_receipts FOR SELECT USING (current_setting('app.repository_projection',true)='1');
CREATE POLICY content_command_removal ON content_command_receipts FOR DELETE USING (
  current_setting('app.repository_projection',true)='1' AND (
    current_setting('app.editor_purge_work',true)=ANY(work_ids) OR current_setting('app.content_purge_subject',true)=owner_id
  )
);
-- +goose StatementBegin
CREATE FUNCTION starpage_content_command_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='DELETE' AND current_setting('app.repository_projection',true)='1' AND (
    current_setting('app.editor_purge_work',true)=ANY(OLD.work_ids) OR current_setting('app.content_purge_subject',true)=OLD.owner_id
  ) THEN RETURN OLD; END IF;
  RAISE EXCEPTION 'original content command receipts are immutable';
END $$;
-- +goose StatementEnd
CREATE TRIGGER content_command_immutable BEFORE UPDATE OR DELETE ON content_command_receipts FOR EACH ROW EXECUTE FUNCTION starpage_content_command_immutable();
CREATE POLICY generation_jobs_content_purge_guard ON generation_jobs FOR SELECT USING (work_id=current_setting('app.content_purge_work',true));
CREATE POLICY print_orders_content_purge_guard ON print_orders FOR SELECT USING (work_id=current_setting('app.content_purge_work',true));
CREATE POLICY notary_records_content_purge_guard ON notary_records FOR SELECT USING (work_id=current_setting('app.content_purge_work',true));
CREATE POLICY submissions_content_purge_guard ON submissions FOR SELECT USING (work_id=current_setting('app.content_purge_work',true));
CREATE POLICY activity_submissions_content_purge_guard ON activity_submissions FOR SELECT USING (work_id=current_setting('app.content_purge_work',true));
CREATE POLICY org_exhibitions_content_purge_guard ON org_exhibitions FOR SELECT USING (current_setting('app.content_purge_work',true)=ANY(work_ids));
CREATE POLICY org_featured_content_purge_guard ON org_featured_works FOR SELECT USING (work_id=current_setting('app.content_purge_work',true));
CREATE POLICY org_featured_content_purge_removal ON org_featured_works FOR DELETE USING (work_id=current_setting('app.editor_purge_work',true) AND current_setting('app.repository_projection',true)='1');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM content_command_receipts) OR EXISTS(SELECT 1 FROM video_projects WHERE ratio IN ('4:3','3:4')) THEN
    RAISE EXCEPTION 'content command downgrade would discard original request evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP POLICY org_featured_content_purge_removal ON org_featured_works;
DROP POLICY org_featured_content_purge_guard ON org_featured_works;
DROP POLICY org_exhibitions_content_purge_guard ON org_exhibitions;
DROP POLICY activity_submissions_content_purge_guard ON activity_submissions;
DROP POLICY submissions_content_purge_guard ON submissions;
DROP POLICY notary_records_content_purge_guard ON notary_records;
DROP POLICY print_orders_content_purge_guard ON print_orders;
DROP POLICY generation_jobs_content_purge_guard ON generation_jobs;
DROP TABLE content_command_receipts;
DROP FUNCTION starpage_content_command_immutable();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION starpage_generated_file_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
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
ALTER TABLE video_projects DROP CONSTRAINT video_projects_ratio_check;
ALTER TABLE video_projects ADD CONSTRAINT video_projects_ratio_check CHECK (ratio IN ('16:9','9:16','1:1'));
ALTER TABLE application_state DROP COLUMN content_command_projection_version;
