-- +goose Up
ALTER TABLE application_state ADD COLUMN moderation_command_projection_version integer NOT NULL DEFAULT 0 CHECK (moderation_command_projection_version IN (0,1));
CREATE TABLE content_moderation_command_receipts (
  actor_id text NOT NULL,
  request_key varchar(100) NOT NULL,
  operation text NOT NULL CHECK (operation IN ('takedown','restore','batch_takedown','batch_restore','report','batch_report')),
  input_hash text NOT NULL CHECK (length(input_hash)=64),
  work_ids text[] NOT NULL DEFAULT '{}',
  subject_ids text[] NOT NULL DEFAULT '{}',
  result jsonb NOT NULL CHECK (jsonb_typeof(result)='object'),
  created_at timestamptz NOT NULL,
  PRIMARY KEY(actor_id,request_key)
);
CREATE INDEX content_moderation_command_work_idx ON content_moderation_command_receipts USING gin(work_ids);
CREATE INDEX content_moderation_command_subject_idx ON content_moderation_command_receipts USING gin(subject_ids);
ALTER TABLE content_moderation_command_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE content_moderation_command_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY content_moderation_command_actor_read ON content_moderation_command_receipts FOR SELECT USING (
  actor_id=current_setting('app.identity_subject',true) AND current_setting('app.identity_kind',true)='admin'
);
CREATE POLICY content_moderation_command_projection_read ON content_moderation_command_receipts FOR SELECT USING (current_setting('app.repository_projection',true)='1');
CREATE POLICY content_moderation_command_insert ON content_moderation_command_receipts FOR INSERT WITH CHECK (actor_id=current_setting('app.moderation_command_actor',true));
CREATE POLICY content_moderation_command_purge ON content_moderation_command_receipts FOR DELETE USING (
  current_setting('app.repository_projection',true)='1' AND (
    current_setting('app.editor_purge_work',true)=ANY(work_ids)
    OR current_setting('app.moderation_purge_subject',true)=ANY(subject_ids)
  )
);
-- +goose StatementBegin
CREATE FUNCTION starpage_moderation_command_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='DELETE' AND current_setting('app.repository_projection',true)='1' AND (
    current_setting('app.editor_purge_work',true)=ANY(OLD.work_ids)
    OR current_setting('app.moderation_purge_subject',true)=ANY(OLD.subject_ids)
  ) THEN RETURN OLD; END IF;
  RAISE EXCEPTION 'content moderation original command receipts are immutable';
END $$;
-- +goose StatementEnd
CREATE TRIGGER content_moderation_command_immutable BEFORE UPDATE OR DELETE ON content_moderation_command_receipts FOR EACH ROW EXECUTE FUNCTION starpage_moderation_command_immutable();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM content_moderation_command_receipts r WHERE NOT EXISTS(SELECT 1 FROM application_state a,
    LATERAL jsonb_each(COALESCE(NULLIF(a.payload->'moderationCommands','null'::jsonb),'{}'::jsonb)) c
    WHERE c.key=r.actor_id||':'||r.request_key AND c.value->>'actorId'=r.actor_id
      AND c.value->>'operation'=r.operation AND c.value->>'digest'=r.input_hash
      AND c.value->'workIds'=to_jsonb(r.work_ids) AND c.value->'subjectIds'=to_jsonb(r.subject_ids)
      AND c.value-'actorId'-'digest'-'workIds'-'subjectIds'=r.result)) THEN
    RAISE EXCEPTION 'content moderation command downgrade would lose original request evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE content_moderation_command_receipts;
DROP FUNCTION starpage_moderation_command_immutable();
ALTER TABLE application_state DROP COLUMN moderation_command_projection_version;
