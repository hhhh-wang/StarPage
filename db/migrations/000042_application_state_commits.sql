-- +goose Up
CREATE TABLE application_state_commits (
  commit_id varchar(64) PRIMARY KEY,
  state_id text NOT NULL REFERENCES application_state(id) ON DELETE CASCADE,
  state_revision bigint NOT NULL CHECK (state_revision > 0),
  payload_hash varchar(64) NOT NULL CHECK (payload_hash ~ '^[0-9a-f]{64}$'),
  committed_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (state_id, state_revision)
);

-- +goose Down
DROP TABLE application_state_commits;
