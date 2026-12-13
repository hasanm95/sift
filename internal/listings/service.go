package listings

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/hasanm95/sift/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

var ErrInvalidCursor = errors.New("invalid cursor")

type Service struct {
	repo        RepositoryInterface
	storage     storage.ObjectStorage
	riverClient *river.Client[pgx.Tx]
}

type ServiceInterface interface {
	Create(ctx context.Context, sellerID int64, req CreateRequest) (*Listing, error)
	GetByID(ctx context.Context, id int64) (*Listing, error)
	Update(ctx context.Context, sellerID, id int64, req UpdateRequest) (*Listing, error)
	MarkSold(ctx context.Context, sellerID, id int64) (*Listing, error)
	Remove(ctx context.Context, sellerID, id int64) error
	Search(ctx context.Context, f SearchFilter) (SearchResult, error)
	ReservePhotoUpload(ctx context.Context, sellerID, listingID int64, contentType string) (*ReservePhotoResponse, error)
	CompletePhotoUpload(ctx context.Context, sellerID, listingID, photoID int64) error
	DeletePhoto(ctx context.Context, sellerID, listingID, photoID int64) error
	ListReadyPhotos(ctx context.Context, listingID int64) ([]PhotoResponse, error)
}

func NewService(repo RepositoryInterface, storage storage.ObjectStorage, riverClient *river.Client[pgx.Tx]) *Service {
	return &Service{
		repo:        repo,
		storage:     storage,
		riverClient: riverClient,
	}
}

func (s *Service) Create(ctx context.Context, sellerID int64, req CreateRequest) (*Listing, error) {
	l := &Listing{
		SellerID: sellerID,
		Title:    req.Title,
		Details:  req.Details,
		Price:    req.Price,
		Type:     req.Type,
		Location: req.Location,
	}

	if err := s.repo.Create(ctx, l); err != nil {
		return nil, err
	}

	return l, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*Listing, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, sellerID, id int64, req UpdateRequest) (*Listing, error) {
	return s.repo.Update(ctx, sellerID, id, UpdateFields(req))
}

func (s *Service) MarkSold(ctx context.Context, sellerID, id int64) (*Listing, error) {
	return s.repo.MarkSold(ctx, sellerID, id)
}

func (s *Service) Remove(ctx context.Context, sellerID, id int64) error {
	return s.repo.Remove(ctx, sellerID, id)
}

func (s *Service) Search(ctx context.Context, filter SearchFilter) (SearchResult, error) {
	if filter.Limit == 0 {
		filter.Limit = 10
	}

	if filter.RawCursor != "" {
		cursor, err := decodeCursor(filter.RawCursor)
		if err != nil {
			return SearchResult{}, fmt.Errorf("%w: %w", ErrInvalidCursor, err)
		}
		if filter.Query != "" && cursor.Rank == nil {
			return SearchResult{}, fmt.Errorf("%w: missing rank for text query", ErrInvalidCursor)
		}
		filter.Cursor = &cursor
	}

	requestedLimit := filter.Limit
	// Fetch 1 extra item to check if there is a next page
	filter.Limit = requestedLimit + 1

	items, err := s.repo.Search(ctx, filter)
	if err != nil {
		return SearchResult{}, err
	}

	var hasMore bool
	var nextCursor string

	if len(items) > requestedLimit {
		hasMore = true
		items = items[:requestedLimit] // Trim the extra lookahead item
		lastItem := items[len(items)-1]

		c := Cursor{
			CreatedAt: lastItem.CreatedAt,
			ID:        lastItem.ID,
		}
		if filter.Query != "" {
			rank := lastItem.Rank
			c.Rank = &rank
		}

		nextCursor = encodeCursor(c)
	}

	result := SearchResult{
		Items:      items,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}

	return result, nil
}

func encodeCursor(c Cursor) string {
	b, _ := json.Marshal(c)
	return base64.URLEncoding.EncodeToString(b)
}

func decodeCursor(encoded string) (Cursor, error) {
	var c Cursor
	b, err := base64.URLEncoding.DecodeString(encoded)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	return c, nil
}

const (
	defaultPresignExpiry = 15 * time.Minute
	photoURLExpiry       = 15 * time.Minute
	maxPhotosPerListing  = 10
	listingStatusActive  = "active"
	listingStatusRemoved = "removed"
	maxPhotoBytes        = 15 * 1024 * 1024
)

var allowedContentTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

