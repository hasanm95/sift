package listings

import "time"

type Listing struct {
	ID        int64
	SellerID  int64
	Title     string
	Details   string
	Price     int64
	Type      string
	Location  string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ListingOwnership struct {
	SellerID int64
	Status   string
}

type PhotoStatus string

const (
	PhotoStatusPending    PhotoStatus = "pending"
	PhotoStatusProcessing PhotoStatus = "processing"
	PhotoStatusReady      PhotoStatus = "ready"
	PhotoStatusFailed     PhotoStatus = "failed"
)

type ListingPhoto struct {
	ID          int64
	ListingID   int64
	Status      PhotoStatus
	OriginalKey string
	DisplayKey  *string
	Width       *int32
	Height      *int32
	Bytes       *int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type PhotoWithOwnership struct {
	PhotoID       int64
	ListingID     int64
	Status        PhotoStatus
	OriginalKey   string
	DisplayKey    *string
	SellerID      int64
	ListingStatus string
}
