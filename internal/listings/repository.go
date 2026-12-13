package listings

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hasanm95/sift/internal/queue"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

var (
	ErrNotFound          = errors.New("listing not found")
	ErrInvalidCategory   = errors.New("invalid category")
	ErrInvalidLocation   = errors.New("invalid location")
	ErrForbidden         = errors.New("forbidden")
	ErrPhotoLimitReached = errors.New("photo limit reached")
	ErrListingNotActive  = errors.New("listing is not active")
	ErrPhotoNotFound     = errors.New("photo not found")
	ErrListingNotFound   = errors.New("listing not found")
	ErrPhotoFailed       = errors.New("photo upload failed")
	ErrInvalidUpload     = errors.New("invalid upload")
	ErrInvalidTransition = errors.New("photo is not in pending state")
)

type UpdateFields struct {
	Title    *string
	Details  *string
	Price    *int64
	Type     *string
	Location *string
}

type Repository struct {
	pool *pgxpool.Pool
}

type RepositoryInterface interface {
	Create(ctx context.Context, l *Listing) error
	GetByID(ctx context.Context, id int64) (*Listing, error)
	Update(ctx context.Context, sellerID, id int64, f UpdateFields) (*Listing, error)
	MarkSold(ctx context.Context, sellerID, id int64) (*Listing, error)
	Remove(ctx context.Context, sellerID, id int64) error
	Search(ctx context.Context, f SearchFilter) ([]SearchItem, error)
	GetListingOwnership(ctx context.Context, listingID int64) (*ListingOwnership, error)
	CountPhotos(ctx context.Context, listingID int64) (int, error)
	CreatePendingPhoto(ctx context.Context, listingID int64, originalKey string) (*ListingPhoto, error)
	GetPhotoWithOwnership(ctx context.Context, listingID, photoID int64) (*PhotoWithOwnership, error)
	MarkProcessingAndEnqueue(ctx context.Context, riverClient *river.Client[pgx.Tx], photoID int64) error
	GetPhotoByID(ctx context.Context, photoID int64) (*ListingPhoto, error)
	MarkPhotoFailed(ctx context.Context, photoID int64) error
	MarkPhotoReady(ctx context.Context, photoID int64, displayKey string, width, height, size int32) error
	ListStalePendingPhotos(ctx context.Context, olderThan time.Duration) ([]ListingPhoto, error)
	ListReadyPhotos(ctx context.Context, listingID int64) ([]ListingPhoto, error)
	DeletePhoto(ctx context.Context, listingID, photoID int64) error
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, l *Listing) error {
	const query = `INSERT INTO listings (seller_id, title, details, price, type, location)
	VALUES ($1, $2, $3, $4, $5, $6)
	RETURNING id, seller_id, title, details, price, type, location, status, created_at, updated_at`

	err := r.pool.QueryRow(ctx, query, l.SellerID, l.Title, l.Details, l.Price, l.Type, l.Location).Scan(
		&l.ID,
		&l.SellerID,
		&l.Title,
		&l.Details,
		&l.Price,
		&l.Type,
		&l.Location,
		&l.Status,
		&l.CreatedAt,
		&l.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			switch pgErr.ConstraintName {
			case "listings_type_fkey":
				return ErrInvalidCategory
			case "listings_location_fkey":
				return ErrInvalidLocation
			}
		}
		return err
	}

	return nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*Listing, error) {
	const query = `SELECT id, seller_id, title, details, price, type, location, status, created_at, updated_at
	FROM listings
	WHERE id = $1 AND status <> 'removed'`

	var l Listing
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&l.ID,
		&l.SellerID,
		&l.Title,
		&l.Details,
		&l.Price,
		&l.Type,
		&l.Location,
		&l.Status,
		&l.CreatedAt,
		&l.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &l, nil
}

