-- +goose Up
ALTER TABLE application_state ADD COLUMN media_projection_version integer NOT NULL DEFAULT 0 CHECK (media_projection_version BETWEEN 0 AND 1);
ALTER TABLE assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE assets FORCE ROW LEVEL SECURITY;
CREATE POLICY assets_owner_access ON assets
  USING (owner_id=current_setting('app.user_id',true))
  WITH CHECK (owner_id=current_setting('app.user_id',true));
ALTER TABLE asset_favorites ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_favorites FORCE ROW LEVEL SECURITY;
CREATE POLICY asset_favorites_owner_access ON asset_favorites
  USING (user_id=current_setting('app.user_id',true))
  WITH CHECK (user_id=current_setting('app.user_id',true) AND EXISTS (SELECT 1 FROM assets WHERE assets.id=asset_favorites.asset_id AND assets.owner_id=asset_favorites.user_id));
ALTER TABLE asset_references ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_references FORCE ROW LEVEL SECURITY;
CREATE POLICY asset_references_owner_access ON asset_references
  USING (EXISTS (SELECT 1 FROM assets WHERE assets.id=asset_references.asset_id AND assets.owner_id=current_setting('app.user_id',true)))
  WITH CHECK (EXISTS (SELECT 1 FROM assets WHERE assets.id=asset_references.asset_id AND assets.owner_id=current_setting('app.user_id',true)));

CREATE TABLE asset_cleanup_jobs (
  id text PRIMARY KEY,
  asset_id text NOT NULL UNIQUE REFERENCES assets(id) ON DELETE RESTRICT,
  storage_key text NOT NULL,
  status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','succeeded')),
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts>=0),
  available_at timestamptz NOT NULL DEFAULT now(),
  lease_token text NOT NULL DEFAULT '',
  lease_until timestamptz,
  last_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz
);
CREATE INDEX asset_cleanup_pending_idx ON asset_cleanup_jobs(status,available_at,lease_until);

-- +goose Down
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM asset_cleanup_jobs WHERE status<>'succeeded') THEN
    RAISE EXCEPTION 'asset cleanup jobs are pending; downgrade would discard required file cleanup';
  END IF;
END $$;
DROP TABLE asset_cleanup_jobs;
DROP POLICY asset_references_owner_access ON asset_references;
ALTER TABLE asset_references NO FORCE ROW LEVEL SECURITY;
ALTER TABLE asset_references DISABLE ROW LEVEL SECURITY;
DROP POLICY asset_favorites_owner_access ON asset_favorites;
ALTER TABLE asset_favorites NO FORCE ROW LEVEL SECURITY;
ALTER TABLE asset_favorites DISABLE ROW LEVEL SECURITY;
DROP POLICY assets_owner_access ON assets;
ALTER TABLE application_state DROP COLUMN media_projection_version;
