.PHONY: dev test test-int build migrate seed lint tidy db-up db-down web-embed dev-full e2e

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

# Build React and copy into the Go embed dir so `go run ./cmd/server` serves it.
# Mirror what the Dockerfile does (see Dockerfile stage 2). Required before E2E
# since Playwright targets http://localhost:8080 (the Go server), not vite dev.
web-embed:
	cd web && npm run build
	rm -rf internal/platform/httpserver/webdist
	cp -r web/dist internal/platform/httpserver/webdist

# Full dev cycle for E2E: build frontend, embed, then run the server.
# Use this when E2E tests need to run against an actual built bundle.
dev-full: db-up web-embed
	go run ./cmd/server

# Run Playwright E2E. Assumes server is already running with embedded frontend
# (use `make web-embed` + `make dev` first, or `make dev-full`).
e2e:
	cd web && npm run test:e2e

.PHONY: collab-build collab-up collab-down dev-collab

collab-build:
	docker compose build collab

collab-up: db-up
	docker compose up -d collab

collab-down:
	docker compose stop collab

# Like `dev` but also brings up the collab service so editor pages can connect.
dev-collab: db-up collab-up
	go run ./cmd/server
