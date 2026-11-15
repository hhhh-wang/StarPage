-- +goose Up
ALTER TABLE activity_signups ADD COLUMN review_note text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE activity_signups DROP COLUMN review_note;
