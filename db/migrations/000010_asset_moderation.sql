-- +goose Up
CREATE TABLE asset_moderation_items (
  id text PRIMARY KEY,
  asset_id text NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  owner_name text NOT NULL DEFAULT '',
  kind text NOT NULL,
  name text NOT NULL,
  url text NOT NULL,
  mime_type text NOT NULL,
  size_bytes bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
  risk text NOT NULL DEFAULT 'low' CHECK (risk IN ('low', 'medium', 'high')),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
  reason text NOT NULL DEFAULT '',
  reviewer_name text NOT NULL DEFAULT '',
  reviewed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX asset_moderation_status_idx ON asset_moderation_items (status, created_at);
CREATE INDEX asset_moderation_owner_idx ON asset_moderation_items (owner_id, created_at DESC);
CREATE UNIQUE INDEX asset_moderation_asset_idx ON asset_moderation_items (asset_id);

CREATE TRIGGER asset_moderation_items_touch_updated_at BEFORE UPDATE ON asset_moderation_items
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS asset_moderation_items;
