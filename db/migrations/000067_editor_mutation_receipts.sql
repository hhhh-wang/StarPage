-- +goose Up
ALTER TABLE application_state ADD COLUMN editor_command_projection_version integer NOT NULL DEFAULT 0 CHECK (editor_command_projection_version IN (0,1));
CREATE TABLE editor_command_receipts (
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  request_key varchar(100) NOT NULL,
  work_id text NOT NULL REFERENCES works(id) ON DELETE CASCADE,
  operation text NOT NULL CHECK (operation IN ('create_version','restore_version','add_page','delete_page')),
  input_hash text NOT NULL CHECK (length(input_hash)=64),
  schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version=1),
  result jsonb NOT NULL CHECK (jsonb_typeof(result)='object'),
  created_at timestamptz NOT NULL,
  PRIMARY KEY(owner_id,request_key)
);
CREATE INDEX editor_command_receipts_work_idx ON editor_command_receipts(work_id,created_at);
ALTER TABLE editor_command_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE editor_command_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY editor_command_receipts_owner ON editor_command_receipts
  USING (owner_id=current_setting('app.user_id',true) AND EXISTS(SELECT 1 FROM works w WHERE w.id=editor_command_receipts.work_id AND w.owner_id=editor_command_receipts.owner_id))
  WITH CHECK (owner_id=current_setting('app.user_id',true) AND work_id=current_setting('app.editor_command_work',true)
    AND EXISTS(SELECT 1 FROM works w WHERE w.id=editor_command_receipts.work_id AND w.owner_id=editor_command_receipts.owner_id AND w.deleted_at IS NULL));
CREATE POLICY editor_command_receipts_projection_read ON editor_command_receipts FOR SELECT USING (current_setting('app.repository_projection',true)='1');
-- +goose StatementBegin
CREATE FUNCTION starpage_editor_command_receipt_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='DELETE' AND current_setting('app.repository_projection',true)='1' AND
    current_setting('app.editor_purge_work',true)=OLD.work_id THEN RETURN OLD; END IF;
  RAISE EXCEPTION 'editor original command receipts are immutable';
END $$;
-- +goose StatementEnd
CREATE TRIGGER editor_command_receipts_immutable BEFORE UPDATE OR DELETE ON editor_command_receipts FOR EACH ROW EXECUTE FUNCTION starpage_editor_command_receipt_immutable();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM editor_command_receipts r WHERE NOT EXISTS(
    SELECT 1 FROM application_state a,
      LATERAL jsonb_each(COALESCE(NULLIF(a.payload->'editorCommands','null'::jsonb),'{}'::jsonb)) c
    WHERE c.key=r.owner_id||':'||r.request_key AND c.value->>'workId'=r.work_id
      AND c.value->>'operation'=r.operation AND c.value->>'digest'=r.input_hash
      AND c.value-'ownerId'-'digest'=r.result)) THEN
    RAISE EXCEPTION 'editor command downgrade would lose original request evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE editor_command_receipts;
DROP FUNCTION starpage_editor_command_receipt_immutable();
ALTER TABLE application_state DROP COLUMN editor_command_projection_version;
