package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	bulkBatchSize = 10_000
	fakeEmail     = "fake@sift.local"
)

func runBulk(ctx context.Context, pool *pgxpool.Pool, target int) error {
	if target <= 0 {
		return fmt.Errorf("bulk listing count must be positive")
	}

	sellerID, err := ensureFakeSeller(ctx, pool)
	if err != nil {
		return err
	}

	if err := insertBulkListings(ctx, pool, sellerID, target); err != nil {
		return err
	}

	return ensureFakePhotos(ctx, pool, sellerID)
}

func ensureFakeSeller(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	const query = `
		INSERT INTO users (email, password_hash)
		VALUES ($1, 'x')
		ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
		RETURNING id
	`

	var id int64
	if err := pool.QueryRow(ctx, query, fakeEmail).Scan(&id); err != nil {
		return 0, fmt.Errorf("seed fake seller: %w", err)
	}

	return id, nil
}

func insertBulkListings(ctx context.Context, pool *pgxpool.Pool, sellerID int64, target int) error {
	var existing int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM listings WHERE seller_id = $1`, sellerID).Scan(&existing); err != nil {
		return fmt.Errorf("count fake listings: %w", err)
	}

	if existing >= target {
		log.Printf("%d bulk listings already exist (target %d), skipping", existing, target)
		return nil
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano())) //nolint:gosec // fake data, not security-sensitive
	start := time.Now()
	now := time.Now()

	rows := make([][]any, 0, bulkBatchSize)

	inserted := 0
	flush := func() error {
		if len(rows) == 0 {
			return nil
		}
		if _, err := pool.CopyFrom(ctx, pgx.Identifier{"listings"}, []string{
			"seller_id", "title", "details", "price", "type", "location", "status", "created_at",
		}, pgx.CopyFromRows(rows)); err != nil {
			return fmt.Errorf("copy listings: %w", err)
		}
		inserted += len(rows)
		rows = rows[:0]
		return nil
	}

	for i := existing; i < target; i++ {
		category := categories[i%len(categories)]
		noun := nouns[category][rng.Intn(len(nouns[category]))]
		title := fmt.Sprintf("%s %s %d", adjectives[rng.Intn(len(adjectives))], noun, i)
		details := fmt.Sprintf("Fake listing %d. A %s %s in good condition from a smoke-free home.", i, adjectives[rng.Intn(len(adjectives))], noun)
		price := int64(rng.Intn(1_000_000) + 100)
		location := locations[rng.Intn(len(locations))]

		status := "active"
		switch i % 100 {
		case 0:
			status = "removed"
		case 1:
			status = "sold"
		}

		createdAt := now.Add(-time.Duration(rng.Intn(365*24*60)) * time.Minute)

		rows = append(rows, []any{sellerID, title, details, price, category, location, status, createdAt})

		if len(rows) == bulkBatchSize {
			if err := flush(); err != nil {
				return err
			}
			if inserted%100_000 == 0 {
				log.Printf("inserted %d/%d bulk listings (%s)", inserted, target-existing, time.Since(start).Round(time.Second))
			}
		}
	}

	if err := flush(); err != nil {
		return err
	}

	log.Printf("done: %d bulk listings inserted for %s in %s", inserted, fakeEmail, time.Since(start).Round(time.Second))
	return nil
}

func ensureFakePhotos(ctx context.Context, pool *pgxpool.Pool, sellerID int64) error {
	const query = `
		INSERT INTO listing_photos (listing_id, status, original_key, display_key, width, height, bytes)
		SELECT
			l.id,
			'ready',
			'listings/' || l.id || '/fake/original',
			'listings/' || l.id || '/fake/display.webp',
			1200,
			900,
			150000
		FROM listings l
		WHERE l.seller_id = $1
		  AND NOT EXISTS (SELECT 1 FROM listing_photos p WHERE p.listing_id = l.id)
	`

	start := time.Now()
	tag, err := pool.Exec(ctx, query, sellerID)
	if err != nil {
		return fmt.Errorf("seed fake photos: %w", err)
	}

	log.Printf("done: %d ready photo rows in %s", tag.RowsAffected(), time.Since(start).Round(time.Second)) //nolint:gosec // counts and durations only
	return nil
}
