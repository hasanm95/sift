package listings

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"path"

	"github.com/HugoSmits86/nativewebp"
	"github.com/hasanm95/sift/internal/queue"
	"github.com/hasanm95/sift/internal/storage"
	"github.com/riverqueue/river"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const maxDisplaySide = 1600

type PhotoWorker struct {
	river.WorkerDefaults[queue.ProcessPhotoArgs]
	repo    Repository
	storage storage.ObjectStorage
}

func NewPhotoWorker(repo Repository, store storage.ObjectStorage) *PhotoWorker {
	return &PhotoWorker{
		repo:    repo,
		storage: store,
	}
}

func (w *PhotoWorker) Work(ctx context.Context, job *river.Job[queue.ProcessPhotoArgs]) error {
	log.Printf("process photo job id=%d photo_id=%d", job.ID, job.Args.PhotoID)

	photo, err := w.repo.GetPhotoByID(ctx, job.Args.PhotoID)
	if err != nil {
		return err
	}

	if photo.Status != PhotoStatusProcessing {
		return nil
	}

	data, err := w.storage.GetObject(ctx, photo.OriginalKey)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			_ = w.repo.MarkPhotoFailed(ctx, photo.ID)
			return nil //nolint:nilerr // the upload never landed; retrying cannot succeed
		}
		return w.retryOrFail(ctx, job, photo.ID, err)
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		_ = w.storage.DeleteObject(ctx, photo.OriginalKey)
		_ = w.repo.MarkPhotoFailed(ctx, photo.ID)
		return nil //nolint:nilerr // a broken file is permanent; retrying cannot succeed
	}

	img = resizeToMax(img, maxDisplaySide)

	var buf bytes.Buffer
	if err := nativewebp.Encode(&buf, img, &nativewebp.Options{CompressionLevel: nativewebp.DefaultCompression}); err != nil {
		_ = w.repo.MarkPhotoFailed(ctx, photo.ID)
		return nil //nolint:nilerr // encoding failure is permanent for this file; do not retry
	}

	displayKey := path.Join(path.Dir(photo.OriginalKey), "display.webp")
	if err := w.storage.PutObject(ctx, displayKey, buf.Bytes(), "image/webp"); err != nil {
		return w.retryOrFail(ctx, job, photo.ID, err)
	}

	bounds := img.Bounds()
	if err := w.repo.MarkPhotoReady(ctx, photo.ID, displayKey, int32(bounds.Dx()), int32(bounds.Dy()), int32(buf.Len())); err != nil { //nolint:gosec // dimensions are bounded by maxDisplaySide and the upload limit
		if errors.Is(err, ErrPhotoNotFound) {
			return nil //nolint:nilerr // the photo row was deleted while processing; there is nothing left to update
		}
		return err
	}

	log.Printf("photo id=%d ready %dx%d webp=%d bytes", photo.ID, bounds.Dx(), bounds.Dy(), buf.Len())

	return nil
}

func (w *PhotoWorker) retryOrFail(ctx context.Context, job *river.Job[queue.ProcessPhotoArgs], photoID int64, cause error) error {
	if job.Attempt >= job.MaxAttempts {
		_ = w.repo.MarkPhotoFailed(ctx, photoID)
		return nil
	}

	return fmt.Errorf("process photo: %w", cause)
}

func resizeToMax(img image.Image, maxSide int) image.Image {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	if width <= maxSide && height <= maxSide {
		return img
	}

	scale := float64(maxSide) / float64(max(width, height))
	dst := image.NewRGBA(image.Rect(0, 0, int(float64(width)*scale), int(float64(height)*scale)))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, draw.Over, nil)

	return dst
}
