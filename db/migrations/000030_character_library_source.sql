-- +goose Up
ALTER TABLE book_characters ADD COLUMN source_library_id text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX book_characters_source_library_idx ON book_characters (work_id, source_library_id) WHERE source_library_id <> '';

-- +goose Down
DROP INDEX IF EXISTS book_characters_source_library_idx;
ALTER TABLE book_characters DROP COLUMN source_library_id;