func (r *Repository) Update(ctx context.Context, sellerID, id int64, f UpdateFields) (*Listing, error) {
	const query = `UPDATE listings 
		SET title = COALESCE($3, title),
		details = COALESCE($4, details),
		price = COALESCE($5, price),
		type = COALESCE($6, type),
		location = COALESCE($7, location),
		updated_at = now()
	WHERE id = $1 AND seller_id = $2 AND status = 'active'	
	RETURNING id, seller_id, title, details, price, type, location, status, created_at, updated_at`

	var l Listing
	err := r.pool.QueryRow(ctx, query, id, sellerID, f.Title, f.Details, f.Price, f.Type, f.Location).Scan(
		&l.ID,
		&l.SellerID,
		&l.Title,
		&l.Details,
		&l.Price,
		&l.Type,
		&l.Location,
		&l.Status,
		&l.CreatedAt,
		&l.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			switch pgErr.ConstraintName {
			case "listings_type_fkey":
				return nil, ErrInvalidCategory
			case "listings_location_fkey":
				return nil, ErrInvalidLocation
			}
		}

		return nil, err
	}

	return &l, nil
}

func (r *Repository) MarkSold(ctx context.Context, sellerID, id int64) (*Listing, error) {
	const query = `UPDATE listings
		SET status = 'sold', updated_at = now()
	WHERE id = $1 AND seller_id = $2 AND status <> 'removed'
	RETURNING id, seller_id, title, details, price, type, location, status, created_at, updated_at`

	var l Listing
	err := r.pool.QueryRow(ctx, query, id, sellerID).Scan(
		&l.ID,
		&l.SellerID,
		&l.Title,
		&l.Details,
		&l.Price,
		&l.Type,
		&l.Location,
		&l.Status,
		&l.CreatedAt,
		&l.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &l, nil
}

func (r *Repository) Remove(ctx context.Context, sellerID, id int64) error {
	const query = `UPDATE listings
		SET status = 'removed', updated_at = now()
	WHERE id = $1 AND seller_id = $2 AND status <> 'removed'
	RETURNING id`

	var removedID int64
	err := r.pool.QueryRow(ctx, query, id, sellerID).Scan(&removedID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	return nil
}

func (r *Repository) Search(ctx context.Context, f SearchFilter) ([]SearchItem, error) {
	var conditions []string
	args := pgx.NamedArgs{
		"limit": f.Limit,
	}

	conditions = append(conditions, "status = @status")
	args["status"] = "active"

	hasSearch := f.Query != ""
	rankExpr := "0::real"

	if hasSearch {
		// Combine full-text rank (weighted higher) + trigram word similarity for typos
		rankExpr = `(
			ts_rank_cd(search_vector, websearch_to_tsquery('english', @query)) * 2.0 +
			word_similarity(@query, title)
		)::real`

		// Full-text match OR fuzzy word-similarity match. "%>" uses
		// pg_trgm.word_similarity_threshold and is backed by the GiST trigram index.
		conditions = append(conditions, `(
			search_vector @@ websearch_to_tsquery('english', @query)
			OR title %> @query
		)`)
		args["query"] = f.Query
	}

	if f.Cursor != nil {
		if hasSearch && f.Cursor.Rank != nil {
			conditions = append(conditions, fmt.Sprintf(
				"(%s, created_at, id) < (@cursor_rank, @cursor_created_at, @cursor_id)",
				rankExpr,
			))
			args["cursor_rank"] = *f.Cursor.Rank
		} else {
			conditions = append(conditions, "(created_at, id) < (@cursor_created_at, @cursor_id)")
		}

		args["cursor_created_at"] = f.Cursor.CreatedAt
		args["cursor_id"] = f.Cursor.ID
	}

	if f.Type != "" {
		conditions = append(conditions, "type = @type")
		args["type"] = f.Type
	}

	if f.Location != "" {
		conditions = append(conditions, "location = @location")
		args["location"] = f.Location
	}

	if f.MinPrice != nil {
		conditions = append(conditions, "price >= @min_price")
		args["min_price"] = f.MinPrice
	}

	if f.MaxPrice != nil {
		conditions = append(conditions, "price <= @max_price")
		args["max_price"] = f.MaxPrice
	}

	query := fmt.Sprintf("SELECT id, title, details, price, type, location, created_at, %s AS rank FROM listings", rankExpr)

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	if hasSearch {
		query += " ORDER BY rank DESC, created_at DESC, id DESC LIMIT @limit"
	} else {
		query += " ORDER BY created_at DESC, id DESC LIMIT @limit"
	}

	rows, err := r.pool.Query(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("querying items: %w", err)
	}
	defer rows.Close()

	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[SearchItem])

	if err != nil {
		return nil, fmt.Errorf("scanning items: %w", err)
	}

	return items, nil
}

func (r *Repository) GetListingOwnership(ctx context.Context, listingID int64) (*ListingOwnership, error) {
	const query = `
		SELECT seller_id, status
		FROM listings
		WHERE id = $1
	`
	var info ListingOwnership
	err := r.pool.QueryRow(ctx, query, listingID).Scan(&info.SellerID, &info.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get listing ownership: %w", err)
	}

	return &info, nil
}

func (r *Repository) CountPhotos(ctx context.Context, listingID int64) (int, error) {
	const query = `SELECT count(*) FROM listing_photos WHERE listing_id = $1 AND status <> 'failed'`

	var count int
	if err := r.pool.QueryRow(ctx, query, listingID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count photos: %w", err)
	}

	return count, nil
}

func (r *Repository) CreatePendingPhoto(ctx context.Context, listingID int64, originalKey string) (*ListingPhoto, error) {
	const query = `
		INSERT INTO listing_photos (listing_id, status, original_key)
		VALUES ($1, $2, $3)
		RETURNING id, listing_id, status, original_key, created_at, updated_at
	`

	var photo ListingPhoto
	err := r.pool.QueryRow(
		ctx,
		query,
		listingID,
		PhotoStatusPending,
		originalKey,
	).Scan(
		&photo.ID,
		&photo.ListingID,
		&photo.Status,
		&photo.OriginalKey,
		&photo.CreatedAt,
		&photo.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create pending photo: %w", err)
	}

	return &photo, nil
}

func (r *Repository) GetPhotoWithOwnership(ctx context.Context, listingID, photoID int64) (*PhotoWithOwnership, error) {
	query := `
		SELECT 
			lp.id,
			lp.listing_id,
			lp.status,
			lp.original_key,
			lp.display_key,
			l.seller_id,
			l.status
		FROM listing_photos lp
		LEFT JOIN listings l ON l.id = lp.listing_id
		WHERE lp.id = $1 AND lp.listing_id = $2
	`

	var res PhotoWithOwnership
	err := r.pool.QueryRow(ctx, query, photoID, listingID).Scan(
		&res.PhotoID,
		&res.ListingID,
		&res.Status,
		&res.OriginalKey,
		&res.DisplayKey,
		&res.SellerID,
		&res.ListingStatus,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPhotoNotFound
		}
		return nil, fmt.Errorf("get photo with ownership: %w", err)
	}

	return &res, nil
}

