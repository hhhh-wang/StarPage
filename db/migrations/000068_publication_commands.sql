-- +goose Up
ALTER TABLE application_state ADD COLUMN publication_command_projection_version integer NOT NULL DEFAULT 0 CHECK (publication_command_projection_version IN (0,1));
ALTER TABLE publication_reviews ADD COLUMN machine_status text NOT NULL DEFAULT '' CHECK (machine_status IN ('','queued','running','succeeded','failed','canceled'));
ALTER TABLE publication_reviews ADD COLUMN machine_task_id text NOT NULL DEFAULT '';
CREATE TABLE publication_command_receipts (
  principal_kind text NOT NULL CHECK (principal_kind IN ('user','admin')),
  actor_id text NOT NULL,
  request_key varchar(100) NOT NULL,
  work_id text NOT NULL REFERENCES works(id) ON DELETE CASCADE,
  operation text NOT NULL CHECK (operation IN ('publish','unpublish','approve','reject')),
  input_hash text NOT NULL CHECK (length(input_hash)=64),
  result jsonb NOT NULL CHECK (jsonb_typeof(result)='object'),
  created_at timestamptz NOT NULL,
  PRIMARY KEY(principal_kind,actor_id,request_key)
);
CREATE INDEX publication_command_receipts_work_idx ON publication_command_receipts(work_id,created_at);
ALTER TABLE publication_command_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE publication_command_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY publication_command_receipts_scope ON publication_command_receipts USING (
  principal_kind='user' AND actor_id=current_setting('app.user_id',true) AND EXISTS(SELECT 1 FROM works w WHERE w.id=work_id AND w.owner_id=actor_id)
  OR principal_kind='admin' AND actor_id=current_setting('app.identity_subject',true) AND current_setting('app.identity_kind',true)='admin'
) WITH CHECK (
  actor_id=current_setting('app.publication_command_actor',true) AND principal_kind=current_setting('app.publication_command_kind',true)
  AND work_id=current_setting('app.editor_command_work',true)
);
CREATE POLICY publication_command_projection_read ON publication_command_receipts FOR SELECT USING (current_setting('app.repository_projection',true)='1');
CREATE POLICY publication_reviews_owner_read ON publication_reviews FOR SELECT USING (EXISTS(SELECT 1 FROM works w WHERE w.id=work_id AND w.owner_id=current_setting('app.user_id',true)));
CREATE POLICY works_publication_admin_lookup ON works FOR SELECT USING (
  id=current_setting('app.editor_command_work',true) AND current_setting('app.publication_command_kind',true)='admin'
  AND current_setting('app.publication_command_actor',true)=current_setting('app.identity_subject',true)
  AND current_setting('app.identity_kind',true)='admin'
);
-- +goose StatementBegin
CREATE FUNCTION starpage_publication_command_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='DELETE' AND current_setting('app.repository_projection',true)='1' AND current_setting('app.editor_purge_work',true)=OLD.work_id THEN RETURN OLD; END IF;
  RAISE EXCEPTION 'publication original command receipts are immutable';
END $$;
-- +goose StatementEnd
CREATE TRIGGER publication_command_receipts_immutable BEFORE UPDATE OR DELETE ON publication_command_receipts FOR EACH ROW EXECUTE FUNCTION starpage_publication_command_immutable();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM publication_reviews WHERE machine_status<>'' OR machine_task_id<>'') THEN
    RAISE EXCEPTION 'publication command downgrade would remove machine moderation requirements';
  END IF;
  IF EXISTS(SELECT 1 FROM publication_command_receipts r WHERE NOT EXISTS(SELECT 1 FROM application_state a,
    LATERAL jsonb_each(COALESCE(NULLIF(a.payload->'publicationCommands','null'::jsonb),'{}'::jsonb)) c
    WHERE c.key=r.principal_kind||':'||r.actor_id||':'||r.request_key AND c.value->>'workId'=r.work_id AND c.value->>'operation'=r.operation
      AND c.value->>'digest'=r.input_hash AND c.value-'principalKind'-'actorId'-'digest'=r.result)) THEN
    RAISE EXCEPTION 'publication command downgrade would lose original request evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE publication_command_receipts;
DROP FUNCTION starpage_publication_command_immutable();
DROP POLICY publication_reviews_owner_read ON publication_reviews;
DROP POLICY works_publication_admin_lookup ON works;
ALTER TABLE publication_reviews DROP COLUMN machine_status,DROP COLUMN machine_task_id;
ALTER TABLE application_state DROP COLUMN publication_command_projection_version;
