-- +goose Up
ALTER TABLE application_state ADD COLUMN export_projection_version integer NOT NULL DEFAULT 0 CHECK (export_projection_version IN (0,1));
CREATE TABLE document_export_requests (
  job_id text PRIMARY KEY REFERENCES generation_jobs(id),owner_id text NOT NULL REFERENCES users(id),work_ref text NOT NULL,
  schema_version integer NOT NULL CHECK (schema_version=1),title text NOT NULL,document jsonb NOT NULL,options jsonb NOT NULL,
  source_hash text NOT NULL CHECK (length(source_hash)=64),captured_at timestamptz NOT NULL
);
CREATE TABLE export_artifacts (
  id text PRIMARY KEY,owner_id text NOT NULL,principal_kind text NOT NULL CHECK (principal_kind IN ('user','admin')),
  job_ref text NOT NULL DEFAULT '',schema_version integer NOT NULL CHECK (schema_version=1),metadata jsonb NOT NULL,
  storage_key text NOT NULL,sha256 text NOT NULL DEFAULT '',size_bytes bigint NOT NULL CHECK (size_bytes>=0),
  status text NOT NULL,created_at timestamptz NOT NULL,expires_at timestamptz NOT NULL
);
CREATE INDEX export_artifacts_expiry_idx ON export_artifacts(expires_at,id);
-- +goose StatementBegin
CREATE FUNCTION starpage_export_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_TABLE_NAME='export_artifacts' THEN
    IF TG_OP='UPDATE' AND OLD.sha256='' AND length(NEW.sha256)=64 AND current_setting('app.repository_projection',true)='1'
       AND to_jsonb(NEW)-'sha256'=to_jsonb(OLD)-'sha256' THEN RETURN NEW; END IF;
  END IF;
  RAISE EXCEPTION 'export source and artifact are immutable';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER document_export_requests_immutable BEFORE UPDATE OR DELETE ON document_export_requests FOR EACH ROW EXECUTE FUNCTION starpage_export_immutable();
CREATE TRIGGER export_artifacts_immutable BEFORE UPDATE OR DELETE ON export_artifacts FOR EACH ROW EXECUTE FUNCTION starpage_export_immutable();
ALTER TABLE document_export_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE document_export_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY export_requests_read ON document_export_requests FOR SELECT USING (owner_id=current_setting('app.user_id',true) OR current_setting('app.repository_projection',true)='1');
CREATE POLICY export_requests_insert ON document_export_requests FOR INSERT WITH CHECK (current_setting('app.repository_projection',true)='1');
ALTER TABLE export_artifacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE export_artifacts FORCE ROW LEVEL SECURITY;
CREATE POLICY export_artifacts_read ON export_artifacts FOR SELECT USING (principal_kind='user' AND owner_id=current_setting('app.user_id',true) OR
  principal_kind='admin' AND current_setting('app.platform_read_scope',true)='operations' OR current_setting('app.repository_projection',true)='1');
CREATE POLICY export_artifacts_insert ON export_artifacts FOR INSERT WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY export_artifacts_projection ON export_artifacts FOR UPDATE USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE export_projection_version<>0) OR EXISTS(SELECT 1 FROM document_export_requests) OR EXISTS(SELECT 1 FROM export_artifacts) THEN
    RAISE EXCEPTION 'export downgrade would lose source versions or artifacts';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE export_artifacts,document_export_requests;
DROP FUNCTION starpage_export_immutable();
ALTER TABLE application_state DROP COLUMN export_projection_version;
