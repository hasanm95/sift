.PHONY: run build fmt vet test lint migrate up down

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

fmt:
	gofmt -w ./cmd ./internal

vet:
	go vet ./...

test:
	go test ./...

lint:
	golangci-lint run

migrate:
	docker compose run --rm migrate

up:
	docker compose up --build

down:
	docker compose down