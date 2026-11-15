-- +goose Up
CREATE POLICY works_editor_command_lookup ON works FOR SELECT USING (
  id=current_setting('app.editor_command_work',true) AND current_setting('app.editor_command_actor',true)=current_setting('app.user_id',true)
  AND EXISTS(SELECT 1 FROM users u WHERE u.id=current_setting('app.user_id',true) AND u.status='active' AND u.deleted_at IS NULL)
);
CREATE POLICY assets_editor_command_validation ON assets FOR SELECT USING (
  current_setting('app.editor_command_work',true)<>'' AND EXISTS(SELECT 1 FROM works w WHERE w.id=current_setting('app.editor_command_work',true)
  AND w.owner_id=current_setting('app.user_id',true) AND w.deleted_at IS NULL)
);
CREATE POLICY asset_references_editor_command ON asset_references USING (
  resource_type IN ('documents','editor_documents') AND resource_id=current_setting('app.editor_command_work',true) AND
  EXISTS(SELECT 1 FROM works w WHERE w.id=current_setting('app.editor_command_work',true) AND w.owner_id=current_setting('app.user_id',true) AND w.deleted_at IS NULL)
) WITH CHECK (
  EXISTS(SELECT 1 FROM works w WHERE w.id=current_setting('app.editor_command_work',true) AND w.owner_id=current_setting('app.user_id',true) AND w.deleted_at IS NULL) AND
  (resource_type IN ('documents','editor_documents','revisions') AND resource_id=current_setting('app.editor_command_work',true) OR
   resource_type='editor_revisions' AND EXISTS(SELECT 1 FROM editor_revisions r WHERE r.id=asset_references.resource_id AND r.work_id=current_setting('app.editor_command_work',true)))
);

-- +goose StatementBegin
CREATE FUNCTION starpage_editor_history_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF TG_OP='DELETE' AND current_setting('app.repository_projection',true)='1' AND
     current_setting('app.editor_purge_work',true)=OLD.work_id THEN RETURN OLD; END IF;
  RAISE EXCEPTION 'editor history and original save receipts are immutable';
END $$;
-- +goose StatementEnd
CREATE TRIGGER editor_revisions_immutable BEFORE UPDATE OR DELETE ON editor_revisions FOR EACH ROW EXECUTE FUNCTION starpage_editor_history_immutable();
CREATE TRIGGER editor_save_receipts_immutable BEFORE UPDATE OR DELETE ON editor_save_receipts FOR EACH ROW EXECUTE FUNCTION starpage_editor_history_immutable();

-- +goose Down
DROP TRIGGER editor_revisions_immutable ON editor_revisions;
DROP TRIGGER editor_save_receipts_immutable ON editor_save_receipts;
DROP FUNCTION starpage_editor_history_immutable();
DROP POLICY asset_references_editor_command ON asset_references;
DROP POLICY assets_editor_command_validation ON assets;
DROP POLICY works_editor_command_lookup ON works;
