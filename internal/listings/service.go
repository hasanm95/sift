package listings

import "context"

type Service struct {
	repo RepositoryInterface
}

type ServiceInterface interface {
	Create(ctx context.Context, sellerID int64, req CreateRequest) (*Listing, error)
	GetByID(ctx context.Context, id int64) (*Listing, error)
	Update(ctx context.Context, sellerID, id int64, req UpdateRequest) (*Listing, error)
	MarkSold(ctx context.Context, sellerID, id int64) (*Listing, error)
	Remove(ctx context.Context, sellerID, id int64) error
	Search(ctx context.Context, f SearchFilter) (*SearchResult, error)
}

func NewService(repo RepositoryInterface) *Service {
	return &Service{repo: repo}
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

func (s *Service) Search (ctx context.Context, filter SearchFilter) (*SearchResult, error) {
	searchItems, err := s.repo.Search(ctx, filter)

	result := &SearchResult{
		Items: searchItems,
	}

	return result, err
}
