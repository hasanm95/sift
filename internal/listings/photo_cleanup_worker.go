package listings

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/hasanm95/sift/internal/queue"
	"github.com/hasanm95/sift/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

const stalePendingAfter = time.Hour

type PhotoCleanupWorker struct {
	river.WorkerDefaults[queue.PhotoCleanupArgs]
	repo    Repository
	storage storage.ObjectStorage
	river   *river.Client[pgx.Tx]
}

func NewPhotoCleanupWorker(repo Repository, store storage.ObjectStorage) *PhotoCleanupWorker {
	return &PhotoCleanupWorker{
		repo:    repo,
		storage: store,
	}
}

func (w *PhotoCleanupWorker) SetRiverClient(client *river.Client[pgx.Tx]) {
	w.river = client
}

func (w *PhotoCleanupWorker) Work(ctx context.Context, job *river.Job[queue.PhotoCleanupArgs]) error {
	photos, err := w.repo.ListStalePendingPhotos(ctx, stalePendingAfter)
	if err != nil {
		return err
	}

	for _, photo := range photos {
		_, err := w.storage.HeadObject(ctx, photo.OriginalKey)

		switch {
		case err == nil:
			if err = w.repo.MarkProcessingAndEnqueue(ctx, w.river, photo.ID); err != nil && !errors.Is(err, ErrInvalidTransition) {
				return fmt.Errorf("requeue stale photo %d: %w", photo.ID, err)
			}
		case errors.Is(err, storage.ErrObjectNotFound):
			if err = w.repo.MarkPhotoFailed(ctx, photo.ID); err != nil {
				return fmt.Errorf("fail stale photo %d: %w", photo.ID, err)
			}
		default:
			return fmt.Errorf("head stale photo %d: %w", photo.ID, err)
		}
	}

	log.Printf("photo cleanup job id=%d checked %d stale pending photos", job.ID, len(photos))

	return nil
}
