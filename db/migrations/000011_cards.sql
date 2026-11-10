-- +goose Up
CREATE TABLE card_themes (
  id text PRIMARY KEY,
  name text NOT NULL,
  faction text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  cover_url text NOT NULL DEFAULT '',
  color text NOT NULL DEFAULT '#8A5A44',
  tags jsonb NOT NULL DEFAULT '[]'::jsonb,
  prompt text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE card_sets (
  id text PRIMARY KEY,
  work_id text NOT NULL UNIQUE REFERENCES works(id) ON DELETE CASCADE,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  theme_id text NOT NULL REFERENCES card_themes(id) ON DELETE RESTRICT,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  mode text NOT NULL DEFAULT 'preset' CHECK (mode IN ('preset', 'custom')),
  card_count integer NOT NULL DEFAULT 12 CHECK (card_count BETWEEN 1 AND 24),
  step integer NOT NULL DEFAULT 2 CHECK (step BETWEEN 1 AND 3),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX card_sets_owner_idx ON card_sets (owner_id, updated_at DESC);

CREATE TABLE cards (
  id text PRIMARY KEY,
  set_id text NOT NULL REFERENCES card_sets(id) ON DELETE CASCADE,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_index integer NOT NULL CHECK (card_index > 0),
  type text NOT NULL CHECK (type IN ('role', 'item', 'scene')),
  name text NOT NULL,
  title text NOT NULL DEFAULT '',
  rarity text NOT NULL DEFAULT 'R' CHECK (rarity IN ('SSR', 'SR', 'R')),
  role text NOT NULL DEFAULT '',
  cost integer NOT NULL DEFAULT 0 CHECK (cost BETWEEN 0 AND 12),
  attack integer NOT NULL DEFAULT 0 CHECK (attack BETWEEN 0 AND 30),
  health integer NOT NULL DEFAULT 0 CHECK (health BETWEEN 0 AND 40),
  element text NOT NULL DEFAULT '',
  skill_name text NOT NULL DEFAULT '',
  skill_description text NOT NULL DEFAULT '',
  backstory text NOT NULL DEFAULT '',
  image_url text NOT NULL DEFAULT '',
  back_color text NOT NULL DEFAULT '#8A5A44',
  back_text text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'ready', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (set_id, card_index)
);
CREATE INDEX cards_set_idx ON cards (set_id, card_index);

CREATE TRIGGER card_themes_touch_updated_at BEFORE UPDATE ON card_themes
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER card_sets_touch_updated_at BEFORE UPDATE ON card_sets
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();
CREATE TRIGGER cards_touch_updated_at BEFORE UPDATE ON cards
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS cards;
DROP TABLE IF EXISTS card_sets;
DROP TABLE IF EXISTS card_themes;
