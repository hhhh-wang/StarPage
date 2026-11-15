-- +goose Up
ALTER TABLE application_state ADD COLUMN editor_projection_version integer NOT NULL DEFAULT 0 CHECK (editor_projection_version BETWEEN 0 AND 1);
CREATE OR REPLACE FUNCTION starpage_repository_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF current_setting('app.repository_projection', true) IS DISTINCT FROM '1' THEN NEW.updated_at = now(); END IF;
  RETURN NEW;
END;
$$;
DROP TRIGGER works_touch_updated_at ON works;
CREATE TRIGGER works_touch_updated_at BEFORE UPDATE ON works FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER series_touch_updated_at ON series;
CREATE TRIGGER series_touch_updated_at BEFORE UPDATE ON series FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
ALTER TABLE editor_revisions DROP CONSTRAINT editor_revisions_work_id_revision_key;
CREATE INDEX editor_revisions_number_idx ON editor_revisions (work_id, revision DESC, created_at DESC, id);
ALTER TABLE users ADD COLUMN password_change_required boolean NOT NULL DEFAULT false;
ALTER TABLE users DROP CONSTRAINT users_status_check;
ALTER TABLE users ADD CONSTRAINT users_status_check CHECK (status IN ('active', 'disabled', 'pending', 'deleted'));

CREATE TABLE editor_save_receipts (
  work_id text NOT NULL REFERENCES works(id) ON DELETE CASCADE,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  request_key varchar(64) NOT NULL,
  document_revision bigint NOT NULL CHECK (document_revision > 0),
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (work_id, owner_id, request_key)
);

ALTER TABLE works ENABLE ROW LEVEL SECURITY;
ALTER TABLE works FORCE ROW LEVEL SECURITY;
CREATE POLICY works_owner_access ON works
  USING (owner_id = current_setting('app.user_id', true))
  WITH CHECK (owner_id = current_setting('app.user_id', true));
ALTER TABLE series ENABLE ROW LEVEL SECURITY;
ALTER TABLE series FORCE ROW LEVEL SECURITY;
CREATE POLICY series_owner_access ON series
  USING (owner_id = current_setting('app.user_id', true))
  WITH CHECK (owner_id = current_setting('app.user_id', true));
CREATE POLICY users_self_access ON users
  USING (id = current_setting('app.user_id', true))
  WITH CHECK (id = current_setting('app.user_id', true));
ALTER TABLE editor_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE editor_documents FORCE ROW LEVEL SECURITY;
CREATE POLICY editor_documents_owner_access ON editor_documents
  USING (EXISTS (SELECT 1 FROM works WHERE works.id = editor_documents.work_id AND works.owner_id = current_setting('app.user_id', true)))
  WITH CHECK (EXISTS (SELECT 1 FROM works WHERE works.id = editor_documents.work_id AND works.owner_id = current_setting('app.user_id', true)));
ALTER TABLE editor_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE editor_revisions FORCE ROW LEVEL SECURITY;
CREATE POLICY editor_revisions_owner_access ON editor_revisions
  USING (EXISTS (SELECT 1 FROM works WHERE works.id = editor_revisions.work_id AND works.owner_id = current_setting('app.user_id', true)))
  WITH CHECK (EXISTS (SELECT 1 FROM works WHERE works.id = editor_revisions.work_id AND works.owner_id = current_setting('app.user_id', true)));
ALTER TABLE editor_save_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE editor_save_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY editor_save_receipts_owner_access ON editor_save_receipts
  USING (owner_id = current_setting('app.user_id', true) AND EXISTS (SELECT 1 FROM works WHERE works.id = editor_save_receipts.work_id AND works.owner_id = editor_save_receipts.owner_id))
  WITH CHECK (owner_id = current_setting('app.user_id', true) AND EXISTS (SELECT 1 FROM works WHERE works.id = editor_save_receipts.work_id AND works.owner_id = editor_save_receipts.owner_id));

-- +goose Down
DROP TABLE editor_save_receipts;
DROP TRIGGER works_touch_updated_at ON works;
CREATE TRIGGER works_touch_updated_at BEFORE UPDATE ON works FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER series_touch_updated_at ON series;
CREATE TRIGGER series_touch_updated_at BEFORE UPDATE ON series FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP FUNCTION starpage_repository_updated_at();
ALTER TABLE users DROP CONSTRAINT users_status_check;
ALTER TABLE users ADD CONSTRAINT users_status_check CHECK (status IN ('active', 'disabled', 'pending'));
ALTER TABLE users DROP COLUMN password_change_required;
DROP POLICY editor_revisions_owner_access ON editor_revisions;
ALTER TABLE editor_revisions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE editor_revisions DISABLE ROW LEVEL SECURITY;
DROP POLICY editor_documents_owner_access ON editor_documents;
ALTER TABLE editor_documents NO FORCE ROW LEVEL SECURITY;
ALTER TABLE editor_documents DISABLE ROW LEVEL SECURITY;
DROP POLICY users_self_access ON users;
DROP POLICY series_owner_access ON series;
ALTER TABLE series NO FORCE ROW LEVEL SECURITY;
ALTER TABLE series DISABLE ROW LEVEL SECURITY;
DROP POLICY works_owner_access ON works;
ALTER TABLE works NO FORCE ROW LEVEL SECURITY;
ALTER TABLE works DISABLE ROW LEVEL SECURITY;
DROP INDEX editor_revisions_number_idx;
ALTER TABLE editor_revisions ADD CONSTRAINT editor_revisions_work_id_revision_key UNIQUE (work_id, revision);
ALTER TABLE application_state DROP COLUMN editor_projection_version;
