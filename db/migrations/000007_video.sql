-- +goose Up
CREATE TABLE video_projects (
  work_id text PRIMARY KEY REFERENCES works(id) ON DELETE CASCADE,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  step integer NOT NULL DEFAULT 1 CHECK (step BETWEEN 1 AND 4),
  theme text NOT NULL DEFAULT '',
  genre text NOT NULL DEFAULT '',
  script text NOT NULL DEFAULT '',
  summary text NOT NULL DEFAULT '',
  moral text NOT NULL DEFAULT '',
  style text NOT NULL DEFAULT '',
  ratio text NOT NULL DEFAULT '16:9' CHECK (ratio IN ('16:9', '9:16', '1:1')),
  duration_seconds numeric(8,2) NOT NULL DEFAULT 0 CHECK (duration_seconds >= 0),
  voice text NOT NULL DEFAULT '',
  music_id text NOT NULL DEFAULT '',
  music_title text NOT NULL DEFAULT '',
  subtitle_style text NOT NULL DEFAULT 'candy',
  subtitle_font_size integer NOT NULL DEFAULT 42 CHECK (subtitle_font_size BETWEEN 28 AND 64),
  subtitle_position text NOT NULL DEFAULT 'bottom' CHECK (subtitle_position IN ('top', 'middle', 'bottom')),
  cover_title text NOT NULL DEFAULT '',
  cover_subtitle text NOT NULL DEFAULT '',
  cover_url text NOT NULL DEFAULT '',
  agreement_version text NOT NULL DEFAULT '',
  agreement_accepted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX video_projects_owner_idx ON video_projects (owner_id, updated_at DESC);

CREATE TABLE video_shots (
  id text PRIMARY KEY,
  work_id text NOT NULL REFERENCES video_projects(work_id) ON DELETE CASCADE,
  shot_index integer NOT NULL CHECK (shot_index > 0),
  title text NOT NULL DEFAULT '',
  narration text NOT NULL DEFAULT '',
  visual text NOT NULL DEFAULT '',
  prompt text NOT NULL DEFAULT '',
  image_url text NOT NULL DEFAULT '',
  clip_url text NOT NULL DEFAULT '',
  duration_seconds numeric(6,2) NOT NULL DEFAULT 4 CHECK (duration_seconds BETWEEN 1 AND 30),
  transition text NOT NULL DEFAULT 'fade' CHECK (transition IN ('fade', 'slide', 'zoom', 'none')),
  subtitle text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (work_id, shot_index)
);
CREATE INDEX video_shots_work_idx ON video_shots (work_id, shot_index);

CREATE TABLE video_exports (
  id text PRIMARY KEY,
  work_id text NOT NULL REFERENCES video_projects(work_id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  format text NOT NULL,
  width integer NOT NULL CHECK (width > 0),
  height integer NOT NULL CHECK (height > 0),
  watermark boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX video_exports_user_idx ON video_exports (user_id, created_at DESC);

CREATE TRIGGER video_projects_touch_updated_at BEFORE UPDATE ON video_projects
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER video_shots_touch_updated_at BEFORE UPDATE ON video_shots
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS video_exports;
DROP TABLE IF EXISTS video_shots;
DROP TABLE IF EXISTS video_projects;
