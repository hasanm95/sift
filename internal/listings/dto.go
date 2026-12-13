package listings

import "time"

type CreateRequest struct {
	Title    string `json:"title" validate:"required,min=1,max=200"`
	Details  string `json:"details" validate:"max=5000"`
	Price    int64  `json:"price" validate:"required,gt=0"`
	Type     string `json:"type" validate:"required,max=100"`
	Location string `json:"location" validate:"required,max=100"`
}

type UpdateRequest struct {
	Title    *string `json:"title" validate:"omitempty,min=1,max=200"`
	Details  *string `json:"details" validate:"omitempty,max=5000"`
	Price    *int64  `json:"price" validate:"omitempty,gt=0"`
	Type     *string `json:"type" validate:"omitempty,max=100"`
	Location *string `json:"location" validate:"omitempty,max=100"`
}

type Response struct {
	ID        int64     `json:"id"`
	SellerID  int64     `json:"seller_id"`
	Title     string    `json:"title"`
	Details   string    `json:"details"`
	Price     int64     `json:"price"`
	Type      string    `json:"type"`
	Location  string    `json:"location"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (l *Listing) ToResponse() Response {
	return Response{
		ID:        l.ID,
		SellerID:  l.SellerID,
		Title:     l.Title,
		Details:   l.Details,
		Price:     l.Price,
		Type:      l.Type,
		Location:  l.Location,
		Status:    l.Status,
		CreatedAt: l.CreatedAt,
		UpdatedAt: l.UpdatedAt,
	}
}

type PhotoResponse struct {
	ID     int64  `json:"id"`
	URL    string `json:"url"`
	Width  int32  `json:"width"`
	Height int32  `json:"height"`
}

type DetailResponse struct {
	Response
	Photos []PhotoResponse `json:"photos"`
}

func (l *Listing) ToDetailResponse(photos []PhotoResponse) DetailResponse {
	return DetailResponse{
		Response: l.ToResponse(),
		Photos:   photos,
	}
}

type SearchFilter struct {
	Query     string `validate:"omitempty,max=100"`
	MinPrice  *int64 `validate:"omitempty,gte=0"`
	MaxPrice  *int64 `validate:"omitempty,gte=0"`
	Type      string `validate:"omitempty,max=50"`
	Location  string `validate:"omitempty,max=50"`
	Limit     int    `validate:"gte=1,lte=100"`
	Cursor    *Cursor
	RawCursor string `validate:"omitempty,base64url"`
}

type Cursor struct {
	Rank      *float32  `json:"rank,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	ID        int64     `json:"id"`
}

type SearchItem struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Details   string    `json:"details"`
	Price     int64     `json:"price"`
	Type      string    `json:"type"`
	Location  string    `json:"location"`
	CreatedAt time.Time `json:"created_at"`
	Rank      float32   `json:"-"`
}

type SearchResult struct {
	Items      []SearchItem `json:"data"`
	NextCursor string       `json:"next_cursor,omitempty"`
	HasMore    bool         `json:"has_more"`
}

type ReservePhotoRequest struct {
	ContentType string `json:"content_type" validate:"required,oneof=image/jpeg image/png image/webp"`
}

type ReservePhotoResponse struct {
	PhotoID   int64  `json:"photo_id"`
	UploadURL string `json:"upload_url"`
	Method    string `json:"method"`
	ExpiresIn int    `json:"expires_in"`
}
