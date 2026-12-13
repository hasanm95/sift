-include .env
export

.PHONY: run run-worker build fmt vet test lint migrate seed up down

run:
	go run ./cmd/api

run-worker:
	DATABASE_URL=postgres://$(DB_USER):$(DB_PASSWORD)@localhost:5433/$(DB_NAME) \
	S3_ENDPOINT=http://localhost:9000 \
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
	DATABASE_URL=postgres://$(DB_USER):$(DB_PASSWORD)@localhost:5433/$(DB_NAME) \
	go run ./cmd/seed $(if $(BULK),-bulk $(BULK),)

up:
	docker compose up --build

down:
	docker compose down
