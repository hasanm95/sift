package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/hasanm95/sift/internal/database"
	"github.com/hasanm95/sift/internal/reference"
)

var (
	categories = []string{
		"vehicles",
		"electronics",
		"furniture",
		"clothing",
		"sports",
		"books",
		"home-garden",
		"other",
	}
	locations = []string{
		"Berlin",
		"Hamburg",
		"Munich",
		"Cologne",
		"Frankfurt",
		"Stuttgart",
	}
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.New(ctx, url)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	if err := seed(ctx, reference.NewCategoryRepository(pool), categories); err != nil {
		return err
	}

	return seed(ctx, reference.NewLocationRepository(pool), locations)
}

func seed(ctx context.Context, repo *reference.Repository, names []string) error {
	for _, name := range names {
		if _, err := repo.Create(ctx, name); err != nil && !errors.Is(err, reference.ErrDuplicate) {
			return fmt.Errorf("seed %q: %w", name, err)
		}
	}

	log.Printf("seeded %d names", len(names))
	return nil
}
