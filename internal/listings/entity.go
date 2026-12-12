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