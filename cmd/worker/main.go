package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hasanm95/sift/internal/database"
	"github.com/hasanm95/sift/internal/queue"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

  type spyWorker struct {
    	river.WorkerDefaults[queue.ProcessPhotoArgs] 
    }

func (w *spyWorker) Work(ctx context.Context, job *river.Job[queue.ProcessPhotoArgs]) error {
	log.Printf("job received id=%d photo_id=%d attempt=%d/%d", job.ID, job.Args.PhotoID, job.Attempt, job.MaxAttempts)
	return nil
}
func (w *spyWorker) Kind() string { 
	return queue.ProcessPhotoArgs{}.Kind() 
}

func run() error {
 	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
    defer stop()

	dbURL := os.Getenv("DATABASE_URL")
	pool, err := database.New(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	workers := river.NewWorkers()
	river.AddWorker(workers, &spyWorker{})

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