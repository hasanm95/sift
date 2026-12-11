-- +goose Up
CREATE TABLE listings (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    seller_id  BIGINT NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    title      TEXT NOT NULL,
    details    TEXT NOT NULL,
    price      BIGINT NOT NULL CHECK (price >= 0),
    type       VARCHAR(100) NOT NULL REFERENCES categories (name),
    location   TEXT NOT NULL REFERENCES locations (name),
    status     VARCHAR(50) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN ('active', 'sold', 'removed'))
);

-- +goose Down
DROP TABLE listings;
