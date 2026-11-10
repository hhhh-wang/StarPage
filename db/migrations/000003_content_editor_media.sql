-- +goose Up
CREATE TABLE series (
  id text PRIMARY KEY,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  cover_url text NOT NULL DEFAULT '',
  tags jsonb NOT NULL DEFAULT '[]'::jsonb,
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'pending', 'published', 'rejected', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE INDEX series_owner_idx ON series (owner_id, updated_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE works (
  id text PRIMARY KEY,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  type text NOT NULL CHECK (type IN ('book', 'video', 'image', 'card', 'audio')),
  title text NOT NULL,
  subtitle text NOT NULL DEFAULT '',
  cover_url text NOT NULL DEFAULT '',
  style text NOT NULL DEFAULT '',
  ratio text NOT NULL DEFAULT '4:3' CHECK (ratio IN ('1:1', '16:9', '9:16', '4:3', '3:4')),
  language text NOT NULL DEFAULT 'zh-CN',
  age_range text NOT NULL DEFAULT '',
  tags jsonb NOT NULL DEFAULT '[]'::jsonb,
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'pending', 'published', 'rejected', 'archived')),
  series_id text REFERENCES series(id) ON DELETE SET NULL,
  page_count integer NOT NULL DEFAULT 0 CHECK (page_count >= 0),
  like_count bigint NOT NULL DEFAULT 0 CHECK (like_count >= 0),
  favorite_count bigint NOT NULL DEFAULT 0 CHECK (favorite_count >= 0),
  view_count bigint NOT NULL DEFAULT 0 CHECK (view_count >= 0),
  published_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE INDEX works_owner_type_idx ON works (owner_id, type, updated_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX works_public_idx ON works (status, published_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX works_series_idx ON works (series_id, updated_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE books (
  work_id text PRIMARY KEY REFERENCES works(id) ON DELETE CASCADE,
  step integer NOT NULL DEFAULT 1 CHECK (step BETWEEN 1 AND 4),
  theme text NOT NULL DEFAULT '',
  genre text NOT NULL DEFAULT '',
  age_range text NOT NULL DEFAULT '',
  language text NOT NULL DEFAULT 'zh-CN',
  perspective text NOT NULL DEFAULT '第三人称',
  word_target integer NOT NULL DEFAULT 600 CHECK (word_target BETWEEN 100 AND 10000),
  deep_think boolean NOT NULL DEFAULT false,
  web_search boolean NOT NULL DEFAULT false,
  personification boolean NOT NULL DEFAULT false,
  story text NOT NULL DEFAULT '',
  synopsis text NOT NULL DEFAULT '',
  moral text NOT NULL DEFAULT '',
  story_version integer NOT NULL DEFAULT 0,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE book_characters (
  id text PRIMARY KEY,
  work_id text NOT NULL REFERENCES books(work_id) ON DELETE CASCADE,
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
  status text NOT NULL DEFAULT 'draft',
  library_owner_id text REFERENCES users(id) ON DELETE SET NULL,
  use_count integer NOT NULL DEFAULT 0,
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX book_characters_work_idx ON book_characters (work_id, sort_order);
CREATE INDEX book_characters_library_idx ON book_characters (library_owner_id, created_at DESC);

CREATE TABLE book_shots (
  id text PRIMARY KEY,
  work_id text NOT NULL REFERENCES books(work_id) ON DELETE CASCADE,
  shot_index integer NOT NULL CHECK (shot_index > 0),
  act text NOT NULL DEFAULT '',
  title text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  narration text NOT NULL DEFAULT '',
  visual text NOT NULL DEFAULT '',
  page_id text,
  status text NOT NULL DEFAULT 'draft',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (work_id, shot_index)
);

CREATE TABLE assets (
  id text PRIMARY KEY,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  organization_id text REFERENCES organizations(id) ON DELETE SET NULL,
  kind text NOT NULL CHECK (kind IN ('image', 'audio', 'video', 'file')),
  name text NOT NULL,
  storage_key text NOT NULL UNIQUE,
  mime_type text NOT NULL,
  size_bytes bigint NOT NULL CHECK (size_bytes >= 0),
  width integer,
  height integer,
  sha256 text,
  status text NOT NULL DEFAULT 'ready' CHECK (status IN ('pending', 'ready', 'rejected', 'deleted')),
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE INDEX assets_owner_idx ON assets (owner_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX assets_org_idx ON assets (organization_id, created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE asset_references (
  asset_id text NOT NULL REFERENCES assets(id) ON DELETE RESTRICT,
  resource_type text NOT NULL,
  resource_id text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (asset_id, resource_type, resource_id)
);

CREATE TABLE editor_documents (
  work_id text PRIMARY KEY REFERENCES works(id) ON DELETE CASCADE,
  schema_version integer NOT NULL DEFAULT 1,
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  document jsonb NOT NULL,
  updated_by text REFERENCES users(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX editor_documents_updated_idx ON editor_documents (updated_at DESC);

CREATE TABLE editor_revisions (
  id text PRIMARY KEY,
  work_id text NOT NULL REFERENCES works(id) ON DELETE CASCADE,
  revision bigint NOT NULL,
  label text NOT NULL DEFAULT '',
  automatic boolean NOT NULL DEFAULT false,
  schema_version integer NOT NULL DEFAULT 1,
  document jsonb NOT NULL,
  created_by text REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (work_id, revision)
);
CREATE INDEX editor_revisions_work_idx ON editor_revisions (work_id, created_at DESC);

CREATE TABLE page_audio (
  id text PRIMARY KEY,
  work_id text NOT NULL REFERENCES works(id) ON DELETE CASCADE,
  page_id text NOT NULL,
  voice_id text NOT NULL,
  asset_id text REFERENCES assets(id) ON DELETE SET NULL,
  status text NOT NULL DEFAULT 'pending',
  duration_ms integer,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (work_id, page_id, voice_id)
);

CREATE TABLE canvas_snapshots (
  id text PRIMARY KEY,
  work_id text NOT NULL REFERENCES works(id) ON DELETE CASCADE,
  page_id text NOT NULL,
  asset_id text REFERENCES assets(id) ON DELETE SET NULL,
  width integer,
  height integer,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER series_touch_updated_at BEFORE UPDATE ON series
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER works_touch_updated_at BEFORE UPDATE ON works
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER books_touch_updated_at BEFORE UPDATE ON books
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER book_characters_touch_updated_at BEFORE UPDATE ON book_characters
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER book_shots_touch_updated_at BEFORE UPDATE ON book_shots
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER page_audio_touch_updated_at BEFORE UPDATE ON page_audio
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS canvas_snapshots;
DROP TABLE IF EXISTS page_audio;
DROP TABLE IF EXISTS editor_revisions;
DROP TABLE IF EXISTS editor_documents;
DROP TABLE IF EXISTS asset_references;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS book_shots;
DROP TABLE IF EXISTS book_characters;
DROP TABLE IF EXISTS books;
DROP TABLE IF EXISTS works;
DROP TABLE IF EXISTS series;
