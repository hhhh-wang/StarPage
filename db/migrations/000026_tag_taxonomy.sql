-- +goose Up
CREATE TABLE admin_tags (
  id text PRIMARY KEY,
  name text NOT NULL UNIQUE,
  category text NOT NULL DEFAULT '主题',
  color text NOT NULL DEFAULT '#6D4C91',
  enabled boolean NOT NULL DEFAULT true,
  sort integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_tags_category_idx ON admin_tags (category, sort, name);

-- +goose Down
DROP TABLE IF EXISTS admin_tags;
