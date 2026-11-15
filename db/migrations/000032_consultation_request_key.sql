-- +goose Up
ALTER TABLE consultations ADD COLUMN request_key text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX consultations_request_key_idx ON consultations (request_key) WHERE request_key <> '';

-- +goose Down
DROP INDEX consultations_request_key_idx;
ALTER TABLE consultations DROP COLUMN request_key;
