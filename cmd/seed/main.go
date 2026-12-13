package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/hasanm95/sift/internal/database"
	"github.com/hasanm95/sift/internal/reference"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var (
	categories = []string{
		"vehicles",
		"electronics",
		"furniture",
		"clothing",
		"sports",
		"books",
		"home-garden",
		"other",
	}
	locations = []string{
		"Berlin",
		"Hamburg",
		"Munich",
		"Cologne",
		"Frankfurt",
		"Stuttgart",
	}
)

const (
	demoEmail    = "demo@sift.local"
	demoPassword = "password123"
)

type listingSeed struct {
	title    string
	details  string
	category string
	location string
	price    int64
	status   string
}

var demoListings = []listingSeed{
	{"iPhone 13 Pro 256GB", "Barely used, battery health 94%, comes with box and charger.", "electronics", "Berlin", 65000, "active"},
	{"MacBook Air M2", "8GB RAM, 256GB SSD. Small scratch on the lid, works perfectly.", "electronics", "Munich", 89000, "active"},
	{"Sony WH-1000XM4 headphones", "Noise cancelling, great condition, original case included.", "electronics", "Berlin", 18000, "active"},
	{"Samsung 55 inch 4K TV", "Two years old, no dead pixels, wall mount included.", "electronics", "Hamburg", 32000, "active"},
	{"Nintendo Switch OLED", "White model with two games and a travel case.", "electronics", "Cologne", 25000, "sold"},
	{"Dell XPS 13 laptop", "16GB RAM, 512GB SSD, light and fast for work.", "electronics", "Frankfurt", 72000, "active"},
	{"Vintage leather sofa", "Three seater, brown leather, some patina but very comfortable.", "furniture", "Berlin", 40000, "active"},
	{"IKEA MALM bed frame", "Queen size with two under-bed storage drawers.", "furniture", "Munich", 15000, "active"},
	{"Solid oak dining table", "Seats six, minor marks on the surface.", "furniture", "Stuttgart", 22000, "active"},
	{"Ergonomic office chair", "Adjustable lumbar support and armrests, barely used.", "furniture", "Hamburg", 9000, "active"},
	{"Standing desk", "Electric height adjustment, 140x70cm top.", "furniture", "Cologne", 28000, "removed"},
	{"Trek mountain bike", "21 gears, disc brakes, recently serviced.", "sports", "Munich", 48000, "active"},
	{"Wilson tennis racket", "Lightweight, comes with a fresh grip and cover.", "sports", "Berlin", 6000, "active"},
	{"NordicTrack treadmill", "Folds flat, motor runs quiet, 2 years old.", "sports", "Frankfurt", 55000, "active"},
	{"Adidas running shoes", "Size 43, worn twice, box included.", "sports", "Hamburg", 4500, "active"},
	{"Yoga mat and blocks set", "Non-slip mat, two foam blocks and a strap.", "sports", "Cologne", 2500, "active"},
	{"Levi's 501 jeans", "Size 32x32, dark wash, unworn with tags.", "clothing", "Berlin", 3500, "active"},
	{"North Face winter jacket", "Size L, waterproof, warm enough for alpine trips.", "clothing", "Munich", 11000, "active"},
	{"Wool winter coat", "Size M, grey, classic cut, dry cleaned.", "clothing", "Frankfurt", 8000, "sold"},
	{"Ray-Ban Wayfarer sunglasses", "Original lenses, light wear on the frame.", "clothing", "Hamburg", 7000, "active"},
	{"E-bike city commuter", "500W motor, range around 60km, includes charger.", "vehicles", "Berlin", 120000, "active"},
	{"VW Golf 2015 diesel", "140k km, full service history, new winter tyres.", "vehicles", "Stuttgart", 850000, "active"},
	{"Honda CB125R motorcycle", "14k km, excellent condition, two keys.", "vehicles", "Cologne", 280000, "active"},
	{"Kids scooter", "Foldable, adjustable handlebar, ages 5-10.", "vehicles", "Munich", 3500, "active"},
	{"The Go Programming Language book", "Like new, hardcover, no notes inside.", "books", "Berlin", 3000, "active"},
	{"Clean Code by Robert Martin", "Paperback, some highlighting in chapter 3.", "books", "Hamburg", 1500, "active"},
	{"Cookbook collection", "Five hardcover cookbooks, Italian and French cuisine.", "books", "Frankfurt", 4000, "active"},
	{"Garden hose reel", "20m hose, wall mounted bracket included.", "home-garden", "Stuttgart", 2000, "active"},
	{"Weber gas grill", "Two burners, cover and tools included.", "home-garden", "Berlin", 18000, "active"},
	{"Monstera plant", "Large and healthy, about 1.2m tall, pot included.", "home-garden", "Cologne", 4500, "active"},
}

