-- +goose Up
ALTER TABLE listings DROP COLUMN search_vector;

ALTER TABLE listings ADD COLUMN search_vector tsvector
GENERATED ALWAYS AS (
    setweight(to_tsvector('english', coalesce(title, '')), 'A') ||
    setweight(to_tsvector('english', coalesce(details, '')), 'B')
) STORED;

CREATE INDEX idx_listings_search_vector ON listings USING GIN (search_vector);

CREATE INDEX idx_listings_status_created_at ON listings (status, created_at DESC, id DESC);
CREATE INDEX idx_listings_status_price ON listings (status, price);
CREATE INDEX idx_listings_status_type ON listings (status, type);
CREATE INDEX idx_listings_status_location ON listings (status, location);

-- +goose Down
DROP INDEX IF EXISTS idx_listings_status_location;
DROP INDEX IF EXISTS idx_listings_status_type;
DROP INDEX IF EXISTS idx_listings_status_price;
DROP INDEX IF EXISTS idx_listings_status_created_at;

DROP INDEX IF EXISTS idx_listings_search_vector;
ALTER TABLE listings DROP COLUMN IF EXISTS search_vector;
