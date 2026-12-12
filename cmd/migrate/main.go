package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/hasanm95/sift/internal/database"
	"github.com/hasanm95/sift/internal/queue"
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

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := database.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := queue.Migrate(ctx, pool); err != nil {
		return err
	}

	log.Print("river migrations applied")
	return nil
}
