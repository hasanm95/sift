.PHONY: run run-worker build fmt vet test lint migrate seed up down

run:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

build:
	go build -o bin/api ./cmd/api

fmt:
	golangci-lint fmt

vet:
	go vet ./...

test:
	go test -race ./...

lint:
	golangci-lint run ./...

migrate:
	docker compose run --rm migrate

seed:
	go run ./cmd/seed

up:
	docker compose up --build

down:
	docker compose down
