-- +goose Up
ALTER TABLE application_state ADD COLUMN state_revision bigint NOT NULL DEFAULT 0 CHECK (state_revision >= 0);

-- +goose Down
ALTER TABLE application_state DROP COLUMN state_revision;
