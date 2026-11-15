-- +goose Up
ALTER TABLE application_state ADD COLUMN content_projection_version integer NOT NULL DEFAULT 0 CHECK (content_projection_version BETWEEN 0 AND 1);
ALTER TABLE series ADD COLUMN featured boolean NOT NULL DEFAULT false;
ALTER TABLE series ADD COLUMN sort_order integer NOT NULL DEFAULT 0;
ALTER TABLE series ADD COLUMN work_order jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(work_order) IN ('array','null'));
ALTER TABLE book_characters ADD COLUMN actions jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(actions) IN ('array','null'));
ALTER TABLE book_characters ADD COLUMN expressions jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(expressions) IN ('array','null'));
ALTER TABLE book_shots DROP CONSTRAINT book_shots_work_id_shot_index_key;
ALTER TABLE book_shots ADD CONSTRAINT book_shots_work_id_shot_index_key UNIQUE(work_id,shot_index) DEFERRABLE INITIALLY IMMEDIATE;

DROP TRIGGER books_touch_updated_at ON books;
CREATE TRIGGER books_touch_updated_at BEFORE UPDATE ON books FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER book_characters_touch_updated_at ON book_characters;
CREATE TRIGGER book_characters_touch_updated_at BEFORE UPDATE ON book_characters FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();
DROP TRIGGER book_shots_touch_updated_at ON book_shots;
CREATE TRIGGER book_shots_touch_updated_at BEFORE UPDATE ON book_shots FOR EACH ROW EXECUTE FUNCTION starpage_repository_updated_at();

CREATE TABLE library_characters (
  id text PRIMARY KEY,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name text NOT NULL,
  category text NOT NULL DEFAULT '',
  role text NOT NULL DEFAULT '',
  age text NOT NULL DEFAULT '',
  gender text NOT NULL DEFAULT '',
  appearance text NOT NULL DEFAULT '',
  style text NOT NULL DEFAULT '',
  prompt text NOT NULL DEFAULT '',
  image_url text NOT NULL DEFAULT '',
  ref_image_url text NOT NULL DEFAULT '',
  actions jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(actions) IN ('array','null')),
  expressions jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(expressions) IN ('array','null')),
  use_count integer NOT NULL DEFAULT 0 CHECK (use_count >= 0),
  version integer NOT NULL DEFAULT 0 CHECK (version >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX library_characters_owner_idx ON library_characters(owner_id, updated_at DESC, id);
CREATE TABLE library_character_versions (
  id text PRIMARY KEY,
  character_id text NOT NULL REFERENCES library_characters(id) ON DELETE CASCADE,
  version integer NOT NULL CHECK (version > 0),
  schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version=1),
  label text NOT NULL DEFAULT '',
  snapshot jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX library_character_versions_character_idx ON library_character_versions(character_id, created_at DESC, id);

ALTER TABLE books ENABLE ROW LEVEL SECURITY;
ALTER TABLE books FORCE ROW LEVEL SECURITY;
CREATE POLICY books_owner_access ON books
  USING (EXISTS (SELECT 1 FROM works WHERE works.id=books.work_id AND works.owner_id=current_setting('app.user_id',true)))
  WITH CHECK (EXISTS (SELECT 1 FROM works WHERE works.id=books.work_id AND works.owner_id=current_setting('app.user_id',true)));
ALTER TABLE book_characters ENABLE ROW LEVEL SECURITY;
ALTER TABLE book_characters FORCE ROW LEVEL SECURITY;
CREATE POLICY book_characters_owner_access ON book_characters
  USING (EXISTS (SELECT 1 FROM works WHERE works.id=book_characters.work_id AND works.owner_id=current_setting('app.user_id',true)))
  WITH CHECK (EXISTS (SELECT 1 FROM works WHERE works.id=book_characters.work_id AND works.owner_id=current_setting('app.user_id',true)));
ALTER TABLE book_shots ENABLE ROW LEVEL SECURITY;
ALTER TABLE book_shots FORCE ROW LEVEL SECURITY;
CREATE POLICY book_shots_owner_access ON book_shots
  USING (EXISTS (SELECT 1 FROM works WHERE works.id=book_shots.work_id AND works.owner_id=current_setting('app.user_id',true)))
  WITH CHECK (EXISTS (SELECT 1 FROM works WHERE works.id=book_shots.work_id AND works.owner_id=current_setting('app.user_id',true)));
ALTER TABLE library_characters ENABLE ROW LEVEL SECURITY;
ALTER TABLE library_characters FORCE ROW LEVEL SECURITY;
CREATE POLICY library_characters_owner_access ON library_characters
  USING (owner_id=current_setting('app.user_id',true))
  WITH CHECK (owner_id=current_setting('app.user_id',true));
ALTER TABLE library_character_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE library_character_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY library_character_versions_owner_access ON library_character_versions
  USING (EXISTS (SELECT 1 FROM library_characters WHERE library_characters.id=library_character_versions.character_id AND library_characters.owner_id=current_setting('app.user_id',true)))
  WITH CHECK (EXISTS (SELECT 1 FROM library_characters WHERE library_characters.id=library_character_versions.character_id AND library_characters.owner_id=current_setting('app.user_id',true)));

-- +goose Down
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM library_characters) OR EXISTS(SELECT 1 FROM library_character_versions)
     OR EXISTS(SELECT 1 FROM series WHERE featured OR sort_order<>0 OR work_order NOT IN ('[]'::jsonb,'null'::jsonb))
     OR EXISTS(SELECT 1 FROM book_characters WHERE actions NOT IN ('[]'::jsonb,'null'::jsonb) OR expressions NOT IN ('[]'::jsonb,'null'::jsonb)) THEN
    RAISE EXCEPTION 'content repository contains data that cannot be represented by the previous schema';
  END IF;
END $$;
DROP TABLE library_character_versions;
DROP TABLE library_characters;
DROP POLICY book_shots_owner_access ON book_shots;
ALTER TABLE book_shots NO FORCE ROW LEVEL SECURITY;
ALTER TABLE book_shots DISABLE ROW LEVEL SECURITY;
DROP POLICY book_characters_owner_access ON book_characters;
ALTER TABLE book_characters NO FORCE ROW LEVEL SECURITY;
ALTER TABLE book_characters DISABLE ROW LEVEL SECURITY;
DROP POLICY books_owner_access ON books;
ALTER TABLE books NO FORCE ROW LEVEL SECURITY;
ALTER TABLE books DISABLE ROW LEVEL SECURITY;
DROP TRIGGER books_touch_updated_at ON books;
CREATE TRIGGER books_touch_updated_at BEFORE UPDATE ON books FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER book_characters_touch_updated_at ON book_characters;
CREATE TRIGGER book_characters_touch_updated_at BEFORE UPDATE ON book_characters FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
DROP TRIGGER book_shots_touch_updated_at ON book_shots;
CREATE TRIGGER book_shots_touch_updated_at BEFORE UPDATE ON book_shots FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
ALTER TABLE book_characters DROP COLUMN expressions;
ALTER TABLE book_characters DROP COLUMN actions;
ALTER TABLE book_shots DROP CONSTRAINT book_shots_work_id_shot_index_key;
ALTER TABLE book_shots ADD CONSTRAINT book_shots_work_id_shot_index_key UNIQUE(work_id,shot_index);
ALTER TABLE series DROP COLUMN work_order;
ALTER TABLE series DROP COLUMN sort_order;
ALTER TABLE series DROP COLUMN featured;
ALTER TABLE application_state DROP COLUMN content_projection_version;
