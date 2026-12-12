-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX idx_listings_title_trgm ON listings USING GIN (title gin_trgm_ops);

-- +goose Down
DROP INDEX IF EXISTS idx_listings_title_trgm;
