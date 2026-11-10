-- +goose Up
CREATE TABLE asset_favorites (
  asset_id text NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (asset_id, user_id)
);
CREATE INDEX asset_favorites_user_idx ON asset_favorites (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS asset_favorites;
