-- +goose Up
ALTER TABLE listings 
ADD COLUMN search_vector tsvector
GENERATED ALWAYS AS (
    setweight(to_tsvector('english', coalesce('title', '')), 'A') ||
    setweight(to_tsvector('english', coalesce('description', '')), 'B')
) STORED;

CREATE INDEX idx_listings_search_vector ON listings USING GIN (search_vector);

-- +goose Down
DROP COLUMN search_vector;
DROP INDEX idx_listings_search_vector;
