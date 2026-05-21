.PHONY: dev test test-int build migrate seed lint tidy db-up db-down

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

dev: db-up
	go run ./cmd/server

test:
	go test -race -count=1 ./...

test-int:
	go test -tags=integration -race -count=1 ./...

build:
	cd web && npm ci && npm run build
	go build -o bin/server ./cmd/server
	go build -o bin/migrate ./cmd/migrate
	go build -o bin/seed ./cmd/seed

migrate:
	go run ./cmd/migrate up

seed:
	go run ./cmd/seed

lint:
	go vet ./...

tidy:
	go mod tidy
