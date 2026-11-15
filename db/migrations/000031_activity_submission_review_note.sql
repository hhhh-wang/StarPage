-- +goose Up
ALTER TABLE activity_submissions
  ADD COLUMN review_note text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE activity_submissions DROP COLUMN review_note;
