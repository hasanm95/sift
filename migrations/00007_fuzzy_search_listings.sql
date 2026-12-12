-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;
-- Add GIN trigram index on name for fast fuzzy matching
CREATE INDEX idx_listings_name_trgm ON items USING GIN (name gin_trgm_ops);

-- +goose Down
DROP INDEX idx_listings_name_trgm;
