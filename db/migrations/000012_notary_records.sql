-- +goose Up
CREATE TABLE notary_records (
  id text PRIMARY KEY,
  certificate_no text NOT NULL UNIQUE,
  work_id text NOT NULL REFERENCES works(id) ON DELETE RESTRICT,
  publication_id text NOT NULL REFERENCES publications(id) ON DELETE RESTRICT,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  owner_name text NOT NULL DEFAULT '',
  title text NOT NULL,
  kind text NOT NULL,
  content_hash text NOT NULL,
  hash_algorithm text NOT NULL DEFAULT 'SHA-256',
  signature text NOT NULL,
  signature_method text NOT NULL DEFAULT 'HMAC-SHA256',
  issuer text NOT NULL,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
  issued_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notary_records_work_idx ON notary_records (work_id, issued_at DESC);
CREATE UNIQUE INDEX notary_records_active_publication_idx ON notary_records (publication_id) WHERE status = 'active';

CREATE TRIGGER notary_records_touch_updated_at BEFORE UPDATE ON notary_records
FOR EACH ROW EXECUTE FUNCTION starpage_touch_updated_at();

-- +goose Down
DROP TABLE IF EXISTS notary_records;
