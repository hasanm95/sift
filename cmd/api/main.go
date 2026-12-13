package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/jwtauth/v5"
	"github.com/hasanm95/sift/internal/auth"
	"github.com/hasanm95/sift/internal/config"
	"github.com/hasanm95/sift/internal/database"
	"github.com/hasanm95/sift/internal/health"
	"github.com/hasanm95/sift/internal/listings"
	"github.com/hasanm95/sift/internal/reference"
	"github.com/hasanm95/sift/internal/router"
	"github.com/hasanm95/sift/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

var (
	tokenAuth   *jwtauth.JWTAuth
	s3Store     *storage.S3Storage
	riverClient *river.Client[pgx.Tx]
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Load config
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := database.New(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	// Init toke auth
	tokenAuth = jwtauth.New("HS256", []byte(cfg.SecretKey), nil)

	// Auth
	authRepo := auth.NewAuthRepository(pool)
	authSvc := auth.NewAuthService(authRepo, tokenAuth)
	authHandler := auth.NewAuthHandler(authSvc)

	// Reference data
	categoryHandler := reference.NewHandler(reference.NewService(reference.NewCategoryRepository(pool)))
	locationHandler := reference.NewHandler(reference.NewService(reference.NewLocationRepository(pool)))

	// S3 storage
	if s3Store, err = storage.NewS3Storage(ctx, storage.S3Config{
		Region:          cfg.S3Region,
		Bucket:          cfg.S3Bucket,
		Endpoint:        cfg.S3Endpoint,
		PublicEndpoint:  cfg.S3PublicEndpoint,
		AccessKeyID:     cfg.S3AccessKeyID,
		SecretAccessKey: cfg.S3SecretAccessKey,
		UsePathStyle:    cfg.S3UsePathStyle,
	}); err != nil {
		return fmt.Errorf("init s3 storage: %w", err)
	}

	// Initialize insert-only River client for enqueueing jobs from the API
	riverClient, err = river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		return fmt.Errorf("init river client: %w", err)
	}

	// Listings
	listingRepo := listings.NewRepository(pool)
	listingSvc := listings.NewService(listingRepo, s3Store, riverClient)
	listingHandler := listings.NewHandler(listingSvc)

	// Health
	healthHandler := health.NewHandler(pool)

	// Init Server with graceful shutdown
	h := &router.Handlers{
		Auth:       authHandler,
		Health:     healthHandler,
		Categories: categoryHandler,
		Locations:  locationHandler,
		Listings:   listingHandler,
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router.NewRouter(h, tokenAuth),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- fmt.Errorf("listen and serve: %w", err)
		}
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	return nil
}