func (s *Service) ReservePhotoUpload(ctx context.Context, sellerID, listingID int64, contentType string) (*ReservePhotoResponse, error) {
	listing, err := s.repo.GetListingOwnership(ctx, listingID)
	if err != nil {
		return nil, err
	}

	if listing.Status == listingStatusRemoved {
		return nil, ErrNotFound
	}

	if listing.Status != listingStatusActive {
		return nil, ErrListingNotActive
	}

	if listing.SellerID != sellerID {
		return nil, ErrForbidden
	}

	count, err := s.repo.CountPhotos(ctx, listingID)
	if err != nil {
		return nil, err
	}
	if count >= maxPhotosPerListing {
		return nil, ErrPhotoLimitReached
	}

	originalKey := fmt.Sprintf("listings/%d/%s/original", listingID, uuid.NewString())
	uploadURL, err := s.storage.PresignPut(ctx, originalKey, contentType, defaultPresignExpiry)
	if err != nil {
		return nil, err
	}

	photo, err := s.repo.CreatePendingPhoto(ctx, listingID, originalKey)
	if err != nil {
		return nil, err
	}

	return &ReservePhotoResponse{
		PhotoID:   photo.ID,
		UploadURL: uploadURL,
		Method:    "PUT",
		ExpiresIn: int(defaultPresignExpiry.Seconds()),
	}, nil
}

func (s *Service) CompletePhotoUpload(ctx context.Context, sellerID, listingID, photoID int64) error {
	// 1. Check photo ownership
	photo, err := s.repo.GetPhotoWithOwnership(ctx, listingID, photoID)
	if err != nil {
		return err
	}

	if photo.ListingStatus == listingStatusRemoved {
		return ErrListingNotFound
	}

	if photo.SellerID != sellerID {
		return ErrForbidden
	}

	// Idempotency: already queued or finished
	if photo.Status == PhotoStatusProcessing || photo.Status == PhotoStatusReady {
		return nil
	}

	// Conflict: already failed
	if photo.Status == PhotoStatusFailed {
		return ErrPhotoFailed
	}

	// Verify object in S3 outside any DB transaction
	meta, err := s.storage.HeadObject(ctx, photo.OriginalKey)
	if err != nil {
		return err
	}

	if meta.ContentLength <= 0 || meta.ContentLength > maxPhotoBytes {
		_ = s.storage.DeleteObject(ctx, photo.OriginalKey)
		return fmt.Errorf("%w: file size must be between 1 byte and 15 MB", ErrInvalidUpload)
	}

	if !allowedContentTypes[meta.ContentType] {
		_ = s.storage.DeleteObject(ctx, photo.OriginalKey)
		return fmt.Errorf("%w: unsupported content type %q", ErrInvalidUpload, meta.ContentType)
	}

	// Atomic DB transition (pending -> processing) + River job insert
	if err := s.repo.MarkProcessingAndEnqueue(ctx, s.riverClient, photo.PhotoID); err != nil {
		if errors.Is(err, ErrInvalidTransition) {
			// A concurrent request won the race and moved it out of pending
			return nil
		}
		return fmt.Errorf("enqueue photo processing: %w", err)
	}

	return nil
}

func (s *Service) DeletePhoto(ctx context.Context, sellerID, listingID, photoID int64) error {
	photo, err := s.repo.GetPhotoWithOwnership(ctx, listingID, photoID)
	if err != nil {
		return err
	}

	if photo.ListingStatus == listingStatusRemoved {
		return ErrNotFound
	}

	if photo.SellerID != sellerID {
		return ErrForbidden
	}

	if err := s.repo.DeletePhoto(ctx, listingID, photoID); err != nil {
		return err
	}

	if err := s.storage.DeleteObject(ctx, photo.OriginalKey); err != nil {
		log.Printf("delete photo %d original object: %v", photo.PhotoID, err) //nolint:gosec // best-effort cleanup log
	}
	if photo.DisplayKey != nil {
		if err := s.storage.DeleteObject(ctx, *photo.DisplayKey); err != nil {
			log.Printf("delete photo %d display object: %v", photo.PhotoID, err) //nolint:gosec // best-effort cleanup log
		}
	}

	return nil
}

func (s *Service) ListReadyPhotos(ctx context.Context, listingID int64) ([]PhotoResponse, error) {
	photos, err := s.repo.ListReadyPhotos(ctx, listingID)
	if err != nil {
		return nil, err
	}

	out := make([]PhotoResponse, 0, len(photos))
	for _, photo := range photos {
		if photo.DisplayKey == nil {
			continue
		}

		url, err := s.storage.PresignGet(ctx, *photo.DisplayKey, photoURLExpiry)
		if err != nil {
			return nil, err
		}

		resp := PhotoResponse{ID: photo.ID, URL: url}
		if photo.Width != nil {
			resp.Width = *photo.Width
		}
		if photo.Height != nil {
			resp.Height = *photo.Height
		}

		out = append(out, resp)
	}

	return out, nil
}
