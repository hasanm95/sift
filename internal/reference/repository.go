package reference

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrDuplicate = errors.New("already exists")

type Repository struct {
	pool        *pgxpool.Pool
	listQuery   string
	createQuery string
}

func NewCategoryRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		pool:        pool,
		listQuery:   `SELECT id, name, created_at, updated_at FROM categories ORDER BY name`,
		createQuery: `INSERT INTO categories (name) VALUES ($1) RETURNING id, name, created_at, updated_at`,
	}
}

func NewLocationRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		pool:        pool,
		listQuery:   `SELECT id, name, created_at, updated_at FROM locations ORDER BY name`,
		createQuery: `INSERT INTO locations (name) VALUES ($1) RETURNING id, name, created_at, updated_at`,
	}
}

func (r *Repository) List(ctx context.Context) ([]Item, error) {
	rows, err := r.pool.Query(ctx, r.listQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Item, 0)
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ID, &item.Name, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func (r *Repository) Create(ctx context.Context, name string) (*Item, error) {
	var item Item
	err := r.pool.QueryRow(ctx, r.createQuery, name).Scan(&item.ID, &item.Name, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDuplicate
		}
		return nil, err
	}

	return &item, nil
}
