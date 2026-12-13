package main

import (
	"context"
	"fmt"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/hasanm95/sift/internal/config"
	"github.com/hasanm95/sift/internal/database"
	"github.com/hasanm95/sift/internal/listings"
	"github.com/hasanm95/sift/internal/storage"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.LoadWorker()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := database.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	store, err := storage.NewS3Storage(ctx, storage.S3Config{
		Region:          cfg.S3Region,
		Bucket:          cfg.S3Bucket,
		Endpoint:        cfg.S3Endpoint,
		AccessKeyID:     cfg.S3AccessKeyID,
		SecretAccessKey: cfg.S3SecretAccessKey,
		UsePathStyle:    cfg.S3UsePathStyle,
	})
	if err != nil {
		return fmt.Errorf("init s3 storage: %w", err)
	}

	repo := listings.NewRepository(pool)
	workers := river.NewWorkers()
	river.AddWorker(workers, listings.NewPhotoWorker(*repo, store))

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Workers: workers,
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {
				MaxWorkers: 4,
			},
		},
	})
	if err != nil {
		return fmt.Errorf("init river client: %w", err)
	}

	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start river: %w", err)
	}
	log.Print("worker listening on river_insert")

	<-ctx.Done()

	stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return client.Stop(stopCtx)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
