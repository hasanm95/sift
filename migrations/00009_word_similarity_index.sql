-- +goose Up
DROP INDEX IF EXISTS idx_listings_title_trgm;
CREATE INDEX idx_listings_title_trgm ON listings USING GIST (title gist_trgm_ops);

-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format(
        'ALTER DATABASE %I SET pg_trgm.word_similarity_threshold = 0.4',
        current_database()
    );
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP INDEX IF EXISTS idx_listings_title_trgm;
CREATE INDEX idx_listings_title_trgm ON listings USING GIN (title gin_trgm_ops);

-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format(
        'ALTER DATABASE %I RESET pg_trgm.word_similarity_threshold',
        current_database()
    );
END
$$;
-- +goose StatementEnd
