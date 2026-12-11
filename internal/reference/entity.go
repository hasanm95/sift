package reference

import "time"

type Item struct {
	ID        int64
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}
