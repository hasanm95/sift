package router

import (
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/jwtauth/v5"
	"github.com/hasanm95/sift/internal/auth"
	"github.com/hasanm95/sift/internal/reference"
)

type Handlers struct {
	Auth       *auth.AuthHandler
	Categories *reference.Handler
	Locations  *reference.Handler
}

func NewRouter(h *Handlers, tokenAuth *jwtauth.JWTAuth) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Timeout(60 * time.Second))

	// Public Routes
	r.Group(func(r chi.Router) {
		// Health Check
		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			if _, err := w.Write([]byte("OK")); err != nil {
				log.Printf("write response: %v", err)
			}
		})

		// Auth
		r.Post("/signup", h.Auth.Signup)
		r.Post("/login", h.Auth.Login)

		// Reference data
		r.Get("/categories", h.Categories.List)
		r.Get("/locations", h.Locations.List)
	})

	// Authenticated Routes
	r.Group(func(r chi.Router) {
		r.Use(jwtauth.Verifier(tokenAuth))
		r.Use(jwtauth.Authenticator(tokenAuth))

		r.Post("/categories", h.Categories.Create)
		r.Post("/locations", h.Locations.Create)
	})

	return r
}
