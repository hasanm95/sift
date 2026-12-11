-- +goose Up
CREATE TABLE listing_photos (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    listing_id   BIGINT NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    status       VARCHAR(50) NOT NULL DEFAULT 'pending',
    original_key TEXT NOT NULL,
    display_key  TEXT,
    width        INTEGER,
    height       INTEGER,
    bytes        INTEGER,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN ('pending', 'processing', 'ready', 'failed'))
);

CREATE INDEX idx_listing_photos_listing_id ON listing_photos (listing_id);
CREATE INDEX idx_listing_photos_status_created_at ON listing_photos (status, created_at);

-- +goose Down
DROP TABLE listing_photos;
