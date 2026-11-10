-- +goose Up
-- Extensions are database-scoped and shared by all migration schemas. Install
-- them in public so search_path = <tenant schema>, public can resolve them.
CREATE EXTENSION IF NOT EXISTS pgcrypto SCHEMA public;
CREATE EXTENSION IF NOT EXISTS citext SCHEMA public;

-- +goose Down
DROP EXTENSION IF EXISTS citext;
DROP EXTENSION IF EXISTS pgcrypto;
