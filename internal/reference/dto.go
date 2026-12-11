package reference

import "time"

type CreateRequest struct {
	Name string `json:"name" validate:"required,min=1,max=100"`
}

type Response struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (i *Item) ToResponse() Response {
	return Response{
		ID:        i.ID,
		Name:      i.Name,
		CreatedAt: i.CreatedAt,
		UpdatedAt: i.UpdatedAt,
	}
}