const targetListings = 300

var (
	adjectives = []string{"Vintage", "Modern", "Used", "New", "Refurbished", "Compact", "Large", "Portable", "Premium", "Budget"}
	nouns      = map[string][]string{
		"vehicles":    {"car", "bike", "scooter", "motorcycle"},
		"electronics": {"laptop", "phone", "tablet", "camera", "monitor"},
		"furniture":   {"chair", "table", "sofa", "shelf", "desk"},
		"clothing":    {"jacket", "jeans", "shoes", "coat", "dress"},
		"sports":      {"bicycle", "racket", "treadmill", "dumbbell", "mat"},
		"books":       {"novel", "textbook", "cookbook", "guide", "comic"},
		"home-garden": {"grill", "hose", "plant", "lamp", "vase"},
		"other":       {"misc item", "bundle", "box", "set", "kit"},
	}
)

func main() {
	bulk := flag.Int("bulk", 0, "generate N bulk fake listings for the fake seller")
	flag.Parse()

	if err := run(*bulk); err != nil {
		log.Fatal(err)
	}
}

func run(bulk int) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}

	timeout := 60 * time.Second
	if bulk > 0 {
		timeout = 30 * time.Minute
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	pool, err := database.New(ctx, url, 5)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	if err = seed(ctx, reference.NewCategoryRepository(pool), categories); err != nil {
		return err
	}
	if err = seed(ctx, reference.NewLocationRepository(pool), locations); err != nil {
		return err
	}

	sellerID, err := seedDemoUser(ctx, pool)
	if err != nil {
		return err
	}

	if err := seedListings(ctx, pool, sellerID); err != nil {
		return err
	}

	if bulk > 0 {
		return runBulk(ctx, pool, bulk)
	}

	return nil
}

func seed(ctx context.Context, repo *reference.Repository, names []string) error {
	for _, name := range names {
		if _, err := repo.Create(ctx, name); err != nil && !errors.Is(err, reference.ErrDuplicate) {
			return fmt.Errorf("seed %q: %w", name, err)
		}
	}

	log.Printf("seeded %d names", len(names))
	return nil
}

func seedDemoUser(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(demoPassword), bcrypt.DefaultCost)
	if err != nil {
		return 0, fmt.Errorf("hash demo password: %w", err)
	}

	const query = `INSERT INTO users (email, password_hash)
	VALUES ($1, $2)
	ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
	RETURNING id`

	var id int64
	if err := pool.QueryRow(ctx, query, demoEmail, string(hash)).Scan(&id); err != nil {
		return 0, fmt.Errorf("seed demo user: %w", err)
	}

	log.Printf("demo seller id=%d email=%s password=%s", id, demoEmail, demoPassword)
	return id, nil
}

func seedListings(ctx context.Context, pool *pgxpool.Pool, sellerID int64) error {
	var existing int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM listings WHERE seller_id = $1`, sellerID).Scan(&existing); err != nil {
		return fmt.Errorf("count demo listings: %w", err)
	}
	if existing >= targetListings {
		log.Printf("%d listings already present (target %d), skipping", existing, targetListings)
		return nil
	}

	const query = `INSERT INTO listings (seller_id, title, details, price, type, location, status, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	base := time.Now()
	batch := &pgx.Batch{}

	if existing == 0 {
		for i, l := range demoListings {
			createdAt := base.Add(-time.Duration(i) * time.Minute)
			batch.Queue(query, sellerID, l.title, l.details, l.price, l.category, l.location, l.status, createdAt)
		}
		existing = len(demoListings)
	}

	for i := existing; i < targetListings; i++ {
		category := categories[i%len(categories)]
		location := locations[i%len(locations)]
		nounList := nouns[category]

		title := fmt.Sprintf("%s %s %d", adjectives[i%len(adjectives)], nounList[i%len(nounList)], i)
		details := fmt.Sprintf("Demo listing #%d seeded for pagination testing.", i)
		price := int64((i%400 + 1) * 250)
		status := "active"
		switch {
		case i%23 == 0:
			status = "removed"
		case i%17 == 0:
			status = "sold"
		}
		createdAt := base.Add(-time.Duration(i) * time.Minute)

		batch.Queue(query, sellerID, title, details, price, category, location, status, createdAt)
	}

	results := pool.SendBatch(ctx, batch)
	defer func() { _ = results.Close() }()

	for i := 0; i < batch.Len(); i++ {
		if _, err := results.Exec(); err != nil {
			return fmt.Errorf("seed listing batch: %w", err)
		}
	}

	log.Printf("seeded listings to reach %d (added %d)", targetListings, batch.Len())
	return nil
}
