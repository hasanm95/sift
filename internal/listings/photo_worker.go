package listings

import (
	"context"
	"log"

	"github.com/hasanm95/sift/internal/queue"
	"github.com/riverqueue/river"
)

type PhotoWorker struct {
	river.WorkerDefaults[queue.ProcessPhotoArgs]
}

func NewPhotoWorker() *PhotoWorker {
	return &PhotoWorker{}
}

func (w *PhotoWorker) Work(_ context.Context, job *river.Job[queue.ProcessPhotoArgs]) error {
	log.Printf("process photo job id=%d photo_id=%d", job.ID, job.Args.PhotoID)
	return nil
}