func (r *Repository) MarkProcessingAndEnqueue(ctx context.Context, riverClient *river.Client[pgx.Tx], photoID int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const updateQuery = `
		UPDATE listing_photos
		SET status = $1, updated_at = now()
		WHERE id = $2 AND status = $3
	`
	tag, err := tx.Exec(ctx, updateQuery, PhotoStatusProcessing, photoID, PhotoStatusPending)
	if err != nil {
		return fmt.Errorf("update photo to processing: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidTransition
	}

	_, err = riverClient.InsertTx(ctx, tx, queue.ProcessPhotoArgs{
		PhotoID: photoID,
	}, &river.InsertOpts{MaxAttempts: 5})

	if err != nil {
		return fmt.Errorf("insert river job: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}

	return nil
}

func (r *Repository) GetPhotoByID(ctx context.Context, photoID int64) (*ListingPhoto, error) {
	const query = `SELECT id, listing_id, status, original_key FROM listing_photos WHERE id = $1`

	var photo ListingPhoto
	err := r.pool.QueryRow(ctx, query, photoID).Scan(
		&photo.ID,
		&photo.ListingID,
		&photo.Status,
		&photo.OriginalKey,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPhotoNotFound
		}
		return nil, fmt.Errorf("get photo: %w", err)
	}

	return &photo, nil
}

func (r *Repository) MarkPhotoFailed(ctx context.Context, photoID int64) error {
	const query = `UPDATE listing_photos SET status = 'failed', updated_at = now() WHERE id = $1`

	if _, err := r.pool.Exec(ctx, query, photoID); err != nil {
		return fmt.Errorf("mark photo failed: %w", err)
	}

	return nil
}

func (r *Repository) MarkPhotoReady(ctx context.Context, photoID int64, displayKey string, width, height, size int32) error {
	const query = `
		UPDATE listing_photos
		SET status = 'ready', display_key = $2, width = $3, height = $4, bytes = $5, updated_at = now()
		WHERE id = $1
	`

	tag, err := r.pool.Exec(ctx, query, photoID, displayKey, width, height, size)
	if err != nil {
		return fmt.Errorf("mark photo ready: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPhotoNotFound
	}

	return nil
}

func (r *Repository) ListStalePendingPhotos(ctx context.Context, olderThan time.Duration) ([]ListingPhoto, error) {
	const query = `
		SELECT id, listing_id, status, original_key
		FROM listing_photos
		WHERE status = 'pending' AND created_at < now() - make_interval(secs => $1)
		ORDER BY id
		LIMIT 100
	`

	rows, err := r.pool.Query(ctx, query, int64(olderThan.Seconds()))
	if err != nil {
		return nil, fmt.Errorf("list stale photos: %w", err)
	}
	defer rows.Close()

	photos := make([]ListingPhoto, 0)
	for rows.Next() {
		var photo ListingPhoto
		if err := rows.Scan(&photo.ID, &photo.ListingID, &photo.Status, &photo.OriginalKey); err != nil {
			return nil, fmt.Errorf("scan stale photo: %w", err)
		}
		photos = append(photos, photo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stale photos: %w", err)
	}

	return photos, nil
}

func (r *Repository) DeletePhoto(ctx context.Context, listingID, photoID int64) error {
	const query = `DELETE FROM listing_photos WHERE id = $1 AND listing_id = $2`

	tag, err := r.pool.Exec(ctx, query, photoID, listingID)
	if err != nil {
		return fmt.Errorf("delete photo: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPhotoNotFound
	}

	return nil
}

func (r *Repository) ListReadyPhotos(ctx context.Context, listingID int64) ([]ListingPhoto, error) {
	const query = `
		SELECT id, listing_id, status, original_key, display_key, width, height
		FROM listing_photos
		WHERE listing_id = $1 AND status = 'ready'
		ORDER BY id
	`

	rows, err := r.pool.Query(ctx, query, listingID)
	if err != nil {
		return nil, fmt.Errorf("list ready photos: %w", err)
	}
	defer rows.Close()

	photos := make([]ListingPhoto, 0)
	for rows.Next() {
		var photo ListingPhoto
		if err := rows.Scan(
			&photo.ID,
			&photo.ListingID,
			&photo.Status,
			&photo.OriginalKey,
			&photo.DisplayKey,
			&photo.Width,
			&photo.Height,
		); err != nil {
			return nil, fmt.Errorf("scan ready photo: %w", err)
		}
		photos = append(photos, photo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ready photos: %w", err)
	}

	return photos, nil
}
