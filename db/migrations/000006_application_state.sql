-- +goose Up
CREATE TABLE application_state (
  id text PRIMARY KEY CHECK (id = 'default'),
  schema_version integer NOT NULL CHECK (schema_version > 0),
  payload jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS application_state;
