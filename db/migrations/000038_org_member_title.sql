-- +goose Up
ALTER TABLE org_members ADD CONSTRAINT org_members_title_length_check CHECK (char_length(title) <= 40) NOT VALID;

-- +goose Down
ALTER TABLE org_members DROP CONSTRAINT org_members_title_length_check;
