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
	"github.com/hasanm95/sift/internal/queue"
	"github.com/hasanm95/sift/internal/storage"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
)

const (
	jobTimeout           = 2 * time.Minute
	jobStuckThreshold    = 10 * time.Second
	rescueStuckJobsAfter = 5 * time.Minute
	photoCleanupInterval = 10 * time.Minute
)

type alertErrorHandler struct{}

func (alertErrorHandler) HandleError(_ context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	log.Printf("job error id=%d kind=%s attempt=%d/%d err=%v", job.ID, job.Kind, job.Attempt, job.MaxAttempts, err)
	if job.Attempt >= job.MaxAttempts {
		log.Printf("ALERT: job discarded id=%d kind=%s attempts=%d err=%v", job.ID, job.Kind, job.Attempt, err)
	}
	return &river.ErrorHandlerResult{}
}

func (alertErrorHandler) HandlePanic(_ context.Context, job *rivertype.JobRow, panicVal any, _ string) *river.ErrorHandlerResult {
	log.Printf("ALERT: job panic id=%d kind=%s panic=%v", job.ID, job.Kind, panicVal)
	return &river.ErrorHandlerResult{}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.LoadWorker()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := database.New(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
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
	cleanupWorker := listings.NewPhotoCleanupWorker(*repo, store)

	workers := river.NewWorkers()
	river.AddWorker(workers, listings.NewPhotoWorker(*repo, store))
	river.AddWorker(workers, cleanupWorker)

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Workers: workers,
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {
				MaxWorkers: 4,
			},
		},
		JobTimeout:           jobTimeout,
		JobStuckThreshold:    jobStuckThreshold,
		RescueStuckJobsAfter: rescueStuckJobsAfter,
		ErrorHandler:         alertErrorHandler{},
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(
				river.PeriodicInterval(photoCleanupInterval),
				func() (river.JobArgs, *river.InsertOpts) {
					return queue.PhotoCleanupArgs{}, nil
				},
				&river.PeriodicJobOpts{ID: "photo_cleanup", RunOnStart: true},
			),
		},
	})
	if err != nil {
		return fmt.Errorf("init river client: %w", err)
	}

	cleanupWorker.SetRiverClient(client)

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
