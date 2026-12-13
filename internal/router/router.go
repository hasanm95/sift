package router

import (
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/jwtauth/v5"
	"github.com/hasanm95/sift/internal/auth"
	"github.com/hasanm95/sift/internal/health"
	"github.com/hasanm95/sift/internal/listings"
	"github.com/hasanm95/sift/internal/reference"
)

type Handlers struct {
	Auth       *auth.AuthHandler
	Health     *health.Handler
	Categories *reference.Handler
	Locations  *reference.Handler
	Listings   *listings.Handler
}

func NewRouter(h *Handlers, tokenAuth *jwtauth.JWTAuth) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Timeout(60 * time.Second))

	// Public Routes
	r.Group(func(r chi.Router) {
		// Health Check
		r.Get("/health", h.Health.Check)

		// Auth
		r.Post("/signup", h.Auth.Signup)
		r.Post("/login", h.Auth.Login)

		// Reference data
		r.Get("/categories", h.Categories.List)
		r.Get("/locations", h.Locations.List)

		// Buyer Routes
		r.Get("/listings/{id}", h.Listings.Get)
		r.Get("/search", h.Listings.Search)
	})

	// Authenticated Routes
	r.Group(func(r chi.Router) {
		r.Use(jwtauth.Verifier(tokenAuth))
		r.Use(jwtauth.Authenticator(tokenAuth))

		// Reference
		r.Post("/categories", h.Categories.Create)
		r.Post("/locations", h.Locations.Create)

		// Listings
		r.Post("/listings", h.Listings.Create)
		r.Patch("/listings/{id}", h.Listings.Update)
		r.Post("/listings/{id}/sold", h.Listings.MarkSold)
		r.Delete("/listings/{id}", h.Listings.Remove)
		r.Post("/listings/{id}/photos", h.Listings.ReserveUpload)
		r.Post("/listings/{id}/photos/{photoId}/complete", h.Listings.CompleteUpload)
		r.Delete("/listings/{id}/photos/{photoId}", h.Listings.DeletePhoto)
	})

	return r
}
