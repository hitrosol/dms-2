# Platform Core MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a single-binary modular monolith platform foundation in Go + React + Postgres that future domain modules (DMS, HRIS, ERP) can plug into. Phase 1 = infrastructure only (auth, RBAC, person, user, group, permission, module registry, menu, settings, audit, frontend shell).

**Architecture:** Compile-time modular monolith. Each module implements a `Module` interface and registers itself via blank import. A `modulekit` orchestrator resolves dependencies, runs per-module SQL migrations, and mounts HTTP routes. Identity is split: `core_persons` (any human/entity) vs `core_users` (login). RBAC uses string-coded permissions registered by modules + a group DAG with transitive implication. Sessions are server-side (Postgres-backed, opaque random 32-byte ID), delivered via HttpOnly cookie.

**Tech Stack:**
- Backend: Go 1.22+, chi, pgx v5, sqlc, slog, bcrypt, go-playground/validator
- Database: PostgreSQL 16, monthly partitioned audit log, `citext` for case-insensitive email
- Frontend: React 18 + TypeScript, Vite, TanStack Query, react-hook-form + zod, shadcn/ui + Tailwind
- Testing: Go `testing` + testify, testcontainers-go for integration, Playwright for E2E
- Deployment: Single Go binary with embedded React build, Docker

**Reference spec:** `docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md`

---

## Task ordering rationale

Tasks are ordered bottom-up: platform primitives first (config/log/db/crypto), then `modulekit` (registry + migration), then the `core` module's tables, then identity (person/user), then auth/session, then RBAC, then the cross-cutting concerns (menu/settings/audit), then frontend, then deployment/CI.

---

## Pre-flight: Repository Setup

### Task 1: Initialize git repo and base layout

**Files:**
- Create: `D:\DMS-2\.gitignore`
- Create: `D:\DMS-2\README.md`
- Create: `D:\DMS-2\go.mod`

- [ ] **Step 1: Initialize git repository**

Run (PowerShell):
```powershell
cd D:\DMS-2 ; git init -b main
```
Expected: `Initialized empty Git repository in D:/DMS-2/.git/`

- [ ] **Step 2: Create `.gitignore`**

Write to `.gitignore`:
```
# Go
/bin/
/dist/
*.test
*.out
coverage.*
vendor/

# Node
/web/node_modules/
/web/dist/
/web/.vite/
npm-debug.log*
yarn-debug.log*
.env
.env.local

# IDE / OS
.idea/
.vscode/
.DS_Store
Thumbs.db

# Superpowers session data (mockups, brainstorm state)
/.superpowers/

# Local dev
*.db
/tmp/
```

- [ ] **Step 3: Create `README.md`**

Write to `README.md`:
```markdown
# DMS-2 Platform

Modular monolith platform foundation (Go + React + Postgres).

See `docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md` for design.

## Quickstart

```bash
make dev            # start postgres + go server + vite dev server
make test           # run all tests
make build          # build production binary with embedded frontend
```

## Layout

- `cmd/server`       — main HTTP server binary
- `cmd/migrate`      — migration CLI
- `cmd/seed`         — initial admin bootstrap
- `internal/platform/` — cross-cutting infrastructure (db, log, config, modulekit)
- `internal/modules/core/` — core module (auth, rbac, audit, etc.)
- `web/`             — React frontend
```

- [ ] **Step 4: Initialize Go module**

Run:
```powershell
cd D:\DMS-2 ; go mod init dms-2
```
Expected: creates `go.mod` with `module dms-2` and Go version.

- [ ] **Step 5: First commit**

```powershell
git add .gitignore README.md go.mod
git commit -m "chore: initial repository layout"
```

---

### Task 2: Scaffold folders and Makefile

**Files:**
- Create: `D:\DMS-2\Makefile`
- Create: `D:\DMS-2\docker-compose.yml`
- Create: `D:\DMS-2\.env.example`
- Create empty placeholder dirs:
  - `cmd/server/`, `cmd/migrate/`, `cmd/seed/`
  - `internal/platform/{db,log,config,crypto,httpserver,modulekit}/`
  - `internal/modules/core/`
  - `internal/shared/{apierror,id}/`
  - `web/`
  - `docs/superpowers/{specs,plans}/`

- [ ] **Step 1: Create directory skeleton**

Run:
```powershell
$dirs = @(
  "cmd/server","cmd/migrate","cmd/seed",
  "internal/platform/db","internal/platform/log","internal/platform/config",
  "internal/platform/crypto","internal/platform/httpserver","internal/platform/modulekit",
  "internal/modules/core","internal/shared/apierror","internal/shared/id",
  "web","docs/superpowers/specs","docs/superpowers/plans"
)
foreach ($d in $dirs) { New-Item -ItemType Directory -Force -Path "D:\DMS-2\$d" | Out-Null }
```

Place a `.gitkeep` in each empty dir:
```powershell
foreach ($d in $dirs) { New-Item -ItemType File -Force -Path "D:\DMS-2\$d\.gitkeep" | Out-Null }
```

- [ ] **Step 2: Create `docker-compose.yml`**

Write to `D:\DMS-2\docker-compose.yml`:
```yaml
services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: dms
      POSTGRES_PASSWORD: dms
      POSTGRES_DB: dms
    ports:
      - "5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U dms"]
      interval: 2s
      timeout: 5s
      retries: 10

volumes:
  pgdata:
```

- [ ] **Step 3: Create `.env.example`**

Write to `D:\DMS-2\.env.example`:
```
# Server
PORT=8080
ENV=development

# Postgres
DATABASE_URL=postgres://dms:dms@localhost:5432/dms?sslmode=disable

# Session
SESSION_COOKIE_SECURE=false
SESSION_IDLE_TIMEOUT_MIN=30
SESSION_ABSOLUTE_TIMEOUT_MIN=720

# Seed admin (used by cmd/seed; ignored if user already exists)
SEED_ADMIN_USERNAME=admin
SEED_ADMIN_EMAIL=admin@dms.local
SEED_ADMIN_NAME=Admin Demo
SEED_ADMIN_PASSWORD=changeme123
```

- [ ] **Step 4: Create `Makefile`**

Write to `D:\DMS-2\Makefile`:
```make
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
```

- [ ] **Step 5: Commit**

```powershell
git add .
git commit -m "chore: scaffold directory layout, docker-compose, Makefile, .env.example"
```

---

## Platform Infrastructure

### Task 3: `platform/config` — env-based configuration

**Files:**
- Create: `internal/platform/config/config.go`
- Create: `internal/platform/config/config_test.go`

- [ ] **Step 1: Write the failing test**

Write to `internal/platform/config/config_test.go`:
```go
package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_AllRequiredSet(t *testing.T) {
	t.Setenv("PORT", "8080")
	t.Setenv("ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://u:p@h:5432/d?sslmode=disable")
	t.Setenv("SESSION_COOKIE_SECURE", "false")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "8080", cfg.Port)
	assert.Equal(t, "development", cfg.Env)
	assert.Equal(t, "postgres://u:p@h:5432/d?sslmode=disable", cfg.DatabaseURL)
	assert.False(t, cfg.SessionCookieSecure)
	assert.True(t, cfg.IsDev())
}

func TestLoad_MissingDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("PORT", "8080")
	_, err := Load()
	assert.Error(t, err)
}
```

- [ ] **Step 2: Run test, verify it fails**

```powershell
go test ./internal/platform/config/
```
Expected: FAIL — package missing.

- [ ] **Step 3: Implement `config.go`**

Write to `internal/platform/config/config.go`:
```go
// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port                string
	Env                 string
	DatabaseURL         string
	SessionCookieSecure bool
}

func (c *Config) IsDev() bool { return c.Env == "development" }

func Load() (*Config, error) {
	c := &Config{
		Port:        getenv("PORT", "8080"),
		Env:         getenv("ENV", "development"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("config: DATABASE_URL is required")
	}
	secure, err := strconv.ParseBool(getenv("SESSION_COOKIE_SECURE", "false"))
	if err != nil {
		return nil, fmt.Errorf("config: invalid SESSION_COOKIE_SECURE: %w", err)
	}
	c.SessionCookieSecure = secure
	c.Env = strings.ToLower(c.Env)
	return c, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
```

- [ ] **Step 4: Install testify**

```powershell
go get github.com/stretchr/testify@latest
```

- [ ] **Step 5: Run test, verify pass**

```powershell
go test ./internal/platform/config/ -v
```
Expected: PASS both tests.

- [ ] **Step 6: Commit**

```powershell
git add internal/platform/config go.mod go.sum
git commit -m "feat(platform): add env-based config loader"
```

---

### Task 4: `platform/log` — slog setup

**Files:**
- Create: `internal/platform/log/log.go`
- Create: `internal/platform/log/log_test.go`

- [ ] **Step 1: Write the failing test**

Write to `internal/platform/log/log_test.go`:
```go
package log

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_JSONInProd(t *testing.T) {
	var buf bytes.Buffer
	l := NewWithWriter(&buf, "production")
	l.Info("hello", "key", "value")
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, "hello", got["msg"])
	assert.Equal(t, "value", got["key"])
}

func TestContextRequestID(t *testing.T) {
	ctx := WithRequestID(context.Background(), "req-123")
	assert.Equal(t, "req-123", RequestIDFromContext(ctx))
}

func TestContextUserID(t *testing.T) {
	ctx := WithUserID(context.Background(), int64(42))
	id, ok := UserIDFromContext(ctx)
	assert.True(t, ok)
	assert.Equal(t, int64(42), id)
}

func TestLogger_AutoIncludesRequestID(t *testing.T) {
	var buf bytes.Buffer
	l := NewWithWriter(&buf, "production")
	ctx := WithRequestID(context.Background(), "req-abc")
	l.InfoContext(ctx, "msg")
	assert.True(t, strings.Contains(buf.String(), "req-abc"))
}
```

- [ ] **Step 2: Run test, verify fail**

```powershell
go test ./internal/platform/log/
```
Expected: FAIL — undefined symbols.

- [ ] **Step 3: Implement `log.go`**

Write to `internal/platform/log/log.go`:
```go
// Package log provides a slog-based logger with context-attached request ID and user ID.
package log

import (
	"context"
	"io"
	"log/slog"
	"os"
)

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyUserID
)

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, keyRequestID, id)
}

func RequestIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(keyRequestID).(string)
	return v
}

func WithUserID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, keyUserID, id)
}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	v, ok := ctx.Value(keyUserID).(int64)
	return v, ok
}

// contextHandler wraps any slog.Handler and auto-appends request_id and user_id from ctx.
type contextHandler struct{ slog.Handler }

func (h contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestIDFromContext(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	if uid, ok := UserIDFromContext(ctx); ok {
		r.AddAttrs(slog.Int64("user_id", uid))
	}
	return h.Handler.Handle(ctx, r)
}

func New(env string) *slog.Logger { return NewWithWriter(os.Stdout, env) }

func NewWithWriter(w io.Writer, env string) *slog.Logger {
	var base slog.Handler
	if env == "production" {
		base = slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})
	} else {
		base = slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug})
	}
	return slog.New(contextHandler{Handler: base})
}
```

- [ ] **Step 4: Run test, verify pass**

```powershell
go test ./internal/platform/log/ -v
```
Expected: PASS all four tests.

- [ ] **Step 5: Commit**

```powershell
git add internal/platform/log
git commit -m "feat(platform): add slog logger with context request_id/user_id"
```

---

### Task 5: `platform/db` — pgx pool wrapper

**Files:**
- Create: `internal/platform/db/db.go`
- Create: `internal/platform/db/db_test.go`

- [ ] **Step 1: Install pgx**

```powershell
go get github.com/jackc/pgx/v5
```

- [ ] **Step 2: Write the test**

Write to `internal/platform/db/db_test.go`:
```go
package db

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConnect_InvalidURL(t *testing.T) {
	_, err := Connect(context.Background(), "not-a-valid-url")
	assert.Error(t, err)
}
```

- [ ] **Step 3: Implement `db.go`**

Write to `internal/platform/db/db.go`:
```go
// Package db wraps pgxpool with helpers for transaction management.
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Pool = pgxpool.Pool

func Connect(ctx context.Context, url string) (*Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("db: parse url: %w", err)
	}
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return pool, nil
}

// InTx runs fn inside a transaction. Commits on nil return, rolls back on error or panic.
func InTx(ctx context.Context, pool *Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("db: begin tx: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}
```

- [ ] **Step 4: Run test**

```powershell
go test ./internal/platform/db/ -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add internal/platform/db go.mod go.sum
git commit -m "feat(platform): add pgxpool wrapper with InTx helper"
```

---

### Task 6: `platform/crypto` — bcrypt and random bytes

**Files:**
- Create: `internal/platform/crypto/crypto.go`
- Create: `internal/platform/crypto/crypto_test.go`

- [ ] **Step 1: Install bcrypt**

```powershell
go get golang.org/x/crypto/bcrypt
```

- [ ] **Step 2: Write tests**

Write to `internal/platform/crypto/crypto_test.go`:
```go
package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashAndVerify_RoundTrip(t *testing.T) {
	hash, err := HashPassword("hunter2longenough")
	require.NoError(t, err)
	assert.NotEqual(t, "hunter2longenough", hash)
	assert.True(t, VerifyPassword(hash, "hunter2longenough"))
	assert.False(t, VerifyPassword(hash, "wrong"))
}

func TestRandomBytes_Length(t *testing.T) {
	b, err := RandomBytes(32)
	require.NoError(t, err)
	assert.Len(t, b, 32)
}

func TestRandomBase64URL_Length(t *testing.T) {
	s, err := RandomBase64URL(32)
	require.NoError(t, err)
	assert.NotEmpty(t, s)
	// base64url(32 bytes) without padding = 43 chars
	assert.Equal(t, 43, len(s))
}
```

- [ ] **Step 3: Implement `crypto.go`**

Write to `internal/platform/crypto/crypto.go`:
```go
// Package crypto offers password hashing and random byte generation.
package crypto

import (
	"crypto/rand"
	"encoding/base64"

	"golang.org/x/crypto/bcrypt"
)

const BcryptCost = 12

func HashPassword(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), BcryptCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

func VerifyPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

func RandomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

func RandomBase64URL(n int) (string, error) {
	b, err := RandomBytes(n)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
```

- [ ] **Step 4: Run tests**

```powershell
go test ./internal/platform/crypto/ -v
```
Expected: PASS all.

- [ ] **Step 5: Commit**

```powershell
git add internal/platform/crypto go.mod go.sum
git commit -m "feat(platform): add bcrypt password hashing and crypto-random bytes"
```

---

### Task 7: `shared/apierror` — standardized API errors

**Files:**
- Create: `internal/shared/apierror/apierror.go`
- Create: `internal/shared/apierror/apierror_test.go`

- [ ] **Step 1: Write tests**

Write to `internal/shared/apierror/apierror_test.go`:
```go
package apierror

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNotFound(t *testing.T) {
	e := NotFound("user")
	assert.Equal(t, http.StatusNotFound, e.Status)
	assert.Equal(t, "NOT_FOUND", e.Code)
}

func TestForbidden(t *testing.T) {
	e := Forbidden("core.user.read")
	assert.Equal(t, http.StatusForbidden, e.Status)
	assert.Equal(t, "FORBIDDEN", e.Code)
	assert.Contains(t, e.Message, "core.user.read")
}

func TestValidation_FieldsExposed(t *testing.T) {
	fields := map[string][]string{"username": {"required"}}
	e := Validation("invalid", fields)
	assert.Equal(t, http.StatusUnprocessableEntity, e.Status)
	assert.Equal(t, "VALIDATION_FAILED", e.Code)
	assert.Equal(t, fields, e.Fields)
}

func TestUnwrap(t *testing.T) {
	cause := errors.New("boom")
	e := Internal(cause)
	assert.ErrorIs(t, e, cause)
}
```

- [ ] **Step 2: Implement `apierror.go`**

Write to `internal/shared/apierror/apierror.go`:
```go
// Package apierror defines a standardized API error type that maps cleanly
// to HTTP responses.
package apierror

import (
	"fmt"
	"net/http"
)

type APIError struct {
	Status  int
	Code    string
	Message string
	Fields  map[string][]string
	Cause   error
}

func (e *APIError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *APIError) Unwrap() error { return e.Cause }

func BadRequest(msg string) *APIError {
	return &APIError{Status: http.StatusBadRequest, Code: "BAD_REQUEST", Message: msg}
}

func Unauthenticated() *APIError {
	return &APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"}
}

func Forbidden(perm string) *APIError {
	return &APIError{
		Status:  http.StatusForbidden,
		Code:    "FORBIDDEN",
		Message: fmt.Sprintf("permission denied: %s", perm),
	}
}

func NotFound(resource string) *APIError {
	return &APIError{
		Status:  http.StatusNotFound,
		Code:    "NOT_FOUND",
		Message: fmt.Sprintf("%s not found", resource),
	}
}

func Conflict(msg string) *APIError {
	return &APIError{Status: http.StatusConflict, Code: "CONFLICT", Message: msg}
}

func Validation(msg string, fields map[string][]string) *APIError {
	return &APIError{
		Status:  http.StatusUnprocessableEntity,
		Code:    "VALIDATION_FAILED",
		Message: msg,
		Fields:  fields,
	}
}

func Locked(msg string) *APIError {
	return &APIError{Status: http.StatusLocked, Code: "LOCKED", Message: msg}
}

func RateLimited() *APIError {
	return &APIError{Status: http.StatusTooManyRequests, Code: "RATE_LIMITED", Message: "too many requests"}
}

func Internal(cause error) *APIError {
	return &APIError{
		Status:  http.StatusInternalServerError,
		Code:    "INTERNAL_ERROR",
		Message: "internal error",
		Cause:   cause,
	}
}
```

- [ ] **Step 3: Run tests**

```powershell
go test ./internal/shared/apierror/ -v
```
Expected: PASS all four.

- [ ] **Step 4: Commit**

```powershell
git add internal/shared/apierror
git commit -m "feat(shared): add standardized APIError type"
```

---

### Task 8: `apierror.Write` — HTTP response writer

**Files:**
- Modify: `internal/shared/apierror/apierror.go`
- Create: `internal/shared/apierror/write.go`
- Create: `internal/shared/apierror/write_test.go`

- [ ] **Step 1: Write the test**

Write to `internal/shared/apierror/write_test.go`:
```go
package apierror

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrite_APIError(t *testing.T) {
	rr := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	Write(rr, r, NotFound("user"))

	assert.Equal(t, 404, rr.Code)
	var body map[string]map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "NOT_FOUND", body["error"]["code"])
	assert.Equal(t, "user not found", body["error"]["message"])
}

func TestWrite_GenericError_Returns500(t *testing.T) {
	rr := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	Write(rr, r, errors.New("boom"))

	assert.Equal(t, 500, rr.Code)
	var body map[string]map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "INTERNAL_ERROR", body["error"]["code"])
}

func TestWrite_IncludesTraceID(t *testing.T) {
	rr := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil).WithContext(context.WithValue(
		context.Background(), traceIDKey{}, "trace-xyz",
	))
	Write(rr, r, NotFound("foo"))
	assert.Contains(t, rr.Body.String(), `"trace_id":"trace-xyz"`)
}
```

- [ ] **Step 2: Implement `write.go`**

Write to `internal/shared/apierror/write.go`:
```go
package apierror

import (
	"encoding/json"
	"errors"
	"net/http"
)

type traceIDKey struct{}

func WithTraceID(r *http.Request, id string) *http.Request {
	return r.WithContext(contextWithTraceID(r.Context(), id))
}

func contextWithTraceID(parent context.Context, id string) context.Context {
	return context.WithValue(parent, traceIDKey{}, id)
}

func TraceIDFromContext(r *http.Request) string {
	if v, ok := r.Context().Value(traceIDKey{}).(string); ok {
		return v
	}
	return ""
}

// Write converts any error into the standard error envelope and writes it.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	var ae *APIError
	if !errors.As(err, &ae) {
		ae = Internal(err)
	}

	payload := map[string]any{
		"code":    ae.Code,
		"message": ae.Message,
	}
	if len(ae.Fields) > 0 {
		payload["fields"] = ae.Fields
	}
	if tid := TraceIDFromContext(r); tid != "" {
		payload["trace_id"] = tid
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(ae.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": payload})
}
```

- [ ] **Step 3: Add `context` import to `write.go`**

(Already needed — re-check imports. The file above should import `"context"` too. Update if missing.)

- [ ] **Step 4: Run tests**

```powershell
go test ./internal/shared/apierror/ -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add internal/shared/apierror
git commit -m "feat(shared): apierror.Write — standard JSON error envelope"
```

---

### Task 9: `shared/id` — typed IDs

**Files:**
- Create: `internal/shared/id/id.go`

- [ ] **Step 1: Implement `id.go`**

Write to `internal/shared/id/id.go`:
```go
// Package id defines typed integer IDs used across modules.
// Using named types catches accidental cross-domain assignment at compile time.
package id

type PersonID int64
type UserID int64
type GroupID int64
type SessionID []byte // opaque 32 random bytes
```

- [ ] **Step 2: Verify build**

```powershell
go build ./internal/shared/id/
```
Expected: no output (success).

- [ ] **Step 3: Commit**

```powershell
git add internal/shared/id
git commit -m "feat(shared): add typed ID aliases"
```

---

## modulekit — the platform's module framework

### Task 10: `modulekit.Module` interface and supporting types

**Files:**
- Create: `internal/platform/modulekit/module.go`

- [ ] **Step 1: Implement the interface and types**

Write to `internal/platform/modulekit/module.go`:
```go
// Package modulekit provides the framework on which all modules (core,
// attachment, dms, hris, ...) are built. A Module declares metadata, its
// migrations, permissions, menu items, settings defaults, and how to
// boot/mount its HTTP routes.
package modulekit

import (
	"context"
	"io/fs"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module interface {
	Name() string
	Version() string
	DependsOn() []string

	Migrations() fs.FS
	Permissions() []Permission
	MenuItems() []MenuItem
	Settings() []SettingDefault

	Boot(ctx context.Context, deps Deps) error
	MountRoutes(r chi.Router)
}

type Permission struct {
	Code        string
	Module      string
	Resource    string
	Action      string
	Description string
}

type MenuItem struct {
	Code               string
	Parent             string
	Label              string
	Icon               string
	Route              string
	Sequence           int
	IsApp              bool
	RequireGroups      []string
	RequirePermissions []string
}

type SettingDefault struct {
	Key         string
	ValueType   string // "string" | "int" | "bool" | "json"
	Default     string
	Description string
	IsPublic    bool
}

// Deps are the shared dependencies every module receives at boot. Concrete
// implementations live in the core module; modulekit only knows interfaces.
type Deps struct {
	DB      *pgxpool.Pool
	Logger  *slog.Logger
	Auth    AuthAPI
	Perm    PermissionAPI
	Audit   AuditAPI
	Setting SettingAPI
}

type AuthAPI interface {
	CurrentUserID(ctx context.Context) (int64, bool)
}

type PermissionAPI interface {
	HasPermission(ctx context.Context, code string) bool
}

type AuditAPI interface {
	Log(ctx context.Context, entry AuditEntry)
}

type AuditEntry struct {
	Module       string
	Action       string
	ResourceType string
	ResourceID   string
	Metadata     map[string]any
	Success      bool
	ErrorMessage string
}

type SettingAPI interface {
	GetString(ctx context.Context, key, fallback string) string
	GetInt(ctx context.Context, key string, fallback int) int
	GetBool(ctx context.Context, key string, fallback bool) bool
}
```

- [ ] **Step 2: Install chi**

```powershell
go get github.com/go-chi/chi/v5
```

- [ ] **Step 3: Verify build**

```powershell
go build ./internal/platform/modulekit/
```
Expected: clean build.

- [ ] **Step 4: Commit**

```powershell
git add internal/platform/modulekit go.mod go.sum
git commit -m "feat(modulekit): define Module interface and Deps"
```

---

### Task 11: `modulekit.Registry` — registration and lookup

**Files:**
- Create: `internal/platform/modulekit/registry.go`
- Create: `internal/platform/modulekit/registry_test.go`

- [ ] **Step 1: Write the failing test**

Write to `internal/platform/modulekit/registry_test.go`:
```go
package modulekit

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeMod struct {
	name string
	deps []string
}

func (f *fakeMod) Name() string                            { return f.name }
func (f *fakeMod) Version() string                         { return "0.1.0" }
func (f *fakeMod) DependsOn() []string                     { return f.deps }
func (f *fakeMod) Migrations() fs.FS                       { return fstest.MapFS{} }
func (f *fakeMod) Permissions() []Permission               { return nil }
func (f *fakeMod) MenuItems() []MenuItem                   { return nil }
func (f *fakeMod) Settings() []SettingDefault              { return nil }
func (f *fakeMod) Boot(_ context.Context, _ Deps) error    { return nil }
func (f *fakeMod) MountRoutes(_ chi.Router)                {}

func TestRegistry_RegisterAndAll(t *testing.T) {
	reg := NewRegistry()
	a := &fakeMod{name: "a"}
	b := &fakeMod{name: "b"}
	require.NoError(t, reg.Register(a))
	require.NoError(t, reg.Register(b))
	all := reg.All()
	assert.Len(t, all, 2)
}

func TestRegistry_RejectsDuplicate(t *testing.T) {
	reg := NewRegistry()
	require.NoError(t, reg.Register(&fakeMod{name: "core"}))
	err := reg.Register(&fakeMod{name: "core"})
	assert.ErrorIs(t, err, ErrDuplicateModule)
}

func TestRegistry_GetByName(t *testing.T) {
	reg := NewRegistry()
	m := &fakeMod{name: "core"}
	_ = reg.Register(m)
	got, ok := reg.Get("core")
	assert.True(t, ok)
	assert.Equal(t, m, got)
}
```

- [ ] **Step 2: Run test, verify fail**

```powershell
go test ./internal/platform/modulekit/
```
Expected: FAIL — undefined Registry.

- [ ] **Step 3: Implement `registry.go`**

Write to `internal/platform/modulekit/registry.go`:
```go
package modulekit

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

var ErrDuplicateModule = errors.New("modulekit: duplicate module")

type Registry struct {
	mu      sync.RWMutex
	modules map[string]Module
}

func NewRegistry() *Registry {
	return &Registry{modules: map[string]Module{}}
}

func (r *Registry) Register(m Module) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.modules[m.Name()]; ok {
		return fmt.Errorf("%w: %s", ErrDuplicateModule, m.Name())
	}
	r.modules[m.Name()] = m
	return nil
}

func (r *Registry) Get(name string) (Module, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.modules[name]
	return m, ok
}

// All returns modules sorted by name (deterministic for logs/tests).
func (r *Registry) All() []Module {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.modules))
	for n := range r.modules {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]Module, 0, len(names))
	for _, n := range names {
		out = append(out, r.modules[n])
	}
	return out
}

// Default is the package-level registry used by Register()/All() to support
// the blank-import pattern: a module's init() calls modulekit.Register(self).
var Default = NewRegistry()

func Register(m Module) {
	if err := Default.Register(m); err != nil {
		panic(err)
	}
}
```

- [ ] **Step 4: Run tests**

```powershell
go test ./internal/platform/modulekit/ -v
```
Expected: PASS all three.

- [ ] **Step 5: Commit**

```powershell
git add internal/platform/modulekit
git commit -m "feat(modulekit): module registry with duplicate detection"
```

---

### Task 12: `modulekit.ResolveDependencies` — topological sort

**Files:**
- Create: `internal/platform/modulekit/resolve.go`
- Modify: `internal/platform/modulekit/registry_test.go` (add resolve tests)

- [ ] **Step 1: Add tests**

Append to `internal/platform/modulekit/registry_test.go`:
```go
func TestResolve_SimpleDependency(t *testing.T) {
	reg := NewRegistry()
	_ = reg.Register(&fakeMod{name: "core"})
	_ = reg.Register(&fakeMod{name: "dms", deps: []string{"attachment", "core"}})
	_ = reg.Register(&fakeMod{name: "attachment", deps: []string{"core"}})
	order, err := reg.Resolve()
	require.NoError(t, err)
	names := names(order)
	assert.Equal(t, []string{"core", "attachment", "dms"}, names)
}

func TestResolve_MissingDependency(t *testing.T) {
	reg := NewRegistry()
	_ = reg.Register(&fakeMod{name: "dms", deps: []string{"core"}})
	_, err := reg.Resolve()
	assert.ErrorIs(t, err, ErrMissingDependency)
}

func TestResolve_CycleDetected(t *testing.T) {
	reg := NewRegistry()
	_ = reg.Register(&fakeMod{name: "a", deps: []string{"b"}})
	_ = reg.Register(&fakeMod{name: "b", deps: []string{"a"}})
	_, err := reg.Resolve()
	assert.ErrorIs(t, err, ErrCycle)
}

func names(mods []Module) []string {
	out := make([]string, len(mods))
	for i, m := range mods {
		out[i] = m.Name()
	}
	return out
}
```

- [ ] **Step 2: Verify they fail**

```powershell
go test ./internal/platform/modulekit/
```
Expected: FAIL — undefined Resolve, ErrMissingDependency, ErrCycle.

- [ ] **Step 3: Implement `resolve.go`**

Write to `internal/platform/modulekit/resolve.go`:
```go
package modulekit

import (
	"errors"
	"fmt"
)

var (
	ErrMissingDependency = errors.New("modulekit: missing dependency")
	ErrCycle             = errors.New("modulekit: dependency cycle")
)

// Resolve returns modules in topological install order (dependencies first).
// Kahn's algorithm — O(V+E).
func (r *Registry) Resolve() ([]Module, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	indegree := map[string]int{}
	revdeps := map[string][]string{} // dep -> dependents

	for name, m := range r.modules {
		indegree[name] = 0
		_ = m
	}
	for _, m := range r.modules {
		for _, dep := range m.DependsOn() {
			if _, ok := r.modules[dep]; !ok {
				return nil, fmt.Errorf("%w: %s requires %s", ErrMissingDependency, m.Name(), dep)
			}
			indegree[m.Name()]++
			revdeps[dep] = append(revdeps[dep], m.Name())
		}
	}

	// queue: modules with no remaining deps, in sorted name order for determinism
	queue := []string{}
	for name, deg := range indegree {
		if deg == 0 {
			queue = append(queue, name)
		}
	}
	sortStrings(queue)

	var ordered []Module
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		ordered = append(ordered, r.modules[name])
		next := []string{}
		for _, child := range revdeps[name] {
			indegree[child]--
			if indegree[child] == 0 {
				next = append(next, child)
			}
		}
		sortStrings(next)
		queue = append(queue, next...)
	}

	if len(ordered) != len(r.modules) {
		return nil, fmt.Errorf("%w: %d modules unresolved", ErrCycle, len(r.modules)-len(ordered))
	}
	return ordered, nil
}

// sortStrings sorts in place (avoid importing sort to keep file self-contained).
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}
```

- [ ] **Step 4: Run tests**

```powershell
go test ./internal/platform/modulekit/ -v
```
Expected: PASS all six tests.

- [ ] **Step 5: Commit**

```powershell
git add internal/platform/modulekit
git commit -m "feat(modulekit): topological dependency resolution"
```

---

### Task 13: `modulekit.RunMigrations` — per-module SQL migrations

**Files:**
- Create: `internal/platform/modulekit/migrate.go`
- Create: `internal/platform/modulekit/migrate_test.go`

- [ ] **Step 1: Write tests**

Write to `internal/platform/modulekit/migrate_test.go`:
```go
package modulekit

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseMigrationFilename(t *testing.T) {
	v, name, isUp, err := parseMigrationFilename("0001_init.up.sql")
	require.NoError(t, err)
	assert.Equal(t, 1, v)
	assert.Equal(t, "init", name)
	assert.True(t, isUp)

	v, name, isUp, err = parseMigrationFilename("0042_add_must_change_password.down.sql")
	require.NoError(t, err)
	assert.Equal(t, 42, v)
	assert.Equal(t, "add_must_change_password", name)
	assert.False(t, isUp)

	_, _, _, err = parseMigrationFilename("garbage.sql")
	assert.Error(t, err)
}

func TestListPendingMigrations(t *testing.T) {
	fsys := fstest.MapFS{
		"migrations/0001_init.up.sql":   {Data: []byte("CREATE TABLE x()")},
		"migrations/0001_init.down.sql": {Data: []byte("DROP TABLE x")},
		"migrations/0002_add.up.sql":    {Data: []byte("ALTER TABLE x ADD y INT")},
		"migrations/0002_add.down.sql":  {Data: []byte("ALTER TABLE x DROP y")},
	}
	pending, err := listPendingMigrations(fsys, 1) // already applied 0001
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, 2, pending[0].Version)
	assert.Equal(t, "add", pending[0].Name)
	assert.Equal(t, "ALTER TABLE x ADD y INT", string(pending[0].SQL))
}

func TestChecksum_Deterministic(t *testing.T) {
	a := checksum([]byte("hello"))
	b := checksum([]byte("hello"))
	c := checksum([]byte("world"))
	assert.Equal(t, a, b)
	assert.NotEqual(t, a, c)
	assert.Len(t, a, 64) // sha256 hex
}
```

- [ ] **Step 2: Verify failure**

```powershell
go test ./internal/platform/modulekit/
```
Expected: FAIL — undefined symbols.

- [ ] **Step 3: Implement `migrate.go`**

Write to `internal/platform/modulekit/migrate.go`:
```go
package modulekit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Migration struct {
	Version  int
	Name     string
	SQL      []byte
	Checksum string
}

var migrationFilenameRE = regexp.MustCompile(`^(\d+)_([a-zA-Z0-9_]+)\.(up|down)\.sql$`)

func parseMigrationFilename(name string) (int, string, bool, error) {
	m := migrationFilenameRE.FindStringSubmatch(name)
	if m == nil {
		return 0, "", false, fmt.Errorf("invalid migration filename: %s", name)
	}
	v, _ := strconv.Atoi(m[1])
	return v, m[2], m[3] == "up", nil
}

func checksum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// listPendingMigrations reads `migrations/*.up.sql` from fsys, ignoring
// versions ≤ currentVersion, returning sorted by version ascending.
func listPendingMigrations(fsys fs.FS, currentVersion int) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read migrations dir: %w", err)
	}
	var out []Migration
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		v, name, isUp, err := parseMigrationFilename(e.Name())
		if err != nil || !isUp {
			continue
		}
		if v <= currentVersion {
			continue
		}
		data, err := fs.ReadFile(fsys, "migrations/"+e.Name())
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		out = append(out, Migration{
			Version:  v,
			Name:     name,
			SQL:      data,
			Checksum: checksum(data),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// EnsureMigrationsTable creates the meta tables if they do not exist.
// Called once at the very start of boot (before any module migration).
func EnsureMigrationsTable(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS core_module_migrations (
			module_name VARCHAR(50) NOT NULL,
			version INT NOT NULL,
			name VARCHAR(255) NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			checksum VARCHAR(64) NOT NULL,
			PRIMARY KEY (module_name, version)
		);
		CREATE TABLE IF NOT EXISTS core_modules (
			name VARCHAR(50) PRIMARY KEY,
			state VARCHAR(20) NOT NULL,
			installed_version VARCHAR(20) NOT NULL,
			available_version VARCHAR(20) NOT NULL,
			installed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			upgraded_at TIMESTAMPTZ,
			CHECK (state IN ('installed','to_upgrade','disabled'))
		);
	`)
	return err
}

// RunMigrations applies pending up-migrations for the given module.
// It also verifies that previously-applied migrations have not been
// modified (checksum mismatch == abort).
func RunMigrations(ctx context.Context, pool *pgxpool.Pool, m Module) error {
	// Look up current version
	var maxV *int
	err := pool.QueryRow(ctx,
		`SELECT MAX(version) FROM core_module_migrations WHERE module_name=$1`,
		m.Name(),
	).Scan(&maxV)
	if err != nil {
		return fmt.Errorf("query current version: %w", err)
	}
	current := 0
	if maxV != nil {
		current = *maxV
	}

	// Verify checksums of applied migrations
	if err := verifyAppliedChecksums(ctx, pool, m); err != nil {
		return err
	}

	pending, err := listPendingMigrations(m.Migrations(), current)
	if err != nil {
		return err
	}

	for _, p := range pending {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(p.SQL)); err != nil {
				return fmt.Errorf("apply %s/%d_%s: %w", m.Name(), p.Version, p.Name, err)
			}
			_, err := tx.Exec(ctx,
				`INSERT INTO core_module_migrations (module_name, version, name, checksum) VALUES ($1,$2,$3,$4)`,
				m.Name(), p.Version, p.Name, p.Checksum,
			)
			return err
		})
		if err != nil {
			return err
		}
	}

	// Upsert core_modules row
	_, err = pool.Exec(ctx, `
		INSERT INTO core_modules (name, state, installed_version, available_version)
		VALUES ($1,'installed',$2,$2)
		ON CONFLICT (name) DO UPDATE
		SET installed_version = EXCLUDED.installed_version,
		    available_version = EXCLUDED.available_version,
		    state = 'installed',
		    upgraded_at = CASE WHEN core_modules.installed_version <> EXCLUDED.installed_version
		                       THEN NOW() ELSE core_modules.upgraded_at END
	`, m.Name(), m.Version())
	return err
}

func verifyAppliedChecksums(ctx context.Context, pool *pgxpool.Pool, m Module) error {
	rows, err := pool.Query(ctx,
		`SELECT version, checksum FROM core_module_migrations WHERE module_name=$1`,
		m.Name(),
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	applied := map[int]string{}
	for rows.Next() {
		var v int
		var cs string
		if err := rows.Scan(&v, &cs); err != nil {
			return err
		}
		applied[v] = cs
	}
	if err := rows.Err(); err != nil {
		return err
	}

	entries, err := fs.ReadDir(m.Migrations(), "migrations")
	if err != nil {
		// no migrations directory — nothing to verify
		return nil
	}
	for _, e := range entries {
		v, _, isUp, err := parseMigrationFilename(e.Name())
		if err != nil || !isUp {
			continue
		}
		recorded, ok := applied[v]
		if !ok {
			continue
		}
		data, _ := fs.ReadFile(m.Migrations(), "migrations/"+e.Name())
		if checksum(data) != recorded {
			return fmt.Errorf("modulekit: migration checksum mismatch for %s/%d (file modified after apply)", m.Name(), v)
		}
	}
	return nil
}
```

- [ ] **Step 4: Run unit tests** (does not require DB)

```powershell
go test ./internal/platform/modulekit/ -v -run "TestParseMigrationFilename|TestListPendingMigrations|TestChecksum_Deterministic"
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add internal/platform/modulekit
git commit -m "feat(modulekit): per-module migration orchestrator with checksum verification"
```

---

### Task 14: Boot pipeline — `modulekit.Boot`

**Files:**
- Create: `internal/platform/modulekit/boot.go`

- [ ] **Step 1: Implement Boot**

Write to `internal/platform/modulekit/boot.go`:
```go
package modulekit

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Boot performs the full module lifecycle: resolve order, ensure meta tables,
// run migrations, then call Module.Boot() on each.
// Permissions, menus, and settings sync are done separately by core after Boot.
func Boot(ctx context.Context, reg *Registry, pool *pgxpool.Pool, deps Deps, log *slog.Logger) ([]Module, error) {
	ordered, err := reg.Resolve()
	if err != nil {
		return nil, err
	}

	if err := EnsureMigrationsTable(ctx, pool); err != nil {
		return nil, fmt.Errorf("ensure migrations table: %w", err)
	}

	for _, m := range ordered {
		log.InfoContext(ctx, "module: migrate", "module", m.Name(), "version", m.Version())
		if err := RunMigrations(ctx, pool, m); err != nil {
			return nil, fmt.Errorf("migrate %s: %w", m.Name(), err)
		}
	}

	for _, m := range ordered {
		log.InfoContext(ctx, "module: boot", "module", m.Name())
		if err := m.Boot(ctx, deps); err != nil {
			return nil, fmt.Errorf("boot %s: %w", m.Name(), err)
		}
	}

	return ordered, nil
}

// MountAll mounts each module's routes under its module name prefix (except
// "core", which mounts at the root for convenience).
func MountAll(r chi.Router, ordered []Module) {
	for _, m := range ordered {
		mod := m
		if mod.Name() == "core" {
			mod.MountRoutes(r)
		} else {
			r.Route("/"+mod.Name(), func(sub chi.Router) {
				mod.MountRoutes(sub)
			})
		}
	}
}
```

- [ ] **Step 2: Verify build**

```powershell
go build ./internal/platform/modulekit/
```
Expected: clean build.

- [ ] **Step 3: Commit**

```powershell
git add internal/platform/modulekit
git commit -m "feat(modulekit): boot pipeline (resolve → migrate → Boot → mount)"
```

---

## Core Module — Initial Schema

### Task 15: Core module skeleton and initial migration

**Files:**
- Create: `internal/modules/core/module.go`
- Create: `internal/modules/core/migrations/0001_init.up.sql`
- Create: `internal/modules/core/migrations/0001_init.down.sql`
- Create: `internal/modules/core/migrations/0002_seed.up.sql`
- Create: `internal/modules/core/migrations/0002_seed.down.sql`

- [ ] **Step 1: Write the initial migration**

Write to `internal/modules/core/migrations/0001_init.up.sql`:
```sql
CREATE EXTENSION IF NOT EXISTS citext;

-- Identity
CREATE TABLE core_persons (
    id          BIGSERIAL PRIMARY KEY,
    full_name   VARCHAR(255) NOT NULL,
    email       CITEXT NOT NULL UNIQUE,
    phone       VARCHAR(50),
    avatar_url  TEXT,
    lang        VARCHAR(10) NOT NULL DEFAULT 'id',
    timezone    VARCHAR(50) NOT NULL DEFAULT 'Asia/Jakarta',
    active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_persons_active ON core_persons(active);

CREATE TABLE core_users (
    id                   BIGSERIAL PRIMARY KEY,
    person_id            BIGINT NOT NULL UNIQUE REFERENCES core_persons(id) ON DELETE RESTRICT,
    username             VARCHAR(64) NOT NULL UNIQUE,
    password_hash        VARCHAR(255) NOT NULL,
    active               BOOLEAN NOT NULL DEFAULT TRUE,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    last_login_at        TIMESTAMPTZ,
    failed_attempts      INT NOT NULL DEFAULT 0,
    locked_until         TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_users_active ON core_users(active);

-- Sessions
CREATE TABLE core_sessions (
    id            BYTEA PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES core_users(id) ON DELETE CASCADE,
    user_agent    TEXT,
    ip_address    INET,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ
);
CREATE INDEX idx_core_sessions_user ON core_sessions(user_id);
CREATE INDEX idx_core_sessions_active ON core_sessions(expires_at) WHERE revoked_at IS NULL;

-- RBAC
CREATE TABLE core_groups (
    id          BIGSERIAL PRIMARY KEY,
    code        VARCHAR(100) NOT NULL UNIQUE,
    name        VARCHAR(255) NOT NULL,
    description TEXT,
    is_system   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE core_user_groups (
    user_id    BIGINT NOT NULL REFERENCES core_users(id) ON DELETE CASCADE,
    group_id   BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    granted_by BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    PRIMARY KEY (user_id, group_id)
);
CREATE INDEX idx_core_user_groups_group ON core_user_groups(group_id);

CREATE TABLE core_group_implications (
    group_id          BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    implied_group_id  BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, implied_group_id),
    CHECK (group_id <> implied_group_id)
);
CREATE INDEX idx_core_group_implications_implied
    ON core_group_implications(implied_group_id);

CREATE TABLE core_permissions (
    code        VARCHAR(200) PRIMARY KEY,
    module      VARCHAR(50) NOT NULL,
    resource    VARCHAR(100) NOT NULL,
    action      VARCHAR(100) NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_permissions_module ON core_permissions(module);

CREATE TABLE core_group_permissions (
    group_id        BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    permission_code VARCHAR(200) NOT NULL REFERENCES core_permissions(code) ON DELETE CASCADE,
    granted_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_id, permission_code)
);
CREATE INDEX idx_core_group_permissions_perm
    ON core_group_permissions(permission_code);

-- Menus
CREATE TABLE core_menus (
    id         BIGSERIAL PRIMARY KEY,
    module     VARCHAR(50) NOT NULL REFERENCES core_modules(name) ON DELETE CASCADE,
    code       VARCHAR(200) NOT NULL,
    parent_id  BIGINT REFERENCES core_menus(id) ON DELETE CASCADE,
    label      VARCHAR(255) NOT NULL,
    icon       VARCHAR(100),
    route      VARCHAR(500),
    sequence   INT NOT NULL DEFAULT 100,
    is_app     BOOLEAN NOT NULL DEFAULT FALSE,
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (module, code)
);
CREATE INDEX idx_core_menus_parent ON core_menus(parent_id, sequence);

CREATE TABLE core_menu_groups (
    menu_id  BIGINT NOT NULL REFERENCES core_menus(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (menu_id, group_id)
);

CREATE TABLE core_menu_permissions (
    menu_id         BIGINT NOT NULL REFERENCES core_menus(id) ON DELETE CASCADE,
    permission_code VARCHAR(200) NOT NULL REFERENCES core_permissions(code) ON DELETE CASCADE,
    PRIMARY KEY (menu_id, permission_code)
);

-- Settings
CREATE TABLE core_settings (
    key         VARCHAR(200) PRIMARY KEY,
    module      VARCHAR(50) NOT NULL,
    value       TEXT NOT NULL,
    value_type  VARCHAR(20) NOT NULL DEFAULT 'string',
    description TEXT,
    is_public   BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by  BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    CHECK (value_type IN ('string','int','bool','json'))
);
CREATE INDEX idx_core_settings_module ON core_settings(module);

-- Audit log (partitioned by month)
CREATE TABLE core_audit_log (
    id            BIGSERIAL,
    occurred_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    user_id       BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    module        VARCHAR(50) NOT NULL,
    action        VARCHAR(100) NOT NULL,
    resource_type VARCHAR(100),
    resource_id   VARCHAR(100),
    ip_address    INET,
    user_agent    TEXT,
    metadata      JSONB,
    success       BOOLEAN NOT NULL DEFAULT TRUE,
    error_message TEXT,
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);

CREATE INDEX idx_core_audit_user_time
    ON core_audit_log(user_id, occurred_at DESC);
CREATE INDEX idx_core_audit_module_action
    ON core_audit_log(module, action, occurred_at DESC);
CREATE INDEX idx_core_audit_resource
    ON core_audit_log(resource_type, resource_id);
```

- [ ] **Step 2: Write the matching down migration**

Write to `internal/modules/core/migrations/0001_init.down.sql`:
```sql
DROP TABLE IF EXISTS core_audit_log;
DROP TABLE IF EXISTS core_menu_permissions;
DROP TABLE IF EXISTS core_menu_groups;
DROP TABLE IF EXISTS core_menus;
DROP TABLE IF EXISTS core_settings;
DROP TABLE IF EXISTS core_group_permissions;
DROP TABLE IF EXISTS core_permissions;
DROP TABLE IF EXISTS core_group_implications;
DROP TABLE IF EXISTS core_user_groups;
DROP TABLE IF EXISTS core_groups;
DROP TABLE IF EXISTS core_sessions;
DROP TABLE IF EXISTS core_users;
DROP TABLE IF EXISTS core_persons;
-- core_modules and core_module_migrations are owned by modulekit, do not drop here
```

- [ ] **Step 3: Write the seed migration**

Write to `internal/modules/core/migrations/0002_seed.up.sql`:
```sql
INSERT INTO core_groups (code, name, description, is_system) VALUES
('core.superadmin', 'Super Administrator', 'Bypass semua permission check', TRUE),
('core.admin',      'Administrator',       'Akses penuh ke core management', TRUE),
('core.user',       'Authenticated User',  'Pengguna terotentikasi (default)', TRUE);

INSERT INTO core_group_implications (group_id, implied_group_id)
SELECT a.id, u.id FROM core_groups a, core_groups u
WHERE a.code='core.admin' AND u.code='core.user';
```

Write to `internal/modules/core/migrations/0002_seed.down.sql`:
```sql
DELETE FROM core_group_implications;
DELETE FROM core_groups WHERE is_system = TRUE;
```

- [ ] **Step 4: Write `module.go` with embed**

Write to `internal/modules/core/module.go`:
```go
// Package core is the always-installed foundation module. It provides identity,
// authentication, RBAC, menu registry, settings, and audit log.
package core

import (
	"context"
	"embed"
	"io/fs"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/platform/modulekit"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Module struct {
	deps modulekit.Deps
}

func New() *Module { return &Module{} }

func (m *Module) Name() string         { return "core" }
func (m *Module) Version() string      { return "0.1.0" }
func (m *Module) DependsOn() []string  { return nil }

func (m *Module) Migrations() fs.FS {
	sub, _ := fs.Sub(migrationsFS, ".")
	return sub
}

func (m *Module) Permissions() []modulekit.Permission { return permissionCatalog }

func (m *Module) MenuItems() []modulekit.MenuItem { return menuCatalog }

func (m *Module) Settings() []modulekit.SettingDefault { return settingsCatalog }

func (m *Module) Boot(ctx context.Context, deps modulekit.Deps) error {
	m.deps = deps
	return nil
}

func (m *Module) MountRoutes(r chi.Router) {
	// individual sub-package routes mounted in later tasks
}

// init registers the module with the default registry so other code can find it
// via blank import: `import _ "dms-2/internal/modules/core"`.
func init() { modulekit.Register(New()) }
```

- [ ] **Step 5: Stub the catalogs (filled in later tasks)**

Write to `internal/modules/core/catalog.go`:
```go
package core

import "dms-2/internal/platform/modulekit"

var permissionCatalog = []modulekit.Permission{
	// Filled by Task 28 (permission registry sync).
}

var menuCatalog = []modulekit.MenuItem{
	// Filled by Task 31 (menu sync).
}

var settingsCatalog = []modulekit.SettingDefault{
	// Filled by Task 33 (settings sync).
}
```

- [ ] **Step 6: Build it**

```powershell
go build ./internal/modules/core/
```
Expected: clean.

- [ ] **Step 7: Commit**

```powershell
git add internal/modules/core
git commit -m "feat(core): module skeleton, initial schema, seed migration"
```

---

## HTTP Foundation

### Task 16: HTTP server with chi and request-id / logger / recoverer middleware

**Files:**
- Create: `internal/platform/httpserver/middleware.go`
- Create: `internal/platform/httpserver/middleware_test.go`
- Create: `internal/platform/httpserver/server.go`

- [ ] **Step 1: Install ULID for request ID**

```powershell
go get github.com/oklog/ulid/v2
```

- [ ] **Step 2: Write middleware test**

Write to `internal/platform/httpserver/middleware_test.go`:
```go
package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
)

func TestRequestID_AddsHeaderAndContext(t *testing.T) {
	r := chi.NewRouter()
	r.Use(RequestID)
	r.Get("/", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Got-Id", RequestIDFromContext(req.Context()))
		w.WriteHeader(200)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	r.ServeHTTP(rec, req)
	assert.NotEmpty(t, rec.Header().Get("X-Request-Id"))
	assert.Equal(t, rec.Header().Get("X-Request-Id"), rec.Header().Get("X-Got-Id"))
}

func TestRequestID_AcceptsClientProvided(t *testing.T) {
	r := chi.NewRouter()
	r.Use(RequestID)
	r.Get("/", func(w http.ResponseWriter, req *http.Request) { w.WriteHeader(200) })
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Request-Id", "client-supplied-id")
	r.ServeHTTP(rec, req)
	assert.Equal(t, "client-supplied-id", rec.Header().Get("X-Request-Id"))
}

func TestRecoverer_TurnsPanicInto500(t *testing.T) {
	r := chi.NewRouter()
	r.Use(Recoverer)
	r.Get("/", func(w http.ResponseWriter, req *http.Request) { panic("kaboom") })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	assert.Equal(t, 500, rec.Code)
	assert.Contains(t, rec.Body.String(), "INTERNAL_ERROR")
}
```

- [ ] **Step 3: Implement middleware**

Write to `internal/platform/httpserver/middleware.go`:
```go
package httpserver

import (
	"context"
	"log/slog"
	"math/rand"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/oklog/ulid/v2"

	"dms-2/internal/platform/log"
	"dms-2/internal/shared/apierror"
)

type ridKey struct{}

func RequestIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ridKey{}).(string)
	return v
}

func RequestID(next http.Handler) http.Handler {
	entropy := rand.New(rand.NewSource(time.Now().UnixNano()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			id = ulid.MustNew(ulid.Timestamp(time.Now()), entropy).String()
		}
		w.Header().Set("X-Request-Id", id)
		ctx := context.WithValue(r.Context(), ridKey{}, id)
		ctx = log.WithRequestID(ctx, id)
		// also propagate as apierror trace id
		r = r.WithContext(ctx)
		r = apierror.WithTraceID(r, id)
		next.ServeHTTP(w, r)
	})
}

func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rv := recover(); rv != nil {
				slog.ErrorContext(r.Context(), "panic recovered",
					"panic", rv,
					"stack", string(debug.Stack()),
				)
				apierror.Write(w, r, apierror.Internal(nil))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func Logger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rw := &statusRecorder{ResponseWriter: w, status: 200}
			next.ServeHTTP(rw, r)
			log.InfoContext(r.Context(), "http",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rw.status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
```

- [ ] **Step 4: Run tests**

```powershell
go test ./internal/platform/httpserver/ -v
```
Expected: PASS all three.

- [ ] **Step 5: Commit**

```powershell
git add internal/platform/httpserver go.mod go.sum
git commit -m "feat(httpserver): request-id, recoverer, logger middleware"
```

---

### Task 17: Build the chi server and `server.go`

**Files:**
- Create: `internal/platform/httpserver/server.go`

- [ ] **Step 1: Implement server bootstrap**

Write to `internal/platform/httpserver/server.go`:
```go
package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

type Server struct {
	srv *http.Server
	log *slog.Logger
}

func New(addr string, handler http.Handler, log *slog.Logger) *Server {
	return &Server{
		srv: &http.Server{
			Addr:              addr,
			Handler:           handler,
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       60 * time.Second,
		},
		log: log,
	}
}

func (s *Server) Start() error {
	s.log.Info("http: listening", "addr", s.srv.Addr)
	if err := s.srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}

// BaseRouter returns a chi.Router with our standard middleware stack already
// applied. Module routes mount on top.
func BaseRouter(log *slog.Logger) chi.Router {
	r := chi.NewRouter()
	r.Use(RequestID)
	r.Use(Recoverer)
	r.Use(Logger(log))
	return r
}
```

- [ ] **Step 2: Build**

```powershell
go build ./internal/platform/httpserver/
```
Expected: clean.

- [ ] **Step 3: Commit**

```powershell
git add internal/platform/httpserver
git commit -m "feat(httpserver): server bootstrap and base router with middleware stack"
```

---

## Identity — Person

### Task 18: `core/person` — model and repository

**Files:**
- Create: `internal/modules/core/person/model.go`
- Create: `internal/modules/core/person/repository.go`
- Create: `internal/modules/core/person/repository_int_test.go` (integration, build tag)

- [ ] **Step 1: Install testcontainers-go**

```powershell
go get github.com/testcontainers/testcontainers-go/modules/postgres
```

- [ ] **Step 2: Define model**

Write to `internal/modules/core/person/model.go`:
```go
package person

import "time"

type Person struct {
	ID        int64
	FullName  string
	Email     string
	Phone     *string
	AvatarURL *string
	Lang      string
	Timezone  string
	Active    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type CreateInput struct {
	FullName string  `validate:"required,min=2,max=255"`
	Email    string  `validate:"required,email,max=255"`
	Phone    *string `validate:"omitempty,max=50"`
	Lang     string  `validate:"omitempty,oneof=id en"`
	Timezone string  `validate:"omitempty,max=50"`
}

type UpdateInput struct {
	FullName  *string `validate:"omitempty,min=2,max=255"`
	Email     *string `validate:"omitempty,email,max=255"`
	Phone     *string `validate:"omitempty,max=50"`
	AvatarURL *string
	Lang      *string `validate:"omitempty,oneof=id en"`
	Timezone  *string `validate:"omitempty,max=50"`
	Active    *bool
}
```

- [ ] **Step 3: Implement repository**

Write to `internal/modules/core/person/repository.go`:
```go
package person

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("person: not found")
	ErrEmailTaken = errors.New("person: email already in use")
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, in CreateInput) (*Person, error) {
	lang := in.Lang
	if lang == "" {
		lang = "id"
	}
	tz := in.Timezone
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO core_persons (full_name, email, phone, lang, timezone)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
	`, in.FullName, in.Email, in.Phone, lang, tz)
	p, err := scanPerson(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrEmailTaken
		}
		return nil, err
	}
	return p, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Person, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
		FROM core_persons WHERE id = $1
	`, id)
	p, err := scanPerson(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (*Person, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
		FROM core_persons WHERE email = $1
	`, email)
	p, err := scanPerson(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repository) List(ctx context.Context, limit, offset int) ([]*Person, int64, error) {
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM core_persons`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
		FROM core_persons
		ORDER BY id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []*Person
	for rows.Next() {
		p, err := scanPerson(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Person, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE core_persons SET
			full_name  = COALESCE($2, full_name),
			email      = COALESCE($3, email),
			phone      = COALESCE($4, phone),
			avatar_url = COALESCE($5, avatar_url),
			lang       = COALESCE($6, lang),
			timezone   = COALESCE($7, timezone),
			active     = COALESCE($8, active),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
	`, id, in.FullName, in.Email, in.Phone, in.AvatarURL, in.Lang, in.Timezone, in.Active)
	p, err := scanPerson(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrEmailTaken
		}
	}
	return p, err
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM core_persons WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPerson(r rowScanner) (*Person, error) {
	var p Person
	err := r.Scan(
		&p.ID, &p.FullName, &p.Email, &p.Phone, &p.AvatarURL,
		&p.Lang, &p.Timezone, &p.Active, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}
```

- [ ] **Step 4: Write integration test**

Write to `internal/modules/core/person/repository_int_test.go`:
```go
//go:build integration

package person_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/person"
	"dms-2/internal/platform/testdb"
)

func TestRepository_CreateGetList(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := person.NewRepository(pool)

	p, err := repo.Create(ctx, person.CreateInput{
		FullName: "Andi Wijaya", Email: "andi@example.com",
	})
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "andi@example.com", p.Email)

	got, err := repo.Get(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, "Andi Wijaya", got.FullName)

	list, total, err := repo.List(ctx, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, list, 1)
}

func TestRepository_Create_DuplicateEmail(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := person.NewRepository(pool)

	_, err := repo.Create(ctx, person.CreateInput{FullName: "A", Email: "dup@x.com"})
	require.NoError(t, err)
	_, err = repo.Create(ctx, person.CreateInput{FullName: "B", Email: "dup@x.com"})
	assert.ErrorIs(t, err, person.ErrEmailTaken)
}
```

- [ ] **Step 5: Run unit-only build to confirm compiles**

```powershell
go build ./internal/modules/core/person/
```
Expected: clean.

(Integration test will run once `testdb` helper exists — Task 19.)

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/core/person go.mod go.sum
git commit -m "feat(core/person): model and CRUD repository"
```

---

### Task 19: `platform/testdb` — testcontainers helper for integration tests

**Files:**
- Create: `internal/platform/testdb/testdb.go`

- [ ] **Step 1: Implement testdb helper**

Write to `internal/platform/testdb/testdb.go`:
```go
// Package testdb spins up a fresh Postgres via testcontainers-go for each
// integration test package, runs all registered modules' migrations, and
// returns a connection pool.
package testdb

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	pgtc "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"dms-2/internal/platform/log"
	"dms-2/internal/platform/modulekit"

	_ "dms-2/internal/modules/core" // register core module
)

// New starts a Postgres container, runs all registered module migrations, and
// returns the pool. The container is automatically terminated at test end.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	pg, err := pgtc.Run(ctx, "postgres:16-alpine",
		pgtc.WithDatabase("test"),
		pgtc.WithUsername("test"),
		pgtc.WithPassword("test"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(60*time.Second)),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pg.Terminate(ctx) })

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	logger := log.New("test")
	require.NoError(t, modulekit.EnsureMigrationsTable(ctx, pool))
	for _, m := range modulekit.Default.All() {
		require.NoError(t, modulekit.RunMigrations(ctx, pool, m), "migrate "+m.Name())
	}
	_ = logger
	return pool
}
```

- [ ] **Step 2: Build**

```powershell
go build ./internal/platform/testdb/
```
Expected: clean.

- [ ] **Step 3: Run the integration test we wrote earlier**

```powershell
go test -tags=integration ./internal/modules/core/person/ -v
```
Expected: PASS both `TestRepository_*` tests (docker must be running).

- [ ] **Step 4: Commit**

```powershell
git add internal/platform/testdb go.mod go.sum
git commit -m "feat(testdb): testcontainers helper with module migrations"
```

---

### Task 20: `core/person` — service layer with validation

**Files:**
- Create: `internal/modules/core/person/service.go`
- Create: `internal/modules/core/person/service_test.go`

- [ ] **Step 1: Install validator**

```powershell
go get github.com/go-playground/validator/v10
```

- [ ] **Step 2: Write tests**

Write to `internal/modules/core/person/service_test.go`:
```go
package person

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct {
	created []CreateInput
	people  map[int64]*Person
	emails  map[string]int64
	nextID  int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{people: map[int64]*Person{}, emails: map[string]int64{}, nextID: 1}
}

func (f *fakeRepo) Create(_ context.Context, in CreateInput) (*Person, error) {
	if _, ok := f.emails[in.Email]; ok {
		return nil, ErrEmailTaken
	}
	p := &Person{ID: f.nextID, FullName: in.FullName, Email: in.Email, Lang: "id", Timezone: "Asia/Jakarta", Active: true}
	f.people[p.ID] = p
	f.emails[p.Email] = p.ID
	f.created = append(f.created, in)
	f.nextID++
	return p, nil
}

func (f *fakeRepo) Get(_ context.Context, id int64) (*Person, error) {
	if p, ok := f.people[id]; ok {
		return p, nil
	}
	return nil, ErrNotFound
}
func (f *fakeRepo) GetByEmail(_ context.Context, email string) (*Person, error) {
	if id, ok := f.emails[email]; ok {
		return f.people[id], nil
	}
	return nil, ErrNotFound
}
func (f *fakeRepo) List(_ context.Context, limit, offset int) ([]*Person, int64, error) {
	var out []*Person
	for _, p := range f.people {
		out = append(out, p)
	}
	return out, int64(len(out)), nil
}
func (f *fakeRepo) Update(_ context.Context, id int64, _ UpdateInput) (*Person, error) {
	if p, ok := f.people[id]; ok {
		return p, nil
	}
	return nil, ErrNotFound
}
func (f *fakeRepo) Delete(_ context.Context, id int64) error {
	if _, ok := f.people[id]; !ok {
		return ErrNotFound
	}
	delete(f.people, id)
	return nil
}

func TestService_Create_ValidatesInput(t *testing.T) {
	svc := NewService(newFakeRepo())
	_, err := svc.Create(context.Background(), CreateInput{FullName: "x", Email: "not-an-email"})
	require.Error(t, err)
	var vErr *ValidationError
	assert.True(t, errors.As(err, &vErr))
}

func TestService_Create_Success(t *testing.T) {
	svc := NewService(newFakeRepo())
	p, err := svc.Create(context.Background(), CreateInput{FullName: "Andi", Email: "andi@x.com"})
	require.NoError(t, err)
	assert.Equal(t, "andi@x.com", p.Email)
}

func TestService_Create_DuplicateEmailPropagates(t *testing.T) {
	repo := newFakeRepo()
	_, _ = repo.Create(context.Background(), CreateInput{FullName: "A", Email: "dup@x.com"})
	svc := NewService(repo)
	_, err := svc.Create(context.Background(), CreateInput{FullName: "B", Email: "dup@x.com"})
	assert.ErrorIs(t, err, ErrEmailTaken)
}
```

- [ ] **Step 3: Implement service**

Write to `internal/modules/core/person/service.go`:
```go
package person

import (
	"context"
	"fmt"

	"github.com/go-playground/validator/v10"
)

// RepositoryAPI is the minimum the service needs from a repository.
type RepositoryAPI interface {
	Create(ctx context.Context, in CreateInput) (*Person, error)
	Get(ctx context.Context, id int64) (*Person, error)
	GetByEmail(ctx context.Context, email string) (*Person, error)
	List(ctx context.Context, limit, offset int) ([]*Person, int64, error)
	Update(ctx context.Context, id int64, in UpdateInput) (*Person, error)
	Delete(ctx context.Context, id int64) error
}

type Service struct {
	repo RepositoryAPI
	v    *validator.Validate
}

func NewService(repo RepositoryAPI) *Service {
	return &Service{repo: repo, v: validator.New(validator.WithRequiredStructEnabled())}
}

type ValidationError struct {
	Fields map[string][]string
}

func (e *ValidationError) Error() string { return "validation failed" }

func (s *Service) Create(ctx context.Context, in CreateInput) (*Person, error) {
	if err := s.v.Struct(in); err != nil {
		return nil, toValidationError(err)
	}
	return s.repo.Create(ctx, in)
}

func (s *Service) Get(ctx context.Context, id int64) (*Person, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) List(ctx context.Context, page, pageSize int) ([]*Person, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return s.repo.List(ctx, pageSize, (page-1)*pageSize)
}

func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*Person, error) {
	if err := s.v.Struct(in); err != nil {
		return nil, toValidationError(err)
	}
	return s.repo.Update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

func toValidationError(err error) *ValidationError {
	fields := map[string][]string{}
	if vErrs, ok := err.(validator.ValidationErrors); ok {
		for _, fe := range vErrs {
			fields[fe.Field()] = append(fields[fe.Field()], fmt.Sprintf("rule: %s", fe.Tag()))
		}
	}
	return &ValidationError{Fields: fields}
}
```

- [ ] **Step 4: Run tests**

```powershell
go test ./internal/modules/core/person/ -v -run TestService
```
Expected: PASS all three.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/core/person go.mod go.sum
git commit -m "feat(core/person): service layer with validation"
```

---

### Task 21: `core/person` — HTTP handler

**Files:**
- Create: `internal/modules/core/person/handler.go`
- Create: `internal/modules/core/person/handler_test.go`

- [ ] **Step 1: Write tests**

Write to `internal/modules/core/person/handler_test.go`:
```go
package person

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newHandlerWithRepo(t *testing.T) (chi.Router, *fakeRepo) {
	repo := newFakeRepo()
	svc := NewService(repo)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.Mount(r)
	return r, repo
}

func TestHandler_Create_Success(t *testing.T) {
	r, _ := newHandlerWithRepo(t)
	body, _ := json.Marshal(CreateInput{FullName: "Andi", Email: "andi@x.com"})
	req := httptest.NewRequest("POST", "/persons", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusCreated, rec.Code)
	var resp struct {
		Data Person `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "andi@x.com", resp.Data.Email)
}

func TestHandler_Create_ValidationError(t *testing.T) {
	r, _ := newHandlerWithRepo(t)
	body, _ := json.Marshal(CreateInput{FullName: "x", Email: "not-email"})
	req := httptest.NewRequest("POST", "/persons", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestHandler_Get_NotFound(t *testing.T) {
	r, _ := newHandlerWithRepo(t)
	req := httptest.NewRequest("GET", "/persons/99", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandler_List_ReturnsMeta(t *testing.T) {
	r, repo := newHandlerWithRepo(t)
	_, _ = repo.Create(context.Background(), CreateInput{FullName: "A", Email: "a@x.com"})
	_, _ = repo.Create(context.Background(), CreateInput{FullName: "B", Email: "b@x.com"})

	req := httptest.NewRequest("GET", "/persons?page=1&page_size=10", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, 200, rec.Code)
	var resp struct {
		Data []Person       `json:"data"`
		Meta map[string]int `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, 2, resp.Meta["total"])
}

var _ = strconv.Itoa
```

- [ ] **Step 2: Implement handler**

Write to `internal/modules/core/person/handler.go`:
```go
package person

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Mount(r chi.Router) {
	r.Route("/persons", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Get("/{id}", h.get)
		r.Patch("/{id}", h.update)
		r.Delete("/{id}", h.delete)
	})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON"))
		return
	}
	p, err := h.svc.Create(r.Context(), in)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, response{Data: p})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	p, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, response{Data: p})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	list, total, err := h.svc.List(r.Context(), page, pageSize)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	writeJSON(w, http.StatusOK, response{
		Data: list,
		Meta: map[string]int{
			"page":        page,
			"page_size":   pageSize,
			"total":       int(total),
			"total_pages": (int(total) + pageSize - 1) / pageSize,
		},
	})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON"))
		return
	}
	p, err := h.svc.Update(r.Context(), id, in)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, response{Data: p})
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type response struct {
	Data any            `json:"data,omitempty"`
	Meta map[string]int `json:"meta,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *ValidationError
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("person"))
	case errors.Is(err, ErrEmailTaken):
		apierror.Write(w, r, apierror.Conflict("email already in use"))
	case errors.As(err, &vErr):
		apierror.Write(w, r, apierror.Validation("input tidak valid", vErr.Fields))
	default:
		apierror.Write(w, r, apierror.Internal(err))
	}
}
```

- [ ] **Step 3: Run tests**

```powershell
go test ./internal/modules/core/person/ -v -run TestHandler
```
Expected: PASS all four.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/core/person
git commit -m "feat(core/person): HTTP handler with REST endpoints"
```

---

## Identity — User

### Task 22: `core/user` — model, repository, service

**Files:**
- Create: `internal/modules/core/user/model.go`
- Create: `internal/modules/core/user/repository.go`
- Create: `internal/modules/core/user/service.go`
- Create: `internal/modules/core/user/service_test.go`

- [ ] **Step 1: Write model**

Write to `internal/modules/core/user/model.go`:
```go
package user

import "time"

type User struct {
	ID                  int64
	PersonID            int64
	Username            string
	PasswordHash        string
	Active              bool
	MustChangePassword  bool
	LastLoginAt         *time.Time
	FailedAttempts      int
	LockedUntil         *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// PublicView strips secrets — what gets serialized to API responses.
type PublicView struct {
	ID                  int64      `json:"id"`
	PersonID            int64      `json:"person_id"`
	Username            string     `json:"username"`
	Active              bool       `json:"active"`
	MustChangePassword  bool       `json:"must_change_password"`
	LastLoginAt         *time.Time `json:"last_login_at,omitempty"`
}

func (u *User) Public() PublicView {
	return PublicView{
		ID: u.ID, PersonID: u.PersonID, Username: u.Username,
		Active: u.Active, MustChangePassword: u.MustChangePassword,
		LastLoginAt: u.LastLoginAt,
	}
}

type CreateInput struct {
	PersonID int64  `validate:"required"`
	Username string `validate:"required,min=3,max=64,alphanumunicode"`
	Password string `validate:"required,min=10,max=128"`
}
```

- [ ] **Step 2: Write repository**

Write to `internal/modules/core/user/repository.go`:
```go
package user

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound        = errors.New("user: not found")
	ErrUsernameTaken   = errors.New("user: username already in use")
	ErrPersonHasUser   = errors.New("user: person already has a user")
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, personID int64, username, passwordHash string) (*User, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO core_users (person_id, username, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, person_id, username, password_hash, active, must_change_password,
		          last_login_at, failed_attempts, locked_until, created_at, updated_at
	`, personID, username, passwordHash)
	u, err := scanUser(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "core_users_username_key" {
				return nil, ErrUsernameTaken
			}
			if pgErr.ConstraintName == "core_users_person_id_key" {
				return nil, ErrPersonHasUser
			}
		}
		return nil, err
	}
	return u, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*User, error) {
	return r.queryOne(ctx, `WHERE id = $1`, id)
}
func (r *Repository) GetByUsername(ctx context.Context, username string) (*User, error) {
	return r.queryOne(ctx, `WHERE username = $1`, username)
}

func (r *Repository) queryOne(ctx context.Context, where string, args ...any) (*User, error) {
	q := `SELECT id, person_id, username, password_hash, active, must_change_password,
	             last_login_at, failed_attempts, locked_until, created_at, updated_at
	      FROM core_users ` + where
	row := r.db.QueryRow(ctx, q, args...)
	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *Repository) UpdatePasswordHash(ctx context.Context, id int64, hash string, mustChange bool) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE core_users SET password_hash=$2, must_change_password=$3, updated_at=NOW()
		WHERE id=$1
	`, id, hash, mustChange)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) RecordLoginSuccess(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE core_users SET last_login_at=NOW(), failed_attempts=0, locked_until=NULL
		WHERE id=$1`, id)
	return err
}

func (r *Repository) RecordLoginFailure(ctx context.Context, id int64, maxAttempts int, lockoutMin int) error {
	_, err := r.db.Exec(ctx, `
		UPDATE core_users SET
			failed_attempts = failed_attempts + 1,
			locked_until = CASE WHEN failed_attempts + 1 >= $2 THEN NOW() + ($3 || ' minutes')::INTERVAL ELSE locked_until END
		WHERE id=$1`, id, maxAttempts, lockoutMin)
	return err
}

func (r *Repository) SetActive(ctx context.Context, id int64, active bool) error {
	tag, err := r.db.Exec(ctx, `UPDATE core_users SET active=$2, updated_at=NOW() WHERE id=$1`, id, active)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) List(ctx context.Context, limit, offset int) ([]*User, int64, error) {
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM core_users`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, person_id, username, password_hash, active, must_change_password,
		       last_login_at, failed_attempts, locked_until, created_at, updated_at
		FROM core_users ORDER BY id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM core_users WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface{ Scan(dest ...any) error }

func scanUser(r rowScanner) (*User, error) {
	var u User
	err := r.Scan(&u.ID, &u.PersonID, &u.Username, &u.PasswordHash, &u.Active,
		&u.MustChangePassword, &u.LastLoginAt, &u.FailedAttempts, &u.LockedUntil,
		&u.CreatedAt, &u.UpdatedAt)
	return &u, err
}

var _ time.Time
```

- [ ] **Step 3: Write service**

Write to `internal/modules/core/user/service.go`:
```go
package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/platform/crypto"
)

type RepositoryAPI interface {
	Create(ctx context.Context, personID int64, username, passwordHash string) (*User, error)
	Get(ctx context.Context, id int64) (*User, error)
	GetByUsername(ctx context.Context, username string) (*User, error)
	UpdatePasswordHash(ctx context.Context, id int64, hash string, mustChange bool) error
	List(ctx context.Context, limit, offset int) ([]*User, int64, error)
	SetActive(ctx context.Context, id int64, active bool) error
	Delete(ctx context.Context, id int64) error
}

type Service struct {
	repo RepositoryAPI
	v    *validator.Validate
}

func NewService(repo RepositoryAPI) *Service {
	return &Service{repo: repo, v: validator.New(validator.WithRequiredStructEnabled())}
}

type ValidationError struct{ Fields map[string][]string }

func (e *ValidationError) Error() string { return "validation failed" }

func (s *Service) Create(ctx context.Context, in CreateInput) (*User, error) {
	if err := s.v.Struct(in); err != nil {
		return nil, toValidationError(err)
	}
	hash, err := crypto.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, in.PersonID, in.Username, hash)
}

func (s *Service) Get(ctx context.Context, id int64) (*User, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) List(ctx context.Context, page, pageSize int) ([]*User, int64, error) {
	if page < 1 { page = 1 }
	if pageSize < 1 || pageSize > 100 { pageSize = 20 }
	return s.repo.List(ctx, pageSize, (page-1)*pageSize)
}

func (s *Service) Activate(ctx context.Context, id int64)   error { return s.repo.SetActive(ctx, id, true) }
func (s *Service) Deactivate(ctx context.Context, id int64) error { return s.repo.SetActive(ctx, id, false) }
func (s *Service) Delete(ctx context.Context, id int64)     error { return s.repo.Delete(ctx, id) }

func toValidationError(err error) *ValidationError {
	fields := map[string][]string{}
	if vErrs := (validator.ValidationErrors)(nil); errors.As(err, &vErrs) {
		for _, fe := range vErrs {
			fields[fe.Field()] = append(fields[fe.Field()], fmt.Sprintf("rule: %s", fe.Tag()))
		}
	}
	return &ValidationError{Fields: fields}
}
```

- [ ] **Step 4: Write service tests with a fake repo**

Write to `internal/modules/core/user/service_test.go`:
```go
package user

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct {
	users    map[int64]*User
	username map[string]int64
	nextID   int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{users: map[int64]*User{}, username: map[string]int64{}, nextID: 1}
}

func (f *fakeRepo) Create(_ context.Context, personID int64, username, hash string) (*User, error) {
	if _, ok := f.username[username]; ok {
		return nil, ErrUsernameTaken
	}
	u := &User{ID: f.nextID, PersonID: personID, Username: username, PasswordHash: hash, Active: true}
	f.users[u.ID] = u
	f.username[username] = u.ID
	f.nextID++
	return u, nil
}
func (f *fakeRepo) Get(_ context.Context, id int64) (*User, error) {
	if u, ok := f.users[id]; ok { return u, nil }
	return nil, ErrNotFound
}
func (f *fakeRepo) GetByUsername(_ context.Context, username string) (*User, error) {
	if id, ok := f.username[username]; ok { return f.users[id], nil }
	return nil, ErrNotFound
}
func (f *fakeRepo) UpdatePasswordHash(_ context.Context, id int64, hash string, mustChange bool) error {
	u, ok := f.users[id]
	if !ok { return ErrNotFound }
	u.PasswordHash = hash; u.MustChangePassword = mustChange
	return nil
}
func (f *fakeRepo) List(_ context.Context, limit, offset int) ([]*User, int64, error) {
	var out []*User; for _, u := range f.users { out = append(out, u) }
	return out, int64(len(out)), nil
}
func (f *fakeRepo) SetActive(_ context.Context, id int64, active bool) error {
	u, ok := f.users[id]; if !ok { return ErrNotFound }
	u.Active = active; return nil
}
func (f *fakeRepo) Delete(_ context.Context, id int64) error {
	if _, ok := f.users[id]; !ok { return ErrNotFound }
	delete(f.users, id); return nil
}

func TestUserService_Create_PasswordHashed(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	u, err := svc.Create(context.Background(), CreateInput{PersonID: 1, Username: "andi", Password: "longenoughpw"})
	require.NoError(t, err)
	assert.NotEqual(t, "longenoughpw", u.PasswordHash)
	assert.NotEmpty(t, u.PasswordHash)
}

func TestUserService_Create_ValidationError(t *testing.T) {
	svc := NewService(newFakeRepo())
	_, err := svc.Create(context.Background(), CreateInput{PersonID: 1, Username: "ab", Password: "short"})
	var vErr *ValidationError
	assert.True(t, errors.As(err, &vErr))
}
```

- [ ] **Step 5: Run tests**

```powershell
go test ./internal/modules/core/user/ -v
```
Expected: PASS.

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/core/user
git commit -m "feat(core/user): model, repository, service with validation"
```

---

### Task 23: `core/user` — HTTP handler

**Files:**
- Create: `internal/modules/core/user/handler.go`
- Create: `internal/modules/core/user/handler_test.go`

- [ ] **Step 1: Write tests**

Write to `internal/modules/core/user/handler_test.go`:
```go
package user

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mountHandler(t *testing.T) (chi.Router, *fakeRepo) {
	repo := newFakeRepo()
	h := NewHandler(NewService(repo))
	r := chi.NewRouter()
	h.Mount(r)
	return r, repo
}

func TestUserHandler_Create(t *testing.T) {
	r, _ := mountHandler(t)
	body, _ := json.Marshal(CreateInput{PersonID: 1, Username: "andi", Password: "longenoughpw"})
	req := httptest.NewRequest("POST", "/users", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusCreated, rec.Code)

	var resp struct{ Data PublicView }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "andi", resp.Data.Username)
}

func TestUserHandler_Create_DuplicateReturns409(t *testing.T) {
	r, repo := mountHandler(t)
	_, _ = repo.Create(nil, 1, "andi", "h")
	body, _ := json.Marshal(CreateInput{PersonID: 1, Username: "andi", Password: "longenoughpw"})
	req := httptest.NewRequest("POST", "/users", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)
}
```

- [ ] **Step 2: Implement handler**

Write to `internal/modules/core/user/handler.go`:
```go
package user

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Mount(r chi.Router) {
	r.Route("/users", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Get("/{id}", h.get)
		r.Patch("/{id}/activate", h.activate)
		r.Patch("/{id}/deactivate", h.deactivate)
		r.Delete("/{id}", h.delete)
	})
}

type listResponse struct {
	Data []PublicView   `json:"data"`
	Meta map[string]int `json:"meta"`
}

type detailResponse struct {
	Data PublicView `json:"data"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON"))
		return
	}
	u, err := h.svc.Create(r.Context(), in)
	if err != nil {
		mapErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, detailResponse{Data: u.Public()})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id := parseID(w, r)
	if id == 0 { return }
	u, err := h.svc.Get(r.Context(), id)
	if err != nil { mapErr(w, r, err); return }
	writeJSON(w, 200, detailResponse{Data: u.Public()})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	list, total, err := h.svc.List(r.Context(), page, pageSize)
	if err != nil { mapErr(w, r, err); return }
	if page < 1 { page = 1 }
	if pageSize < 1 || pageSize > 100 { pageSize = 20 }
	publics := make([]PublicView, len(list))
	for i, u := range list { publics[i] = u.Public() }
	writeJSON(w, 200, listResponse{
		Data: publics,
		Meta: map[string]int{
			"page": page, "page_size": pageSize, "total": int(total),
			"total_pages": (int(total) + pageSize - 1) / pageSize,
		},
	})
}

func (h *Handler) activate(w http.ResponseWriter, r *http.Request) {
	id := parseID(w, r); if id == 0 { return }
	if err := h.svc.Activate(r.Context(), id); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) {
	id := parseID(w, r); if id == 0 { return }
	if err := h.svc.Deactivate(r.Context(), id); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id := parseID(w, r); if id == 0 { return }
	if err := h.svc.Delete(r.Context(), id); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(http.StatusNoContent)
}

func parseID(w http.ResponseWriter, r *http.Request) int64 {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid id"))
		return 0
	}
	return id
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *ValidationError
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("user"))
	case errors.Is(err, ErrUsernameTaken):
		apierror.Write(w, r, apierror.Conflict("username already in use"))
	case errors.Is(err, ErrPersonHasUser):
		apierror.Write(w, r, apierror.Conflict("person already has a user"))
	case errors.As(err, &vErr):
		apierror.Write(w, r, apierror.Validation("input tidak valid", vErr.Fields))
	default:
		apierror.Write(w, r, apierror.Internal(err))
	}
}
```

- [ ] **Step 3: Run tests**

```powershell
go test ./internal/modules/core/user/ -v
```
Expected: PASS.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/core/user
git commit -m "feat(core/user): HTTP handler with create/get/list/activate/deactivate/delete"
```

---

## Sessions

### Task 24: `core/session` — model and repository

**Files:**
- Create: `internal/modules/core/session/model.go`
- Create: `internal/modules/core/session/repository.go`

- [ ] **Step 1: Define model**

Write to `internal/modules/core/session/model.go`:
```go
package session

import (
	"net"
	"time"
)

type Session struct {
	ID          []byte // 32 random bytes
	UserID      int64
	UserAgent   *string
	IPAddress   *net.IP
	CreatedAt   time.Time
	LastSeenAt  time.Time
	ExpiresAt   time.Time
	RevokedAt   *time.Time
}

func (s *Session) IsActive(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt)
}
```

- [ ] **Step 2: Write repository**

Write to `internal/modules/core/session/repository.go`:
```go
package session

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("session: not found")

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, id []byte, userID int64, ua string, ip net.IP, ttl time.Duration) (*Session, error) {
	expires := time.Now().Add(ttl)
	var uaArg any = ua
	if ua == "" { uaArg = nil }
	var ipArg any = ip.String()
	if ip == nil { ipArg = nil }
	row := r.db.QueryRow(ctx, `
		INSERT INTO core_sessions (id, user_id, user_agent, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, user_id, user_agent, ip_address, created_at, last_seen_at, expires_at, revoked_at
	`, id, userID, uaArg, ipArg, expires)
	return scan(row)
}

func (r *Repository) Get(ctx context.Context, id []byte) (*Session, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, user_id, user_agent, ip_address, created_at, last_seen_at, expires_at, revoked_at
		FROM core_sessions WHERE id=$1
	`, id)
	s, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

// TouchSeen updates last_seen_at if more than 60s have passed (cheap throttle).
func (r *Repository) TouchSeen(ctx context.Context, id []byte) error {
	_, err := r.db.Exec(ctx, `
		UPDATE core_sessions SET last_seen_at = NOW()
		WHERE id=$1 AND last_seen_at < NOW() - INTERVAL '60 seconds'
	`, id)
	return err
}

func (r *Repository) Revoke(ctx context.Context, id []byte) error {
	_, err := r.db.Exec(ctx, `UPDATE core_sessions SET revoked_at = NOW() WHERE id=$1 AND revoked_at IS NULL`, id)
	return err
}

func (r *Repository) RevokeAllForUser(ctx context.Context, userID int64) error {
	_, err := r.db.Exec(ctx, `UPDATE core_sessions SET revoked_at = NOW() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
	return err
}

func (r *Repository) ListForUser(ctx context.Context, userID int64) ([]*Session, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, user_id, user_agent, ip_address, created_at, last_seen_at, expires_at, revoked_at
		FROM core_sessions WHERE user_id=$1 ORDER BY created_at DESC
	`, userID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Session
	for rows.Next() {
		s, err := scan(rows); if err != nil { return nil, err }
		out = append(out, s)
	}
	return out, rows.Err()
}

type rowScanner interface{ Scan(...any) error }

func scan(r rowScanner) (*Session, error) {
	var s Session
	var ipStr *string
	err := r.Scan(&s.ID, &s.UserID, &s.UserAgent, &ipStr, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.RevokedAt)
	if err != nil { return nil, err }
	if ipStr != nil {
		ip := net.ParseIP(*ipStr)
		s.IPAddress = &ip
	}
	return &s, nil
}
```

- [ ] **Step 3: Build**

```powershell
go build ./internal/modules/core/session/
```
Expected: clean.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/core/session
git commit -m "feat(core/session): model and repository for Postgres-backed sessions"
```

---

## Auth

### Task 25: `core/auth` — login service

**Files:**
- Create: `internal/modules/core/auth/service.go`
- Create: `internal/modules/core/auth/service_test.go`

- [ ] **Step 1: Write service tests**

Write to `internal/modules/core/auth/service_test.go`:
```go
package auth

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/crypto"
)

type fakeUserRepo struct {
	user *user.User
	failed int
	locked bool
}

func (f *fakeUserRepo) GetByUsername(_ context.Context, _ string) (*user.User, error) {
	if f.user == nil { return nil, user.ErrNotFound }
	return f.user, nil
}
func (f *fakeUserRepo) RecordLoginSuccess(_ context.Context, _ int64) error { return nil }
func (f *fakeUserRepo) RecordLoginFailure(_ context.Context, _ int64, _ int, _ int) error {
	f.failed++; return nil
}

type fakeSessionRepo struct {
	created bool
	id      []byte
}

func (f *fakeSessionRepo) Create(_ context.Context, id []byte, _ int64, _ string, _ net.IP, _ time.Duration) (*session.Session, error) {
	f.created = true; f.id = id
	return &session.Session{ID: id, UserID: 1, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func mkUser(t *testing.T, password string) *user.User {
	hash, err := crypto.HashPassword(password)
	require.NoError(t, err)
	return &user.User{ID: 1, Username: "andi", PasswordHash: hash, Active: true}
}

func TestLogin_Success(t *testing.T) {
	uRepo := &fakeUserRepo{user: mkUser(t, "longenoughpw")}
	sRepo := &fakeSessionRepo{}
	svc := NewService(uRepo, sRepo, ServiceConfig{
		AbsoluteTimeout: time.Hour, MaxFailedAttempts: 5, LockoutMinutes: 15,
	})
	res, err := svc.Login(context.Background(), "andi", "longenoughpw", "agent", nil)
	require.NoError(t, err)
	assert.True(t, sRepo.created)
	assert.NotEmpty(t, res.SessionID)
}

func TestLogin_BadPassword(t *testing.T) {
	uRepo := &fakeUserRepo{user: mkUser(t, "longenoughpw")}
	sRepo := &fakeSessionRepo{}
	svc := NewService(uRepo, sRepo, ServiceConfig{AbsoluteTimeout: time.Hour, MaxFailedAttempts: 5, LockoutMinutes: 15})
	_, err := svc.Login(context.Background(), "andi", "wrong", "", nil)
	assert.ErrorIs(t, err, ErrInvalidCredentials)
	assert.Equal(t, 1, uRepo.failed)
}

func TestLogin_UserNotFoundReturnsGeneric(t *testing.T) {
	svc := NewService(&fakeUserRepo{}, &fakeSessionRepo{}, ServiceConfig{AbsoluteTimeout: time.Hour})
	_, err := svc.Login(context.Background(), "nobody", "x", "", nil)
	assert.True(t, errors.Is(err, ErrInvalidCredentials))
}

func TestLogin_LockedReturnsLocked(t *testing.T) {
	u := mkUser(t, "longenoughpw")
	until := time.Now().Add(15 * time.Minute)
	u.LockedUntil = &until
	svc := NewService(&fakeUserRepo{user: u}, &fakeSessionRepo{}, ServiceConfig{AbsoluteTimeout: time.Hour})
	_, err := svc.Login(context.Background(), "andi", "longenoughpw", "", nil)
	assert.ErrorIs(t, err, ErrLocked)
}

func TestLogin_InactiveReturnsInactive(t *testing.T) {
	u := mkUser(t, "longenoughpw"); u.Active = false
	svc := NewService(&fakeUserRepo{user: u}, &fakeSessionRepo{}, ServiceConfig{AbsoluteTimeout: time.Hour})
	_, err := svc.Login(context.Background(), "andi", "longenoughpw", "", nil)
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}
```

- [ ] **Step 2: Implement service**

Write to `internal/modules/core/auth/service.go`:
```go
// Package auth orchestrates login, logout, password reset, and password change.
package auth

import (
	"context"
	"errors"
	"net"
	"time"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/crypto"
)

var (
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrLocked             = errors.New("auth: account locked")
)

type UserRepoAPI interface {
	GetByUsername(ctx context.Context, username string) (*user.User, error)
	RecordLoginSuccess(ctx context.Context, id int64) error
	RecordLoginFailure(ctx context.Context, id int64, maxAttempts, lockoutMin int) error
}

type SessionRepoAPI interface {
	Create(ctx context.Context, id []byte, userID int64, ua string, ip net.IP, ttl time.Duration) (*session.Session, error)
}

type ServiceConfig struct {
	AbsoluteTimeout    time.Duration
	MaxFailedAttempts  int
	LockoutMinutes     int
}

type Service struct {
	users    UserRepoAPI
	sessions SessionRepoAPI
	cfg      ServiceConfig
}

func NewService(u UserRepoAPI, s SessionRepoAPI, cfg ServiceConfig) *Service {
	return &Service{users: u, sessions: s, cfg: cfg}
}

type LoginResult struct {
	UserID             int64
	SessionID          []byte
	MustChangePassword bool
}

func (s *Service) Login(ctx context.Context, username, password, ua string, ip net.IP) (*LoginResult, error) {
	u, err := s.users.GetByUsername(ctx, username)
	if err != nil {
		// Always run a dummy bcrypt to avoid timing oracle on username
		_ = crypto.VerifyPassword("$2a$12$abcdefghijklmnopqrstuv", password)
		return nil, ErrInvalidCredentials
	}
	if u.LockedUntil != nil && time.Now().Before(*u.LockedUntil) {
		return nil, ErrLocked
	}
	if !u.Active {
		return nil, ErrInvalidCredentials
	}
	if !crypto.VerifyPassword(u.PasswordHash, password) {
		_ = s.users.RecordLoginFailure(ctx, u.ID, s.cfg.MaxFailedAttempts, s.cfg.LockoutMinutes)
		return nil, ErrInvalidCredentials
	}

	sid, err := crypto.RandomBytes(32)
	if err != nil {
		return nil, err
	}
	if _, err := s.sessions.Create(ctx, sid, u.ID, ua, ip, s.cfg.AbsoluteTimeout); err != nil {
		return nil, err
	}
	_ = s.users.RecordLoginSuccess(ctx, u.ID)

	return &LoginResult{UserID: u.ID, SessionID: sid, MustChangePassword: u.MustChangePassword}, nil
}
```

- [ ] **Step 3: Run tests**

```powershell
go test ./internal/modules/core/auth/ -v
```
Expected: PASS all five.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/core/auth
git commit -m "feat(core/auth): login service with brute-force protection"
```

---

### Task 26: `core/auth` — logout, change password, admin reset password

**Files:**
- Modify: `internal/modules/core/auth/service.go` (append)
- Create: `internal/modules/core/auth/password_test.go`

- [ ] **Step 1: Write password tests**

Write to `internal/modules/core/auth/password_test.go`:
```go
package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/crypto"
)

type fakeUserRepoExt struct {
	*fakeUserRepo
	updatedHash       string
	updatedMustChange bool
}

func (f *fakeUserRepoExt) Get(_ context.Context, _ int64) (*user.User, error) {
	return f.user, nil
}
func (f *fakeUserRepoExt) UpdatePasswordHash(_ context.Context, _ int64, hash string, mustChange bool) error {
	f.updatedHash = hash; f.updatedMustChange = mustChange; return nil
}

type fakeSessionRepoExt struct {
	*fakeSessionRepo
	revokedUser int64
}

func (f *fakeSessionRepoExt) RevokeAllForUser(_ context.Context, uid int64) error {
	f.revokedUser = uid; return nil
}

func mkExt(t *testing.T, pwd string) (*fakeUserRepoExt, *fakeSessionRepoExt, *Service) {
	uRepo := &fakeUserRepoExt{fakeUserRepo: &fakeUserRepo{user: mkUser(t, pwd)}}
	sRepo := &fakeSessionRepoExt{fakeSessionRepo: &fakeSessionRepo{}}
	svc := NewService(uRepo, sRepo, ServiceConfig{})
	svc.passwords = NewPasswordOps(uRepo, sRepo)
	return uRepo, sRepo, svc
}

func TestChangePassword_Success(t *testing.T) {
	uRepo, sRepo, svc := mkExt(t, "currentpw1")
	err := svc.ChangePassword(context.Background(), 1, "currentpw1", "newpassword1")
	require.NoError(t, err)
	assert.True(t, crypto.VerifyPassword(uRepo.updatedHash, "newpassword1"))
	assert.False(t, uRepo.updatedMustChange)
	assert.Equal(t, int64(1), sRepo.revokedUser)
}

func TestChangePassword_WrongCurrent(t *testing.T) {
	_, _, svc := mkExt(t, "currentpw1")
	err := svc.ChangePassword(context.Background(), 1, "wrong", "newpassword1")
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestResetPassword_GeneratesTemp(t *testing.T) {
	uRepo, sRepo, svc := mkExt(t, "x")
	temp, err := svc.ResetPassword(context.Background(), 1)
	require.NoError(t, err)
	assert.Len(t, temp, 12)
	assert.True(t, uRepo.updatedMustChange)
	assert.Equal(t, int64(1), sRepo.revokedUser)
}
```

- [ ] **Step 2: Implement password ops**

Append to `internal/modules/core/auth/service.go`:
```go
// ------- Password operations -------

type UserRepoPasswordAPI interface {
	UserRepoAPI
	Get(ctx context.Context, id int64) (*user.User, error)
	UpdatePasswordHash(ctx context.Context, id int64, hash string, mustChange bool) error
}

type SessionRepoExtendedAPI interface {
	SessionRepoAPI
	RevokeAllForUser(ctx context.Context, userID int64) error
}

type PasswordOps struct {
	users    UserRepoPasswordAPI
	sessions SessionRepoExtendedAPI
}

func NewPasswordOps(u UserRepoPasswordAPI, s SessionRepoExtendedAPI) *PasswordOps {
	return &PasswordOps{users: u, sessions: s}
}

func (s *Service) UsePasswordOps(p *PasswordOps) { s.passwords = p }

// passwords is the optional injection point — set via UsePasswordOps in wiring.
// Service operates without it; password endpoints will be wired separately.

func (s *Service) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	u, err := s.passwords.users.Get(ctx, userID)
	if err != nil {
		return err
	}
	if !crypto.VerifyPassword(u.PasswordHash, current) {
		return ErrInvalidCredentials
	}
	hash, err := crypto.HashPassword(next)
	if err != nil {
		return err
	}
	if err := s.passwords.users.UpdatePasswordHash(ctx, userID, hash, false); err != nil {
		return err
	}
	return s.passwords.sessions.RevokeAllForUser(ctx, userID)
}

func (s *Service) ResetPassword(ctx context.Context, userID int64) (string, error) {
	temp, err := crypto.RandomBase64URL(9) // ~12 chars in base64url
	if err != nil {
		return "", err
	}
	temp = temp[:12]
	hash, err := crypto.HashPassword(temp)
	if err != nil {
		return "", err
	}
	if err := s.passwords.users.UpdatePasswordHash(ctx, userID, hash, true); err != nil {
		return "", err
	}
	if err := s.passwords.sessions.RevokeAllForUser(ctx, userID); err != nil {
		return "", err
	}
	return temp, nil
}
```

Now add `passwords *PasswordOps` field to `Service` struct. Update `internal/modules/core/auth/service.go` struct definition:

```go
type Service struct {
	users     UserRepoAPI
	sessions  SessionRepoAPI
	cfg       ServiceConfig
	passwords *PasswordOps
}
```

- [ ] **Step 3: Run tests**

```powershell
go test ./internal/modules/core/auth/ -v
```
Expected: PASS all eight.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/core/auth
git commit -m "feat(core/auth): change-password and admin-reset-password ops"
```

---

### Task 27: `core/auth` — HTTP handler and session middleware

**Files:**
- Create: `internal/modules/core/auth/handler.go`
- Create: `internal/modules/core/auth/middleware.go`
- Create: `internal/modules/core/auth/handler_test.go`

- [ ] **Step 1: Implement handler**

Write to `internal/modules/core/auth/handler.go`:
```go
package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

const CookieName = "sid"

type Handler struct {
	svc            *Service
	cookieSecure   bool
	cookieMaxAge   int // seconds
}

func NewHandler(svc *Service, cookieSecure bool, cookieMaxAgeSec int) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure, cookieMaxAge: cookieMaxAgeSec}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Post("/login", h.login)
		r.Post("/logout", h.logout)
		r.Post("/change-password", h.changePassword)
	})
	// Admin-only reset endpoint mounted on user resource (Task 25 connects this):
	// POST /api/v1/users/{id}/reset-password — registered in core MountRoutes alongside user handler.
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	User               int64 `json:"user_id"`
	MustChangePassword bool  `json:"must_change_password"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON"))
		return
	}
	ua := r.UserAgent()
	ip := clientIP(r)
	result, err := h.svc.Login(r.Context(), req.Username, req.Password, ua, ip)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			apierror.Write(w, r, apierror.Unauthenticated())
		case errors.Is(err, ErrLocked):
			apierror.Write(w, r, apierror.Locked("account locked"))
		default:
			apierror.Write(w, r, apierror.Internal(err))
		}
		return
	}

	encoded := base64.RawURLEncoding.EncodeToString(result.SessionID)
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: encoded, Path: "/",
		HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode,
		MaxAge: h.cookieMaxAge,
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": loginResponse{User: result.UserID, MustChangePassword: result.MustChangePassword},
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(CookieName)
	if err == nil && c.Value != "" {
		if sid, err := base64.RawURLEncoding.DecodeString(c.Value); err == nil {
			_ = h.svc.passwords.sessions.(interface {
				Revoke(ctx context.Context, id []byte) error
			}).Revoke(r.Context(), sid)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

type changePasswordRequest struct {
	Current string `json:"current"`
	New     string `json:"new"`
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	uid, ok := UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	var req changePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON"))
		return
	}
	if len(req.New) < 10 {
		apierror.Write(w, r, apierror.Validation("password too short", map[string][]string{"new": {"min 10 chars"}}))
		return
	}
	if err := h.svc.ChangePassword(r.Context(), uid, req.Current, req.New); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			apierror.Write(w, r, apierror.Unauthenticated())
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func clientIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return nil
	}
	return net.ParseIP(host)
}

// Helper for handlers/middleware that need the auth service's session repo.
// MaxAge converts time.Duration to int seconds (overflow-safe for our values).
func MaxAgeSeconds(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int(d / time.Second)
}
```

- [ ] **Step 2: Implement session middleware**

Write to `internal/modules/core/auth/middleware.go`:
```go
package auth

import (
	"context"
	"encoding/base64"
	"net/http"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/platform/log"
	"dms-2/internal/shared/apierror"
)

type ctxKey int

const (
	userIDKey ctxKey = iota
	sessionIDKey
)

func WithUser(ctx context.Context, userID int64) context.Context {
	ctx = context.WithValue(ctx, userIDKey, userID)
	return log.WithUserID(ctx, userID)
}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	v, ok := ctx.Value(userIDKey).(int64)
	return v, ok
}

type SessionReaderRepoAPI interface {
	Get(ctx context.Context, id []byte) (*session.Session, error)
	TouchSeen(ctx context.Context, id []byte) error
}

// SessionReader populates the request context with user_id if a valid session
// cookie is present. It does NOT enforce authentication — that's RequireAuth's job.
func SessionReader(repo SessionReaderRepoAPI) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(CookieName)
			if err != nil || c.Value == "" {
				next.ServeHTTP(w, r)
				return
			}
			sid, err := base64.RawURLEncoding.DecodeString(c.Value)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			sess, err := repo.Get(r.Context(), sid)
			if err != nil || !sess.IsActive(timeNow()) {
				next.ServeHTTP(w, r)
				return
			}
			_ = repo.TouchSeen(r.Context(), sid)
			ctx := context.WithValue(r.Context(), sessionIDKey, sid)
			ctx = WithUser(ctx, sess.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAuth rejects unauthenticated requests with 401.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserIDFromContext(r.Context()); !ok {
			apierror.Write(w, r, apierror.Unauthenticated())
			return
		}
		next.ServeHTTP(w, r)
	})
}

// timeNow is replaceable for tests if needed.
var timeNow = func() time.Time { return time.Now() }
```

Add this import to top of file: `"time"`.

- [ ] **Step 3: Verify build**

```powershell
go build ./internal/modules/core/auth/
```

(Note: the handler.go uses a type-assertion on `h.svc.passwords.sessions` to call `Revoke`. Adjust the interface chain by adding `Revoke` to `SessionRepoExtendedAPI` if compilation fails. To keep this step clean, replace `SessionRepoExtendedAPI` in service.go with:

```go
type SessionRepoExtendedAPI interface {
	SessionRepoAPI
	RevokeAllForUser(ctx context.Context, userID int64) error
	Revoke(ctx context.Context, id []byte) error
}
```

and `handler.go` logout becomes:

```go
_ = h.svc.passwords.sessions.Revoke(r.Context(), sid)
```

without type assertion.)

- [ ] **Step 4: Final build**

```powershell
go build ./internal/modules/core/auth/
```
Expected: clean.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/core/auth
git commit -m "feat(core/auth): HTTP login/logout/change-password + session middleware"
```

---

## RBAC — Group

### Task 28: `core/group` — model, repository, service, handler

**Files:**
- Create: `internal/modules/core/group/model.go`
- Create: `internal/modules/core/group/repository.go`
- Create: `internal/modules/core/group/service.go`
- Create: `internal/modules/core/group/handler.go`
- Create: `internal/modules/core/group/repository_int_test.go` (build tag integration)

- [ ] **Step 1: Define model**

Write to `internal/modules/core/group/model.go`:
```go
package group

import "time"

type Group struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	IsSystem    bool      `json:"is_system"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateInput struct {
	Code        string  `validate:"required,min=2,max=100"`
	Name        string  `validate:"required,min=2,max=255"`
	Description *string `validate:"omitempty,max=1000"`
}

type UpdateInput struct {
	Name        *string `validate:"omitempty,min=2,max=255"`
	Description *string `validate:"omitempty,max=1000"`
}
```

- [ ] **Step 2: Implement repository**

Write to `internal/modules/core/group/repository.go`:
```go
package group

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound  = errors.New("group: not found")
	ErrCodeTaken = errors.New("group: code already used")
	ErrIsSystem  = errors.New("group: cannot modify system group")
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, in CreateInput) (*Group, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO core_groups (code, name, description) VALUES ($1,$2,$3)
		RETURNING id, code, name, description, is_system, created_at, updated_at
	`, in.Code, in.Name, in.Description)
	g, err := scan(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrCodeTaken
		}
		return nil, err
	}
	return g, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Group, error) {
	return r.queryOne(ctx, "id=$1", id)
}
func (r *Repository) GetByCode(ctx context.Context, code string) (*Group, error) {
	return r.queryOne(ctx, "code=$1", code)
}

func (r *Repository) queryOne(ctx context.Context, where string, args ...any) (*Group, error) {
	row := r.db.QueryRow(ctx,
		`SELECT id, code, name, description, is_system, created_at, updated_at FROM core_groups WHERE `+where, args...)
	g, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return g, err
}

func (r *Repository) List(ctx context.Context) ([]*Group, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, code, name, description, is_system, created_at, updated_at FROM core_groups ORDER BY code`)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Group
	for rows.Next() {
		g, err := scan(rows); if err != nil { return nil, err }
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Group, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE core_groups SET
			name        = COALESCE($2, name),
			description = COALESCE($3, description),
			updated_at  = NOW()
		WHERE id = $1
		RETURNING id, code, name, description, is_system, created_at, updated_at
	`, id, in.Name, in.Description)
	g, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return g, err
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	var isSystem bool
	if err := r.db.QueryRow(ctx, `SELECT is_system FROM core_groups WHERE id=$1`, id).Scan(&isSystem); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return ErrNotFound }
		return err
	}
	if isSystem { return ErrIsSystem }
	tag, err := r.db.Exec(ctx, `DELETE FROM core_groups WHERE id=$1`, id)
	if err != nil { return err }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

// AssignUser adds a user to a group (idempotent).
func (r *Repository) AssignUser(ctx context.Context, userID, groupID, grantedBy int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_user_groups (user_id, group_id, granted_by) VALUES ($1,$2,$3)
		ON CONFLICT DO NOTHING
	`, userID, groupID, grantedBy)
	return err
}

func (r *Repository) RevokeUser(ctx context.Context, userID, groupID int64) error {
	_, err := r.db.Exec(ctx, `DELETE FROM core_user_groups WHERE user_id=$1 AND group_id=$2`, userID, groupID)
	return err
}

func (r *Repository) ListUserGroups(ctx context.Context, userID int64) ([]*Group, error) {
	rows, err := r.db.Query(ctx, `
		SELECT g.id, g.code, g.name, g.description, g.is_system, g.created_at, g.updated_at
		FROM core_groups g JOIN core_user_groups ug ON g.id=ug.group_id WHERE ug.user_id=$1
		ORDER BY g.code
	`, userID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Group
	for rows.Next() {
		g, err := scan(rows); if err != nil { return nil, err }
		out = append(out, g)
	}
	return out, rows.Err()
}

type rowScanner interface{ Scan(...any) error }

func scan(r rowScanner) (*Group, error) {
	var g Group
	err := r.Scan(&g.ID, &g.Code, &g.Name, &g.Description, &g.IsSystem, &g.CreatedAt, &g.UpdatedAt)
	if err != nil { return nil, err }
	return &g, nil
}
```

- [ ] **Step 3: Implement service & handler** (keep concise; pattern mirrors person/user)

Write to `internal/modules/core/group/service.go`:
```go
package group

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"
)

type RepositoryAPI interface {
	Create(ctx context.Context, in CreateInput) (*Group, error)
	Get(ctx context.Context, id int64) (*Group, error)
	GetByCode(ctx context.Context, code string) (*Group, error)
	List(ctx context.Context) ([]*Group, error)
	Update(ctx context.Context, id int64, in UpdateInput) (*Group, error)
	Delete(ctx context.Context, id int64) error
	AssignUser(ctx context.Context, userID, groupID, grantedBy int64) error
	RevokeUser(ctx context.Context, userID, groupID int64) error
	ListUserGroups(ctx context.Context, userID int64) ([]*Group, error)
}

type Service struct {
	repo RepositoryAPI
	v    *validator.Validate
}

func NewService(repo RepositoryAPI) *Service {
	return &Service{repo: repo, v: validator.New(validator.WithRequiredStructEnabled())}
}

type ValidationError struct{ Fields map[string][]string }

func (e *ValidationError) Error() string { return "validation failed" }

func (s *Service) Create(ctx context.Context, in CreateInput) (*Group, error) {
	if err := s.v.Struct(in); err != nil { return nil, toValidationError(err) }
	return s.repo.Create(ctx, in)
}
func (s *Service) Get(ctx context.Context, id int64) (*Group, error) { return s.repo.Get(ctx, id) }
func (s *Service) GetByCode(ctx context.Context, code string) (*Group, error) { return s.repo.GetByCode(ctx, code) }
func (s *Service) List(ctx context.Context) ([]*Group, error) { return s.repo.List(ctx) }
func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*Group, error) {
	if err := s.v.Struct(in); err != nil { return nil, toValidationError(err) }
	return s.repo.Update(ctx, id, in)
}
func (s *Service) Delete(ctx context.Context, id int64) error { return s.repo.Delete(ctx, id) }
func (s *Service) AssignUser(ctx context.Context, userID, groupID, grantedBy int64) error {
	return s.repo.AssignUser(ctx, userID, groupID, grantedBy)
}
func (s *Service) RevokeUser(ctx context.Context, userID, groupID int64) error {
	return s.repo.RevokeUser(ctx, userID, groupID)
}
func (s *Service) ListUserGroups(ctx context.Context, userID int64) ([]*Group, error) {
	return s.repo.ListUserGroups(ctx, userID)
}

func toValidationError(err error) *ValidationError {
	fields := map[string][]string{}
	if vErrs := (validator.ValidationErrors)(nil); errors.As(err, &vErrs) {
		for _, fe := range vErrs {
			fields[fe.Field()] = append(fields[fe.Field()], fmt.Sprintf("rule: %s", fe.Tag()))
		}
	}
	return &ValidationError{Fields: fields}
}
```

Write to `internal/modules/core/group/handler.go`:
```go
package group

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Mount(r chi.Router) {
	r.Route("/groups", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Get("/{id}", h.get)
		r.Patch("/{id}", h.update)
		r.Delete("/{id}", h.delete)
	})
	r.Post("/users/{userId}/groups/{groupId}", h.assign)
	r.Delete("/users/{userId}/groups/{groupId}", h.revoke)
	r.Get("/users/{userId}/groups", h.listForUser)
}

type wrap struct {
	Data any `json:"data"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil { apierror.Write(w, r, apierror.BadRequest("invalid JSON")); return }
	g, err := h.svc.Create(r.Context(), in)
	if err != nil { mapErr(w, r, err); return }
	json.NewEncoder(w).Encode(wrap{Data: g})
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	g, err := h.svc.Get(r.Context(), id)
	if err != nil { mapErr(w, r, err); return }
	json.NewEncoder(w).Encode(wrap{Data: g})
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	gs, err := h.svc.List(r.Context())
	if err != nil { mapErr(w, r, err); return }
	json.NewEncoder(w).Encode(wrap{Data: gs})
}
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil { apierror.Write(w, r, apierror.BadRequest("invalid JSON")); return }
	g, err := h.svc.Update(r.Context(), id, in)
	if err != nil { mapErr(w, r, err); return }
	json.NewEncoder(w).Encode(wrap{Data: g})
}
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := h.svc.Delete(r.Context(), id); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(204)
}
func (h *Handler) assign(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(chi.URLParam(r, "userId"), 10, 64)
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	if err := h.svc.AssignUser(r.Context(), uid, gid, 0); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(204)
}
func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(chi.URLParam(r, "userId"), 10, 64)
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	if err := h.svc.RevokeUser(r.Context(), uid, gid); err != nil { mapErr(w, r, err); return }
	w.WriteHeader(204)
}
func (h *Handler) listForUser(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(chi.URLParam(r, "userId"), 10, 64)
	gs, err := h.svc.ListUserGroups(r.Context(), uid)
	if err != nil { mapErr(w, r, err); return }
	json.NewEncoder(w).Encode(wrap{Data: gs})
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *ValidationError
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("group"))
	case errors.Is(err, ErrCodeTaken):
		apierror.Write(w, r, apierror.Conflict("group code already used"))
	case errors.Is(err, ErrIsSystem):
		apierror.Write(w, r, apierror.Conflict("cannot delete system group"))
	case errors.As(err, &vErr):
		apierror.Write(w, r, apierror.Validation("invalid input", vErr.Fields))
	default:
		apierror.Write(w, r, apierror.Internal(err))
	}
}
```

- [ ] **Step 4: Write integration test**

Write to `internal/modules/core/group/repository_int_test.go`:
```go
//go:build integration

package group_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/group"
	"dms-2/internal/platform/testdb"
)

func TestGroup_CreateAndListAndDeleteSystem(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := group.NewRepository(pool)

	g, err := repo.Create(ctx, group.CreateInput{Code: "test.mods", Name: "Testers"})
	require.NoError(t, err)
	assert.False(t, g.IsSystem)

	// Cannot delete a system group (we have core.admin etc from seed)
	sys, err := repo.GetByCode(ctx, "core.admin")
	require.NoError(t, err)
	err = repo.Delete(ctx, sys.ID)
	assert.ErrorIs(t, err, group.ErrIsSystem)
}
```

- [ ] **Step 5: Build and (optionally) run integration tests**

```powershell
go build ./internal/modules/core/group/
go test -tags=integration ./internal/modules/core/group/ -v
```

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/core/group
git commit -m "feat(core/group): model, repo, service, handler + integration tests"
```

---

### Task 29: `core/group` — implication DAG with cycle detection

**Files:**
- Create: `internal/modules/core/group/implication.go`
- Create: `internal/modules/core/group/implication_int_test.go`

- [ ] **Step 1: Implement implication ops**

Write to `internal/modules/core/group/implication.go`:
```go
package group

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrImplicationCycle = errors.New("group: implication would create cycle")

type ImplicationRepo struct{ db *pgxpool.Pool }

func NewImplicationRepo(db *pgxpool.Pool) *ImplicationRepo { return &ImplicationRepo{db: db} }

// Add inserts (parent → child). Returns ErrImplicationCycle if child can
// reach parent via existing implications.
func (r *ImplicationRepo) Add(ctx context.Context, parentID, childID int64) error {
	if parentID == childID {
		return ErrImplicationCycle
	}
	// Check if childID can already reach parentID via transitive closure.
	var exists bool
	err := r.db.QueryRow(ctx, `
		WITH RECURSIVE reach AS (
			SELECT implied_group_id AS id FROM core_group_implications WHERE group_id = $1
			UNION
			SELECT i.implied_group_id FROM core_group_implications i
			JOIN reach r ON r.id = i.group_id
		)
		SELECT EXISTS (SELECT 1 FROM reach WHERE id = $2)
	`, childID, parentID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("cycle check: %w", err)
	}
	if exists {
		return ErrImplicationCycle
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO core_group_implications (group_id, implied_group_id) VALUES ($1,$2)
		ON CONFLICT DO NOTHING
	`, parentID, childID)
	return err
}

func (r *ImplicationRepo) Remove(ctx context.Context, parentID, childID int64) error {
	_, err := r.db.Exec(ctx, `DELETE FROM core_group_implications WHERE group_id=$1 AND implied_group_id=$2`, parentID, childID)
	return err
}

// EffectiveGroups returns the transitive closure of groups for a given user.
func (r *ImplicationRepo) EffectiveGroups(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := r.db.Query(ctx, `
		WITH RECURSIVE direct AS (
			SELECT group_id FROM core_user_groups WHERE user_id = $1
		),
		closure AS (
			SELECT group_id FROM direct
			UNION
			SELECT i.implied_group_id
			FROM core_group_implications i
			JOIN closure c ON c.group_id = i.group_id
		)
		SELECT DISTINCT group_id FROM closure
	`, userID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil { return nil, err }
		out = append(out, id)
	}
	return out, rows.Err()
}
```

- [ ] **Step 2: Integration test cycle prevention**

Write to `internal/modules/core/group/implication_int_test.go`:
```go
//go:build integration

package group_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/group"
	"dms-2/internal/platform/testdb"
)

func TestImplication_CycleDetected(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := group.NewRepository(pool)
	impl := group.NewImplicationRepo(pool)

	a, _ := repo.Create(ctx, group.CreateInput{Code: "a", Name: "A"})
	b, _ := repo.Create(ctx, group.CreateInput{Code: "b", Name: "B"})

	require.NoError(t, impl.Add(ctx, a.ID, b.ID))
	err := impl.Add(ctx, b.ID, a.ID)
	assert.ErrorIs(t, err, group.ErrImplicationCycle)
}

func TestEffectiveGroups_Transitive(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	gRepo := group.NewRepository(pool)
	impl := group.NewImplicationRepo(pool)

	// existing seed: admin → user already
	adminG, _ := gRepo.GetByCode(ctx, "core.admin")
	userG, _ := gRepo.GetByCode(ctx, "core.user")

	// create a user record manually via raw SQL through pool (avoid circular import)
	_, err := pool.Exec(ctx, `
		INSERT INTO core_persons (full_name, email) VALUES ('Test','test@x.com') RETURNING id;
	`)
	require.NoError(t, err)
	var pid int64
	_ = pool.QueryRow(ctx, `SELECT id FROM core_persons WHERE email='test@x.com'`).Scan(&pid)
	_, err = pool.Exec(ctx, `INSERT INTO core_users (person_id, username, password_hash) VALUES ($1,'t','x')`, pid)
	require.NoError(t, err)
	var uid int64
	_ = pool.QueryRow(ctx, `SELECT id FROM core_users WHERE username='t'`).Scan(&uid)

	require.NoError(t, gRepo.AssignUser(ctx, uid, adminG.ID, 0))

	got, err := impl.EffectiveGroups(ctx, uid)
	require.NoError(t, err)
	assert.Contains(t, got, adminG.ID)
	assert.Contains(t, got, userG.ID)
}
```

- [ ] **Step 3: Build and run**

```powershell
go build ./internal/modules/core/group/
go test -tags=integration ./internal/modules/core/group/ -v
```

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/core/group
git commit -m "feat(core/group): implication DAG with cycle prevention + transitive closure"
```

---

## Permission

### Task 30: `core/permission` — registry sync and repository

**Files:**
- Create: `internal/modules/core/permission/model.go`
- Create: `internal/modules/core/permission/repository.go`
- Create: `internal/modules/core/permission/registry.go`

- [ ] **Step 1: Model**

Write to `internal/modules/core/permission/model.go`:
```go
package permission

import "time"

type Permission struct {
	Code        string    `json:"code"`
	Module      string    `json:"module"`
	Resource    string    `json:"resource"`
	Action      string    `json:"action"`
	Description *string   `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}
```

- [ ] **Step 2: Repository**

Write to `internal/modules/core/permission/repository.go`:
```go
package permission

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Upsert(ctx context.Context, p Permission) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_permissions (code, module, resource, action, description)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (code) DO UPDATE SET
			module = EXCLUDED.module,
			resource = EXCLUDED.resource,
			action = EXCLUDED.action,
			description = EXCLUDED.description
	`, p.Code, p.Module, p.Resource, p.Action, p.Description)
	return err
}

func (r *Repository) List(ctx context.Context) ([]Permission, error) {
	rows, err := r.db.Query(ctx, `SELECT code, module, resource, action, description, created_at FROM core_permissions ORDER BY code`)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Permission
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.Code, &p.Module, &p.Resource, &p.Action, &p.Description, &p.CreatedAt); err != nil { return nil, err }
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repository) GrantToGroup(ctx context.Context, groupID int64, code string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO core_group_permissions (group_id, permission_code) VALUES ($1,$2) ON CONFLICT DO NOTHING`, groupID, code)
	return err
}

func (r *Repository) RevokeFromGroup(ctx context.Context, groupID int64, code string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM core_group_permissions WHERE group_id=$1 AND permission_code=$2`, groupID, code)
	return err
}

func (r *Repository) ListForGroup(ctx context.Context, groupID int64) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT permission_code FROM core_group_permissions WHERE group_id=$1 ORDER BY permission_code`, groupID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil { return nil, err }
		out = append(out, c)
	}
	return out, rows.Err()
}
```

- [ ] **Step 3: Registry sync from modules**

Write to `internal/modules/core/permission/registry.go`:
```go
package permission

import (
	"context"

	"dms-2/internal/platform/modulekit"
)

// SyncFromModules upserts each module's declared permissions into the DB.
func SyncFromModules(ctx context.Context, repo *Repository, mods []modulekit.Module) error {
	for _, m := range mods {
		for _, p := range m.Permissions() {
			desc := p.Description
			if err := repo.Upsert(ctx, Permission{
				Code: p.Code, Module: p.Module, Resource: p.Resource, Action: p.Action,
				Description: optStr(desc),
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
```

- [ ] **Step 4: Build**

```powershell
go build ./internal/modules/core/permission/
```

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/core/permission
git commit -m "feat(core/permission): repository + sync registry from Module.Permissions()"
```

---

### Task 31: `core/permission` — effective resolution + checker + middleware

**Files:**
- Create: `internal/modules/core/permission/checker.go`
- Create: `internal/modules/core/permission/checker_test.go`
- Create: `internal/modules/core/permission/middleware.go`

- [ ] **Step 1: Implement checker**

Write to `internal/modules/core/permission/checker.go`:
```go
package permission

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Checker resolves and caches effective permissions for a user. The cache is
// keyed by user_id and invalidated by version bumps.
type Checker struct {
	db   *pgxpool.Pool
	mu   sync.RWMutex
	data map[int64]userPerms
	// SuperadminCode allows a hardcoded short-circuit.
	SuperadminCode string
}

type userPerms struct {
	codes      map[string]struct{}
	superadmin bool
}

func NewChecker(db *pgxpool.Pool) *Checker {
	return &Checker{db: db, data: map[int64]userPerms{}, SuperadminCode: "core.superadmin"}
}

// HasPermission resolves once and caches; explicit Invalidate clears entries.
func (c *Checker) HasPermission(ctx context.Context, userID int64, code string) bool {
	if userID == 0 {
		return false
	}
	c.mu.RLock()
	p, ok := c.data[userID]
	c.mu.RUnlock()
	if !ok {
		loaded, err := c.load(ctx, userID)
		if err != nil {
			return false
		}
		c.mu.Lock()
		c.data[userID] = loaded
		c.mu.Unlock()
		p = loaded
	}
	if p.superadmin {
		return true
	}
	_, has := p.codes[code]
	return has
}

func (c *Checker) Invalidate(userID int64) {
	c.mu.Lock()
	delete(c.data, userID)
	c.mu.Unlock()
}

func (c *Checker) InvalidateAll() {
	c.mu.Lock()
	c.data = map[int64]userPerms{}
	c.mu.Unlock()
}

func (c *Checker) load(ctx context.Context, userID int64) (userPerms, error) {
	// 1. Effective groups (transitive)
	groupRows, err := c.db.Query(ctx, `
		WITH RECURSIVE direct AS (
			SELECT g.id, g.code FROM core_groups g
			JOIN core_user_groups ug ON g.id = ug.group_id
			WHERE ug.user_id = $1
		),
		closure AS (
			SELECT id, code FROM direct
			UNION
			SELECT g.id, g.code
			FROM core_groups g
			JOIN core_group_implications i ON g.id = i.implied_group_id
			JOIN closure c ON c.id = i.group_id
		)
		SELECT id, code FROM closure
	`, userID)
	if err != nil {
		return userPerms{}, err
	}
	defer groupRows.Close()

	var groupIDs []int64
	isSuper := false
	for groupRows.Next() {
		var id int64
		var code string
		if err := groupRows.Scan(&id, &code); err != nil {
			return userPerms{}, err
		}
		groupIDs = append(groupIDs, id)
		if code == c.SuperadminCode {
			isSuper = true
		}
	}
	if isSuper {
		return userPerms{superadmin: true, codes: map[string]struct{}{}}, nil
	}
	if len(groupIDs) == 0 {
		return userPerms{codes: map[string]struct{}{}}, nil
	}

	// 2. Permissions for those groups
	rows, err := c.db.Query(ctx, `
		SELECT DISTINCT permission_code FROM core_group_permissions WHERE group_id = ANY($1)
	`, groupIDs)
	if err != nil {
		return userPerms{}, err
	}
	defer rows.Close()
	codes := map[string]struct{}{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return userPerms{}, err
		}
		codes[c] = struct{}{}
	}
	return userPerms{codes: codes}, nil
}

// EffectivePermissionsCodes returns the set of codes for a user (used for
// /api/v1/auth/me response). For a superadmin, returns ["*"].
func (c *Checker) EffectivePermissionsCodes(ctx context.Context, userID int64) ([]string, error) {
	_ = c.HasPermission(ctx, userID, "") // trigger load
	c.mu.RLock()
	p := c.data[userID]
	c.mu.RUnlock()
	if p.superadmin {
		return []string{"*"}, nil
	}
	out := make([]string, 0, len(p.codes))
	for c := range p.codes {
		out = append(out, c)
	}
	return out, nil
}
```

- [ ] **Step 2: Implement middleware**

Write to `internal/modules/core/permission/middleware.go`:
```go
package permission

import (
	"net/http"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

func Require(checker *Checker, code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid, ok := auth.UserIDFromContext(r.Context())
			if !ok {
				apierror.Write(w, r, apierror.Unauthenticated())
				return
			}
			if !checker.HasPermission(r.Context(), uid, code) {
				apierror.Write(w, r, apierror.Forbidden(code))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
```

- [ ] **Step 3: Unit test the cache**

Write to `internal/modules/core/permission/checker_test.go`:
```go
package permission

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChecker_AbsentUserReturnsFalse(t *testing.T) {
	c := &Checker{data: map[int64]userPerms{}, SuperadminCode: "core.superadmin"}
	assert.False(t, c.HasPermission(context.Background(), 0, "anything"))
}

func TestChecker_SuperadminTrueShortCircuits(t *testing.T) {
	c := &Checker{data: map[int64]userPerms{
		7: {superadmin: true, codes: map[string]struct{}{}},
	}, SuperadminCode: "core.superadmin"}
	assert.True(t, c.HasPermission(context.Background(), 7, "core.user.delete"))
}

func TestChecker_InvalidateDropsEntry(t *testing.T) {
	c := &Checker{data: map[int64]userPerms{
		5: {codes: map[string]struct{}{"core.user.read": {}}},
	}, SuperadminCode: "core.superadmin"}
	assert.True(t, c.HasPermission(context.Background(), 5, "core.user.read"))
	c.Invalidate(5)
	assert.Empty(t, c.data[5].codes)
}
```

- [ ] **Step 4: Run unit tests**

```powershell
go test ./internal/modules/core/permission/ -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/core/permission
git commit -m "feat(core/permission): effective resolution, cache, RequirePermission middleware"
```

---

### Task 32: `core/permission` — HTTP handler for permission catalog + group grant/revoke

**Files:**
- Create: `internal/modules/core/permission/handler.go`

- [ ] **Step 1: Implement handler**

Write to `internal/modules/core/permission/handler.go`:
```go
package permission

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct {
	repo    *Repository
	checker *Checker
}

func NewHandler(repo *Repository, checker *Checker) *Handler {
	return &Handler{repo: repo, checker: checker}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/permissions", func(r chi.Router) {
		r.Get("/", h.list)
	})
	r.Route("/groups/{groupId}/permissions", func(r chi.Router) {
		r.Get("/", h.listForGroup)
		r.Post("/{code}", h.grant)
		r.Delete("/{code}", h.revoke)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ps, err := h.repo.List(r.Context())
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": ps})
}

func (h *Handler) listForGroup(w http.ResponseWriter, r *http.Request) {
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	codes, err := h.repo.ListForGroup(r.Context(), gid)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	_ = json.NewEncoder(w).Encode(map[string]any{"data": codes})
}

func (h *Handler) grant(w http.ResponseWriter, r *http.Request) {
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	code := chi.URLParam(r, "code")
	if err := h.repo.GrantToGroup(r.Context(), gid, code); err != nil {
		apierror.Write(w, r, apierror.Internal(err)); return
	}
	h.checker.InvalidateAll() // any user in that group needs reload
	w.WriteHeader(204)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	gid, _ := strconv.ParseInt(chi.URLParam(r, "groupId"), 10, 64)
	code := chi.URLParam(r, "code")
	if err := h.repo.RevokeFromGroup(r.Context(), gid, code); err != nil {
		apierror.Write(w, r, apierror.Internal(err)); return
	}
	h.checker.InvalidateAll()
	w.WriteHeader(204)
}
```

- [ ] **Step 2: Build & commit**

```powershell
go build ./internal/modules/core/permission/
git add internal/modules/core/permission
git commit -m "feat(core/permission): HTTP handler for catalog and group grant/revoke"
```

---

## Menu

### Task 33: `core/menu` — repository, sync from modules, API

**Files:**
- Create: `internal/modules/core/menu/model.go`
- Create: `internal/modules/core/menu/repository.go`
- Create: `internal/modules/core/menu/sync.go`
- Create: `internal/modules/core/menu/handler.go`

- [ ] **Step 1: Model**

Write to `internal/modules/core/menu/model.go`:
```go
package menu

type Menu struct {
	ID       int64    `json:"id"`
	Module   string   `json:"module"`
	Code     string   `json:"code"`
	ParentID *int64   `json:"parent_id,omitempty"`
	Label    string   `json:"label"`
	Icon     *string  `json:"icon,omitempty"`
	Route    *string  `json:"route,omitempty"`
	Sequence int      `json:"sequence"`
	IsApp    bool     `json:"is_app"`
	Active   bool     `json:"active"`
	Children []*Menu  `json:"children,omitempty"`
}
```

- [ ] **Step 2: Repository**

Write to `internal/modules/core/menu/repository.go`:
```go
package menu

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// Upsert idempotently inserts a menu item by (module, code).
// Returns the inserted/updated id.
func (r *Repository) Upsert(ctx context.Context, module, code, label, icon, route string, parentCode string, sequence int, isApp bool) (int64, error) {
	var parentID *int64
	if parentCode != "" {
		var pid int64
		err := r.db.QueryRow(ctx, `SELECT id FROM core_menus WHERE module=$1 AND code=$2`, module, parentCode).Scan(&pid)
		if err == nil {
			parentID = &pid
		}
	}
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO core_menus (module, code, parent_id, label, icon, route, sequence, is_app)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),$7,$8)
		ON CONFLICT (module, code) DO UPDATE SET
			parent_id=EXCLUDED.parent_id, label=EXCLUDED.label,
			icon=EXCLUDED.icon, route=EXCLUDED.route,
			sequence=EXCLUDED.sequence, is_app=EXCLUDED.is_app
		RETURNING id
	`, module, code, parentID, label, icon, route, sequence, isApp).Scan(&id)
	return id, err
}

// AssignGroups replaces the set of allowed groups for a menu by group codes.
func (r *Repository) AssignGroups(ctx context.Context, menuID int64, groupCodes []string) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM core_menu_groups WHERE menu_id=$1`, menuID); err != nil {
		return err
	}
	if len(groupCodes) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_menu_groups (menu_id, group_id)
		SELECT $1, id FROM core_groups WHERE code = ANY($2)
		ON CONFLICT DO NOTHING
	`, menuID, groupCodes)
	return err
}

// AssignPermissions replaces required permissions for a menu.
func (r *Repository) AssignPermissions(ctx context.Context, menuID int64, perms []string) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM core_menu_permissions WHERE menu_id=$1`, menuID); err != nil {
		return err
	}
	if len(perms) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_menu_permissions (menu_id, permission_code)
		SELECT $1, code FROM core_permissions WHERE code = ANY($2)
		ON CONFLICT DO NOTHING
	`, menuID, perms)
	return err
}

// ListVisibleForUser returns the FLAT list of menus visible to the user; the
// handler builds the tree.
func (r *Repository) ListVisibleForUser(ctx context.Context, userID int64, isSuper bool) ([]*Menu, error) {
	q := `
		SELECT m.id, m.module, m.code, m.parent_id, m.label, m.icon, m.route, m.sequence, m.is_app, m.active
		FROM core_menus m
		WHERE m.active = TRUE
		  AND ($2 = TRUE OR (
			-- Group requirement: either no group restriction OR user has matching group
			NOT EXISTS (SELECT 1 FROM core_menu_groups mg WHERE mg.menu_id = m.id)
			OR EXISTS (
				SELECT 1 FROM core_menu_groups mg
				JOIN core_user_groups ug ON ug.group_id = mg.group_id
				WHERE mg.menu_id = m.id AND ug.user_id = $1
			)
		  ))
		  AND ($2 = TRUE OR NOT EXISTS (
			-- Permission requirement: all required perms must be present
			SELECT 1 FROM core_menu_permissions mp
			WHERE mp.menu_id = m.id
			  AND mp.permission_code NOT IN (
				SELECT DISTINCT gp.permission_code FROM core_group_permissions gp
				JOIN core_user_groups ug ON ug.group_id = gp.group_id
				WHERE ug.user_id = $1
			  )
		  ))
		ORDER BY COALESCE(m.parent_id, 0), m.sequence
	`
	rows, err := r.db.Query(ctx, q, userID, isSuper)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Menu
	for rows.Next() {
		var m Menu
		if err := rows.Scan(&m.ID, &m.Module, &m.Code, &m.ParentID, &m.Label, &m.Icon, &m.Route, &m.Sequence, &m.IsApp, &m.Active); err != nil {
			return nil, err
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}
```

- [ ] **Step 3: Sync from modules**

Write to `internal/modules/core/menu/sync.go`:
```go
package menu

import (
	"context"

	"dms-2/internal/platform/modulekit"
)

// SyncFromModules upserts each module's declared menu items.
// Module name is taken from m.Name(); parent_code defaults to "" (root).
// We pass two passes: first all items (so parents exist), then groups/perms.
func SyncFromModules(ctx context.Context, repo *Repository, mods []modulekit.Module) error {
	// Pass 1: upsert menus
	idMap := map[string]int64{} // module + ":" + code → id
	for _, m := range mods {
		for _, it := range m.MenuItems() {
			id, err := repo.Upsert(ctx, m.Name(), it.Code, it.Label, it.Icon, it.Route, it.Parent, it.Sequence, it.IsApp)
			if err != nil {
				return err
			}
			idMap[m.Name()+":"+it.Code] = id
		}
	}
	// Pass 2: groups/perms
	for _, m := range mods {
		for _, it := range m.MenuItems() {
			id := idMap[m.Name()+":"+it.Code]
			if err := repo.AssignGroups(ctx, id, it.RequireGroups); err != nil {
				return err
			}
			if err := repo.AssignPermissions(ctx, id, it.RequirePermissions); err != nil {
				return err
			}
		}
	}
	return nil
}
```

- [ ] **Step 4: Handler**

Write to `internal/modules/core/menu/handler.go`:
```go
package menu

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/core/permission"
	"dms-2/internal/shared/apierror"
)

type Handler struct {
	repo    *Repository
	checker *permission.Checker
}

func NewHandler(repo *Repository, checker *permission.Checker) *Handler {
	return &Handler{repo: repo, checker: checker}
}

func (h *Handler) Mount(r chi.Router) {
	r.Get("/menus/me", h.me)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	isSuper := h.checker.HasPermission(r.Context(), uid, "_superadmin_test_")
	// We don't have a clean "is super" API; if HasPermission returns true for ANY code with super, fine.
	// (Checker.HasPermission returns true for unrelated codes when user is super.)

	flat, err := h.repo.ListVisibleForUser(r.Context(), uid, isSuper)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }

	tree := buildTree(flat)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": tree})
}

func buildTree(flat []*Menu) []*Menu {
	byID := map[int64]*Menu{}
	for _, m := range flat { byID[m.ID] = m }
	var roots []*Menu
	for _, m := range flat {
		if m.ParentID == nil {
			roots = append(roots, m)
		} else if parent, ok := byID[*m.ParentID]; ok {
			parent.Children = append(parent.Children, m)
		}
	}
	return roots
}
```

- [ ] **Step 5: Build & commit**

```powershell
go build ./internal/modules/core/menu/
git add internal/modules/core/menu
git commit -m "feat(core/menu): tree storage, module sync, /menus/me API"
```

---

## Settings

### Task 34: `core/setting` — repository, sync, handler, getter helpers

**Files:**
- Create: `internal/modules/core/setting/repository.go`
- Create: `internal/modules/core/setting/sync.go`
- Create: `internal/modules/core/setting/store.go`
- Create: `internal/modules/core/setting/handler.go`

- [ ] **Step 1: Repository**

Write to `internal/modules/core/setting/repository.go`:
```go
package setting

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("setting: not found")

type Setting struct {
	Key         string  `json:"key"`
	Module      string  `json:"module"`
	Value       string  `json:"value"`
	ValueType   string  `json:"value_type"`
	Description *string `json:"description,omitempty"`
	IsPublic    bool    `json:"is_public"`
}

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Get(ctx context.Context, key string) (*Setting, error) {
	row := r.db.QueryRow(ctx, `
		SELECT key, module, value, value_type, description, is_public
		FROM core_settings WHERE key=$1`, key)
	s, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

// InsertIfAbsent inserts default value if no row exists for that key.
func (r *Repository) InsertIfAbsent(ctx context.Context, s Setting) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_settings (key, module, value, value_type, description, is_public)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (key) DO NOTHING
	`, s.Key, s.Module, s.Value, s.ValueType, s.Description, s.IsPublic)
	return err
}

func (r *Repository) Set(ctx context.Context, key, value string, updatedBy int64) error {
	tag, err := r.db.Exec(ctx, `UPDATE core_settings SET value=$2, updated_at=NOW(), updated_by=$3 WHERE key=$1`, key, value, updatedBy)
	if err != nil { return err }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (r *Repository) List(ctx context.Context, module string) ([]*Setting, error) {
	var rows pgx.Rows
	var err error
	if module != "" {
		rows, err = r.db.Query(ctx, `SELECT key,module,value,value_type,description,is_public FROM core_settings WHERE module=$1 ORDER BY key`, module)
	} else {
		rows, err = r.db.Query(ctx, `SELECT key,module,value,value_type,description,is_public FROM core_settings ORDER BY key`)
	}
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Setting
	for rows.Next() {
		s, err := scan(rows); if err != nil { return nil, err }
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) ListPublic(ctx context.Context) ([]*Setting, error) {
	rows, err := r.db.Query(ctx, `SELECT key,module,value,value_type,description,is_public FROM core_settings WHERE is_public=TRUE ORDER BY key`)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Setting
	for rows.Next() {
		s, err := scan(rows); if err != nil { return nil, err }
		out = append(out, s)
	}
	return out, rows.Err()
}

type rowScanner interface{ Scan(...any) error }

func scan(r rowScanner) (*Setting, error) {
	var s Setting
	err := r.Scan(&s.Key, &s.Module, &s.Value, &s.ValueType, &s.Description, &s.IsPublic)
	return &s, err
}
```

- [ ] **Step 2: Sync from modules**

Write to `internal/modules/core/setting/sync.go`:
```go
package setting

import (
	"context"

	"dms-2/internal/platform/modulekit"
)

// SyncFromModules inserts default values for any key not yet stored.
// Admin overrides are preserved.
func SyncFromModules(ctx context.Context, repo *Repository, mods []modulekit.Module) error {
	for _, m := range mods {
		for _, d := range m.Settings() {
			desc := d.Description
			s := Setting{
				Key: d.Key, Module: m.Name(), Value: d.Default, ValueType: d.ValueType,
				IsPublic: d.IsPublic,
			}
			if desc != "" {
				s.Description = &desc
			}
			if err := repo.InsertIfAbsent(ctx, s); err != nil {
				return err
			}
		}
	}
	return nil
}
```

- [ ] **Step 3: In-memory store with getters**

Write to `internal/modules/core/setting/store.go`:
```go
package setting

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
)

// Store wraps Repository with an in-memory cache and typed getters.
// MVP uses simple TTL or explicit refresh; horizontal scale → switch to LISTEN/NOTIFY.
type Store struct {
	repo *Repository
	mu   sync.RWMutex
	data map[string]*Setting
}

func NewStore(repo *Repository) *Store {
	return &Store{repo: repo, data: map[string]*Setting{}}
}

func (s *Store) Refresh(ctx context.Context) error {
	all, err := s.repo.List(ctx, "")
	if err != nil { return err }
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = map[string]*Setting{}
	for _, x := range all {
		s.data[x.Key] = x
	}
	return nil
}

func (s *Store) get(key string) (*Setting, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[key]
	return v, ok
}

func (s *Store) GetString(_ context.Context, key, fallback string) string {
	if v, ok := s.get(key); ok { return v.Value }
	return fallback
}
func (s *Store) GetInt(_ context.Context, key string, fallback int) int {
	if v, ok := s.get(key); ok {
		if i, err := strconv.Atoi(v.Value); err == nil { return i }
	}
	return fallback
}
func (s *Store) GetBool(_ context.Context, key string, fallback bool) bool {
	if v, ok := s.get(key); ok {
		if b, err := strconv.ParseBool(v.Value); err == nil { return b }
	}
	return fallback
}
func (s *Store) GetJSON(_ context.Context, key string, out any) bool {
	v, ok := s.get(key); if !ok { return false }
	return json.Unmarshal([]byte(v.Value), out) == nil
}
```

- [ ] **Step 4: Handler**

Write to `internal/modules/core/setting/handler.go`:
```go
package setting

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct {
	repo  *Repository
	store *Store
}

func NewHandler(repo *Repository, store *Store) *Handler {
	return &Handler{repo: repo, store: store}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/settings", func(r chi.Router) {
		r.Get("/", h.list)
		r.Get("/me", h.public)
		r.Patch("/{key}", h.update)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	mod := r.URL.Query().Get("module")
	list, err := h.repo.List(r.Context(), mod)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
}

func (h *Handler) public(w http.ResponseWriter, r *http.Request) {
	list, err := h.repo.ListPublic(r.Context())
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
}

type updateRequest struct {
	Value string `json:"value"`
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	uid, _ := auth.UserIDFromContext(r.Context())
	var req updateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON")); return
	}
	if err := h.repo.Set(r.Context(), key, req.Value, uid); err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("setting")); return
		}
		apierror.Write(w, r, apierror.Internal(err)); return
	}
	_ = h.store.Refresh(r.Context()) // simple refresh; replace with LISTEN later
	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 5: Build & commit**

```powershell
go build ./internal/modules/core/setting/
git add internal/modules/core/setting
git commit -m "feat(core/setting): repo, sync from modules, typed in-memory store, handler"
```

---

## Audit Log

### Task 35: `core/audit` — repository, partition helper, logger, handler

**Files:**
- Create: `internal/modules/core/audit/model.go`
- Create: `internal/modules/core/audit/repository.go`
- Create: `internal/modules/core/audit/partition.go`
- Create: `internal/modules/core/audit/logger.go`
- Create: `internal/modules/core/audit/handler.go`

- [ ] **Step 1: Model + repository**

Write to `internal/modules/core/audit/model.go`:
```go
package audit

import (
	"net"
	"time"
)

type Entry struct {
	ID            int64                  `json:"id"`
	OccurredAt    time.Time              `json:"occurred_at"`
	UserID        *int64                 `json:"user_id,omitempty"`
	Module        string                 `json:"module"`
	Action        string                 `json:"action"`
	ResourceType  *string                `json:"resource_type,omitempty"`
	ResourceID    *string                `json:"resource_id,omitempty"`
	IPAddress     *net.IP                `json:"ip_address,omitempty"`
	UserAgent     *string                `json:"user_agent,omitempty"`
	Metadata      map[string]any         `json:"metadata,omitempty"`
	Success       bool                   `json:"success"`
	ErrorMessage  *string                `json:"error_message,omitempty"`
}
```

Write to `internal/modules/core/audit/repository.go`:
```go
package audit

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Insert(ctx context.Context, e Entry) error {
	var meta []byte
	if e.Metadata != nil {
		b, _ := json.Marshal(e.Metadata)
		meta = b
	}
	var ip any
	if e.IPAddress != nil {
		ip = e.IPAddress.String()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_audit_log
			(occurred_at, user_id, module, action, resource_type, resource_id, ip_address, user_agent, metadata, success, error_message)
		VALUES (NOW(),$1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, e.UserID, e.Module, e.Action, e.ResourceType, e.ResourceID, ip, e.UserAgent, meta, e.Success, e.ErrorMessage)
	return err
}

type ListParams struct {
	UserID   *int64
	Module   string
	Action   string
	From     *time.Time
	To       *time.Time
	Cursor   string
	Limit    int
}

func (r *Repository) List(ctx context.Context, p ListParams) ([]*Entry, string, error) {
	// MVP: simple desc-by-id pagination via cursor=last_id
	limit := p.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	cursorClause := ""
	args := []any{p.UserID, p.Module, p.Action, limit}
	if p.Cursor != "" {
		cursorClause = ` AND id < $5`
		args = append(args, p.Cursor)
	}
	q := `
		SELECT id, occurred_at, user_id, module, action, resource_type, resource_id, ip_address, user_agent, metadata, success, error_message
		FROM core_audit_log
		WHERE ($1::BIGINT IS NULL OR user_id = $1)
		  AND ($2::TEXT IS NULL OR $2 = '' OR module = $2)
		  AND ($3::TEXT IS NULL OR $3 = '' OR action = $3)
		  ` + cursorClause + `
		ORDER BY id DESC LIMIT $4
	`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil { return nil, "", err }
	defer rows.Close()

	var out []*Entry
	var lastID int64
	for rows.Next() {
		var e Entry
		var ipStr *string
		var meta []byte
		if err := rows.Scan(&e.ID, &e.OccurredAt, &e.UserID, &e.Module, &e.Action,
			&e.ResourceType, &e.ResourceID, &ipStr, &e.UserAgent, &meta, &e.Success, &e.ErrorMessage); err != nil {
			return nil, "", err
		}
		if ipStr != nil {
			ip := net.ParseIP(*ipStr)
			e.IPAddress = &ip
		}
		if len(meta) > 0 {
			_ = json.Unmarshal(meta, &e.Metadata)
		}
		out = append(out, &e)
		lastID = e.ID
	}
	nextCursor := ""
	if len(out) == limit {
		nextCursor = strconvI64(lastID)
	}
	return out, nextCursor, rows.Err()
}

func strconvI64(i int64) string {
	return string([]byte(fmtInt(i)))
}
func fmtInt(i int64) string {
	// avoid import cycle / extra import; small ad-hoc
	return strconvFormatInt(i)
}
```

Add `import "strconv"` at the top and replace the bottom helpers with:
```go
func strconvI64(i int64) string { return strconv.FormatInt(i, 10) }
```

(Delete `strconvFormatInt` and `fmtInt`.)

Also add `"net"` and `"time"` imports as needed.

- [ ] **Step 2: Partition helper**

Write to `internal/modules/core/audit/partition.go`:
```go
package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EnsurePartitions creates the current month's partition plus the next two,
// idempotently. Run at boot and weekly via maintenance routine.
func EnsurePartitions(ctx context.Context, db *pgxpool.Pool) error {
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		start := first.AddDate(0, i, 0)
		end := start.AddDate(0, 1, 0)
		name := fmt.Sprintf("core_audit_log_%04d_%02d", start.Year(), int(start.Month()))
		sql := fmt.Sprintf(`
			CREATE TABLE IF NOT EXISTS %s PARTITION OF core_audit_log
			FOR VALUES FROM ('%s') TO ('%s');
		`, name, start.Format("2006-01-02"), end.Format("2006-01-02"))
		if _, err := db.Exec(ctx, sql); err != nil {
			return fmt.Errorf("ensure partition %s: %w", name, err)
		}
	}
	return nil
}
```

- [ ] **Step 3: Logger that integrates with modulekit.AuditAPI**

Write to `internal/modules/core/audit/logger.go`:
```go
package audit

import (
	"context"
	"net"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/platform/modulekit"
)

type Logger struct{ repo *Repository }

func NewLogger(repo *Repository) *Logger { return &Logger{repo: repo} }

// implements modulekit.AuditAPI
func (l *Logger) Log(ctx context.Context, e modulekit.AuditEntry) {
	uid, _ := auth.UserIDFromContext(ctx)
	var uidp *int64
	if uid != 0 { uidp = &uid }
	var ip *net.IP
	if v, ok := ctx.Value(ipKey{}).(net.IP); ok {
		ip = &v
	}
	var ua *string
	if v, ok := ctx.Value(uaKey{}).(string); ok && v != "" {
		ua = &v
	}
	entry := Entry{
		UserID:     uidp,
		Module:     e.Module,
		Action:     e.Action,
		IPAddress:  ip,
		UserAgent:  ua,
		Metadata:   e.Metadata,
		Success:    e.Success,
	}
	if e.ResourceType != "" { entry.ResourceType = &e.ResourceType }
	if e.ResourceID != "" { entry.ResourceID = &e.ResourceID }
	if e.ErrorMessage != "" { entry.ErrorMessage = &e.ErrorMessage }
	_ = l.repo.Insert(ctx, entry)
}

type ipKey struct{}
type uaKey struct{}

func WithIP(ctx context.Context, ip net.IP) context.Context { return context.WithValue(ctx, ipKey{}, ip) }
func WithUA(ctx context.Context, ua string) context.Context { return context.WithValue(ctx, uaKey{}, ua) }
```

- [ ] **Step 4: Handler**

Write to `internal/modules/core/audit/handler.go`:
```go
package audit

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct{ repo *Repository }

func NewHandler(repo *Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Mount(r chi.Router) {
	r.Get("/audit", h.list)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var uid *int64
	if s := q.Get("user_id"); s != "" {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil { uid = &v }
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	params := ListParams{
		UserID: uid,
		Module: q.Get("module"),
		Action: q.Get("action"),
		Cursor: q.Get("cursor"),
		Limit:  limit,
	}
	list, next, err := h.repo.List(r.Context(), params)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": list,
		"meta": map[string]any{"next_cursor": next},
	})
}
```

- [ ] **Step 5: Build & commit**

```powershell
go build ./internal/modules/core/audit/
git add internal/modules/core/audit
git commit -m "feat(core/audit): repo, partition helper, logger, /audit endpoint"
```

---

## Catalog Wiring & Module Bootstrap

### Task 36: Fill core catalogs and wire `Boot` + `MountRoutes`

**Files:**
- Modify: `internal/modules/core/catalog.go`
- Modify: `internal/modules/core/module.go`

- [ ] **Step 1: Fill permission catalog**

Write to `internal/modules/core/catalog.go`:
```go
package core

import "dms-2/internal/platform/modulekit"

func mkPerm(resource, action, desc string) modulekit.Permission {
	return modulekit.Permission{
		Code: "core." + resource + "." + action, Module: "core",
		Resource: resource, Action: action, Description: desc,
	}
}

var permissionCatalog = []modulekit.Permission{
	mkPerm("person", "read", "Read person records"),
	mkPerm("person", "write", "Create/update person records"),
	mkPerm("person", "delete", "Delete person records"),

	mkPerm("user", "read", "Read user records"),
	mkPerm("user", "write", "Create/update user records"),
	mkPerm("user", "delete", "Delete user records"),
	mkPerm("user", "reset_password", "Admin reset user password"),

	mkPerm("group", "read", "Read groups"),
	mkPerm("group", "write", "Create/update groups"),
	mkPerm("group", "delete", "Delete groups"),
	mkPerm("group", "assign", "Assign user ↔ group"),

	mkPerm("permission", "read", "Read permission catalog"),
	mkPerm("permission", "grant", "Grant/revoke permissions to groups"),

	mkPerm("audit", "read", "Read audit log"),

	mkPerm("setting", "read", "Read system settings"),
	mkPerm("setting", "write", "Update system settings"),

	mkPerm("module", "read", "Read module registry"),
	mkPerm("module", "install", "Install/enable modules"),
	mkPerm("module", "upgrade", "Upgrade module versions"),

	mkPerm("session", "read", "View active sessions"),
	mkPerm("session", "revoke", "Revoke sessions"),
}

var menuCatalog = []modulekit.MenuItem{
	{Code: "core.admin", Label: "Administration", Icon: "settings", IsApp: true, Sequence: 100,
		RequireGroups: []string{"core.admin"}},

	{Code: "core.admin.users", Parent: "core.admin", Label: "Users",
		Route: "/admin/users", Sequence: 10,
		RequirePermissions: []string{"core.user.read"}},
	{Code: "core.admin.persons", Parent: "core.admin", Label: "Persons",
		Route: "/admin/persons", Sequence: 20,
		RequirePermissions: []string{"core.person.read"}},
	{Code: "core.admin.sessions", Parent: "core.admin", Label: "Sessions",
		Route: "/admin/sessions", Sequence: 30,
		RequirePermissions: []string{"core.session.read"}},

	{Code: "core.admin.groups", Parent: "core.admin", Label: "Groups",
		Route: "/admin/groups", Sequence: 40,
		RequirePermissions: []string{"core.group.read"}},
	{Code: "core.admin.permissions", Parent: "core.admin", Label: "Permissions",
		Route: "/admin/permissions", Sequence: 50,
		RequirePermissions: []string{"core.permission.read"}},

	{Code: "core.admin.modules", Parent: "core.admin", Label: "Modules",
		Route: "/admin/modules", Sequence: 60,
		RequirePermissions: []string{"core.module.read"}},
	{Code: "core.admin.settings", Parent: "core.admin", Label: "Settings",
		Route: "/admin/settings", Sequence: 70,
		RequirePermissions: []string{"core.setting.read"}},
	{Code: "core.admin.audit", Parent: "core.admin", Label: "Audit Log",
		Route: "/admin/audit", Sequence: 80,
		RequirePermissions: []string{"core.audit.read"}},
}

var settingsCatalog = []modulekit.SettingDefault{
	{Key: "core.session.idle_timeout_min",     ValueType: "int", Default: "30",  Description: "Idle session timeout (minutes)"},
	{Key: "core.session.absolute_timeout_min", ValueType: "int", Default: "720", Description: "Absolute session timeout (minutes)"},
	{Key: "core.session.max_per_user",         ValueType: "int", Default: "10",  Description: "Max concurrent sessions per user"},
	{Key: "core.password.min_length",          ValueType: "int", Default: "10",  Description: "Minimum password length"},
	{Key: "core.password.bcrypt_cost",         ValueType: "int", Default: "12",  Description: "bcrypt cost factor"},
	{Key: "core.login.max_failed_attempts",    ValueType: "int", Default: "5",   Description: "Max failed login attempts"},
	{Key: "core.login.lockout_minutes",        ValueType: "int", Default: "15",  Description: "Lockout duration (minutes)"},
	{Key: "core.system.timezone",              ValueType: "string", Default: "Asia/Jakarta", Description: "System default timezone", IsPublic: true},
	{Key: "core.system.default_lang",          ValueType: "string", Default: "id", Description: "System default language", IsPublic: true},
	{Key: "core.system.app_name",              ValueType: "string", Default: "DMS Platform", Description: "App name", IsPublic: true},
	{Key: "core.audit.retention_months",       ValueType: "int", Default: "24",  Description: "Audit log retention months"},
}
```

- [ ] **Step 2: Wire `Boot` and `MountRoutes` in `module.go`**

Replace `internal/modules/core/module.go` `Boot` and `MountRoutes` with:
```go
func (m *Module) Boot(ctx context.Context, deps modulekit.Deps) error {
	m.deps = deps

	personRepo := person.NewRepository(deps.DB)
	userRepo := user.NewRepository(deps.DB)
	sessionRepo := session.NewRepository(deps.DB)
	groupRepo := group.NewRepository(deps.DB)
	implRepo := group.NewImplicationRepo(deps.DB)
	permRepo := permission.NewRepository(deps.DB)
	checker := permission.NewChecker(deps.DB)
	menuRepo := menu.NewRepository(deps.DB)
	settingRepo := setting.NewRepository(deps.DB)
	store := setting.NewStore(settingRepo)
	auditRepo := audit.NewRepository(deps.DB)
	auditLogger := audit.NewLogger(auditRepo)

	m.personSvc = person.NewService(personRepo)
	m.userSvc = user.NewService(userRepo)
	m.groupSvc = group.NewService(groupRepo)
	m.checker = checker
	m.menuRepo = menuRepo
	m.settingRepo = settingRepo
	m.settingStore = store
	m.auditRepo = auditRepo
	m.auditLogger = auditLogger
	m.permRepo = permRepo
	m.implRepo = implRepo
	m.sessionRepo = sessionRepo
	m.userRepo = userRepo

	authCfg := auth.ServiceConfig{
		AbsoluteTimeout:   12 * time.Hour,
		MaxFailedAttempts: 5,
		LockoutMinutes:    15,
	}
	authSvc := auth.NewService(userRepo, sessionRepo, authCfg)
	authSvc.UsePasswordOps(auth.NewPasswordOps(userRepo, sessionRepo))
	m.authSvc = authSvc

	if err := audit.EnsurePartitions(ctx, deps.DB); err != nil {
		return err
	}
	if err := store.Refresh(ctx); err != nil {
		return err
	}

	return nil
}

func (m *Module) PostBootSync(ctx context.Context, mods []modulekit.Module) error {
	if err := permission.SyncFromModules(ctx, m.permRepo, mods); err != nil { return err }
	if err := menu.SyncFromModules(ctx, m.menuRepo, mods); err != nil { return err }
	if err := setting.SyncFromModules(ctx, m.settingRepo, mods); err != nil { return err }
	return m.settingStore.Refresh(ctx)
}

func (m *Module) MountRoutes(r chi.Router) {
	personHandler := person.NewHandler(m.personSvc)
	userHandler := user.NewHandler(m.userSvc)
	groupHandler := group.NewHandler(m.groupSvc)
	permHandler := permission.NewHandler(m.permRepo, m.checker)
	menuHandler := menu.NewHandler(m.menuRepo, m.checker)
	settingHandler := setting.NewHandler(m.settingRepo, m.settingStore)
	auditHandler := audit.NewHandler(m.auditRepo)
	authHandler := auth.NewHandler(m.authSvc, false /* cookieSecure */, 12*3600 /* maxAge */)

	// /auth/* mounted at root (no auth required on login)
	authHandler.Mount(r)

	// Everything else requires a valid session
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)

		personHandler.Mount(r)
		userHandler.Mount(r)
		groupHandler.Mount(r)
		permHandler.Mount(r)
		menuHandler.Mount(r)
		settingHandler.Mount(r)
		auditHandler.Mount(r)
	})
}
```

Also extend the `Module` struct fields at the top of `module.go`:
```go
type Module struct {
	deps         modulekit.Deps

	// services & repos populated by Boot
	personSvc    *person.Service
	userSvc      *user.Service
	groupSvc     *group.Service
	authSvc      *auth.Service
	checker      *permission.Checker
	permRepo     *permission.Repository
	implRepo     *group.ImplicationRepo
	menuRepo     *menu.Repository
	settingRepo  *setting.Repository
	settingStore *setting.Store
	auditRepo    *audit.Repository
	auditLogger  *audit.Logger
	sessionRepo  *session.Repository
	userRepo     *user.Repository
}
```

Add imports at top of `module.go`:
```go
import (
	"context"
	"embed"
	"io/fs"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/audit"
	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/core/group"
	"dms-2/internal/modules/core/menu"
	"dms-2/internal/modules/core/permission"
	"dms-2/internal/modules/core/person"
	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/setting"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/modulekit"
)
```

- [ ] **Step 3: Expose AuthAPI/PermissionAPI/AuditAPI/SettingAPI for Deps**

Add to `internal/modules/core/module.go`:
```go
// CoreAPIs returns interfaces that other modules consume via Deps.
// Called by cmd/server after Boot to fill modulekit.Deps for the next pass.
func (m *Module) CoreAPIs() (modulekit.AuthAPI, modulekit.PermissionAPI, modulekit.AuditAPI, modulekit.SettingAPI) {
	return coreAuthAPI{},
		corePermAPI{checker: m.checker},
		m.auditLogger,
		m.settingStore
}

type coreAuthAPI struct{}

func (coreAuthAPI) CurrentUserID(ctx context.Context) (int64, bool) {
	return auth.UserIDFromContext(ctx)
}

type corePermAPI struct{ checker *permission.Checker }

func (c corePermAPI) HasPermission(ctx context.Context, code string) bool {
	uid, _ := auth.UserIDFromContext(ctx)
	return c.checker.HasPermission(ctx, uid, code)
}
```

- [ ] **Step 4: Build the entire repo**

```powershell
go build ./...
```
Expected: clean.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/core
git commit -m "feat(core): wire Boot, PostBootSync, MountRoutes; expose API interfaces"
```

---

## Bootstrap — cmd binaries

### Task 37: `cmd/server/main.go` — application entrypoint

**Files:**
- Create: `cmd/server/main.go`

- [ ] **Step 1: Implement main**

Write to `cmd/server/main.go`:
```go
// Package main is the HTTP server binary for the DMS-2 platform.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dms-2/internal/modules/core"
	"dms-2/internal/platform/config"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/httpserver"
	"dms-2/internal/platform/log"
	"dms-2/internal/platform/modulekit"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}

	logger := log.New(cfg.Env)
	slog.SetDefault(logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Boot all registered modules (core registers via blank import in this binary).
	deps := modulekit.Deps{DB: pool, Logger: logger}
	ordered, err := modulekit.Boot(ctx, modulekit.Default, pool, deps, logger)
	if err != nil {
		logger.Error("module boot", "err", err)
		os.Exit(1)
	}

	// Find the core module to extract APIs for second-pass Deps.
	var coreMod *core.Module
	for _, m := range ordered {
		if cm, ok := m.(*core.Module); ok {
			coreMod = cm
			break
		}
	}
	if coreMod == nil {
		logger.Error("core module not found")
		os.Exit(1)
	}

	authAPI, permAPI, auditAPI, settingAPI := coreMod.CoreAPIs()
	deps.Auth = authAPI
	deps.Perm = permAPI
	deps.Audit = auditAPI
	deps.Setting = settingAPI

	// PostBoot: sync permission/menu/setting catalogs from all modules now that
	// core's repos are ready.
	if err := coreMod.PostBootSync(ctx, ordered); err != nil {
		logger.Error("post-boot sync", "err", err)
		os.Exit(1)
	}

	router := httpserver.BaseRouter(logger)
	// Session reader for all routes
	router.Use(coreMod.SessionMiddleware())

	router.Route("/api/v1", func(r chi.Router) {
		modulekit.MountAll(r, ordered)
	})

	srv := httpserver.New(":"+cfg.Port, router, logger)

	// graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		logger.Info("shutdown signal")
		shutdownCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = srv.Shutdown(shutdownCtx)
	}()

	if err := srv.Start(); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
```

Add `"github.com/go-chi/chi/v5"` import.

- [ ] **Step 2: Add `SessionMiddleware` helper to core module**

Append to `internal/modules/core/module.go`:
```go
func (m *Module) SessionMiddleware() func(http.Handler) http.Handler {
	return auth.SessionReader(m.sessionRepo)
}
```

Add `"net/http"` import.

- [ ] **Step 3: Build**

```powershell
go build ./cmd/server/
```
Expected: clean.

- [ ] **Step 4: Smoke test with docker-compose Postgres**

```powershell
docker compose up -d postgres
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
$env:PORT = "8080"
$env:ENV = "development"
$env:SESSION_COOKIE_SECURE = "false"
go run ./cmd/server
```
Expected log lines: `db connect ok`, `module: migrate {module=core...}`, `module: boot {module=core}`, `http: listening :8080`.

Test: `Invoke-WebRequest http://localhost:8080/api/v1/auth/login -Method POST -Body '{"username":"admin","password":"x"}' -ContentType "application/json"` → expected 401 (no user yet).

Stop with Ctrl+C.

- [ ] **Step 5: Commit**

```powershell
git add cmd/server internal/modules/core
git commit -m "feat(cmd/server): wire boot pipeline, session reader, graceful shutdown"
```

---

### Task 38: `cmd/seed/main.go` — initial admin bootstrap

**Files:**
- Create: `cmd/seed/main.go`

- [ ] **Step 1: Implement seed**

Write to `cmd/seed/main.go`:
```go
// Package main creates the first superadmin user if no user exists.
package main

import (
	"context"
	"fmt"
	"os"

	"dms-2/internal/modules/core/group"
	"dms-2/internal/modules/core/person"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/config"
	"dms-2/internal/platform/crypto"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/log"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	logger := log.New(cfg.Env)
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db connect", "err", err); os.Exit(1)
	}
	defer pool.Close()

	// Check if any user exists.
	var count int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM core_users`).Scan(&count); err != nil {
		logger.Error("count users", "err", err); os.Exit(1)
	}
	if count > 0 {
		logger.Info("seed: users already exist, skipping")
		return
	}

	pwd := os.Getenv("SEED_ADMIN_PASSWORD")
	if pwd == "" {
		random, err := crypto.RandomBase64URL(12)
		if err != nil { logger.Error("random pwd", "err", err); os.Exit(1) }
		pwd = random[:16]
		fmt.Fprintln(os.Stderr, "GENERATED ADMIN PASSWORD:", pwd)
	}
	name := getenvOr("SEED_ADMIN_NAME", "Admin Demo")
	email := getenvOr("SEED_ADMIN_EMAIL", "admin@dms.local")
	username := getenvOr("SEED_ADMIN_USERNAME", "admin")

	personRepo := person.NewRepository(pool)
	userRepo := user.NewRepository(pool)
	groupRepo := group.NewRepository(pool)

	p, err := personRepo.Create(ctx, person.CreateInput{FullName: name, Email: email})
	if err != nil { logger.Error("create person", "err", err); os.Exit(1) }

	hash, err := crypto.HashPassword(pwd)
	if err != nil { logger.Error("hash pwd", "err", err); os.Exit(1) }

	u, err := userRepo.Create(ctx, p.ID, username, hash)
	if err != nil { logger.Error("create user", "err", err); os.Exit(1) }

	// must_change_password = true so admin is forced to change on first login
	if err := userRepo.UpdatePasswordHash(ctx, u.ID, hash, true); err != nil {
		logger.Error("set must_change_password", "err", err); os.Exit(1)
	}

	super, err := groupRepo.GetByCode(ctx, "core.superadmin")
	if err != nil { logger.Error("get superadmin group", "err", err); os.Exit(1) }
	if err := groupRepo.AssignUser(ctx, u.ID, super.ID, u.ID); err != nil {
		logger.Error("assign group", "err", err); os.Exit(1)
	}

	logger.Info("seed: admin created", "username", username, "user_id", u.ID)
}

func getenvOr(k, fb string) string {
	if v := os.Getenv(k); v != "" { return v }
	return fb
}
```

- [ ] **Step 2: Build & run**

```powershell
go build ./cmd/seed/
go run ./cmd/seed
```

(Assumes Postgres up + migrations applied via prior server start.)

Expected output: `seed: admin created username=admin user_id=1`.

- [ ] **Step 3: Test login with seeded admin**

Start server again, then:
```powershell
Invoke-WebRequest http://localhost:8080/api/v1/auth/login -Method POST `
  -Body '{"username":"admin","password":"changeme123"}' -ContentType "application/json"
```
Expected: 200 with response containing `must_change_password: true`.

- [ ] **Step 4: Commit**

```powershell
git add cmd/seed
git commit -m "feat(cmd/seed): initial admin bootstrap, env or generated password"
```

---

### Task 39: `cmd/migrate/main.go` — standalone migration CLI

**Files:**
- Create: `cmd/migrate/main.go`

- [ ] **Step 1: Implement migrate CLI**

Write to `cmd/migrate/main.go`:
```go
// Package main runs module migrations without starting the HTTP server.
// Useful for CI/CD pipelines that want to run migrations as a separate step.
package main

import (
	"context"
	"fmt"
	"os"

	"dms-2/internal/platform/config"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/log"
	"dms-2/internal/platform/modulekit"

	_ "dms-2/internal/modules/core"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: migrate <up|status>")
		os.Exit(2)
	}
	cmd := os.Args[1]

	cfg, err := config.Load()
	if err != nil { fmt.Fprintln(os.Stderr, "config:", err); os.Exit(1) }
	logger := log.New(cfg.Env)
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil { logger.Error("db connect", "err", err); os.Exit(1) }
	defer pool.Close()

	switch cmd {
	case "up":
		if err := modulekit.EnsureMigrationsTable(ctx, pool); err != nil {
			logger.Error("ensure migrations table", "err", err); os.Exit(1)
		}
		ordered, err := modulekit.Default.Resolve()
		if err != nil { logger.Error("resolve", "err", err); os.Exit(1) }
		for _, m := range ordered {
			logger.Info("migrate", "module", m.Name(), "version", m.Version())
			if err := modulekit.RunMigrations(ctx, pool, m); err != nil {
				logger.Error("migrate failed", "module", m.Name(), "err", err); os.Exit(1)
			}
		}
		logger.Info("all migrations applied")

	case "status":
		rows, err := pool.Query(ctx, `SELECT module_name, MAX(version) FROM core_module_migrations GROUP BY module_name`)
		if err != nil { logger.Error("query", "err", err); os.Exit(1) }
		defer rows.Close()
		for rows.Next() {
			var name string
			var version int
			_ = rows.Scan(&name, &version)
			fmt.Printf("%-20s applied version: %d\n", name, version)
		}

	default:
		fmt.Fprintln(os.Stderr, "unknown command:", cmd)
		os.Exit(2)
	}
}
```

- [ ] **Step 2: Build & test**

```powershell
go build ./cmd/migrate/
go run ./cmd/migrate up
go run ./cmd/migrate status
```
Expected: prints `core applied version: 2` (or higher).

- [ ] **Step 3: Commit**

```powershell
git add cmd/migrate
git commit -m "feat(cmd/migrate): standalone migration CLI"
```

---

### Task 40: Wire `core.admin` group with default permissions and add seed integration

**Files:**
- Modify: `internal/modules/core/module.go` (add PostBootSync admin grants)

- [ ] **Step 1: Update PostBootSync to grant baseline admin permissions**

Replace the body of `PostBootSync` in `internal/modules/core/module.go`:
```go
func (m *Module) PostBootSync(ctx context.Context, mods []modulekit.Module) error {
	if err := permission.SyncFromModules(ctx, m.permRepo, mods); err != nil { return err }
	if err := menu.SyncFromModules(ctx, m.menuRepo, mods); err != nil { return err }
	if err := setting.SyncFromModules(ctx, m.settingRepo, mods); err != nil { return err }
	if err := m.settingStore.Refresh(ctx); err != nil { return err }

	// Grant baseline admin permissions to core.admin group
	admin, err := group.NewRepository(m.deps.DB).GetByCode(ctx, "core.admin")
	if err != nil { return err }
	adminPerms := []string{
		"core.person.read", "core.person.write", "core.person.delete",
		"core.user.read", "core.user.write", "core.user.delete", "core.user.reset_password",
		"core.group.read", "core.group.write", "core.group.assign",
		"core.permission.read",
		"core.audit.read",
		"core.setting.read",
		"core.module.read",
		"core.session.read", "core.session.revoke",
	}
	for _, p := range adminPerms {
		if err := m.permRepo.GrantToGroup(ctx, admin.ID, p); err != nil { return err }
	}
	return nil
}
```

Add `"dms-2/internal/modules/core/group"` import if not already present.

- [ ] **Step 2: Verify**

```powershell
docker compose down -v       # wipe DB
docker compose up -d postgres
go run ./cmd/migrate up
go run ./cmd/seed
go run ./cmd/server &
# Sleep, then:
Invoke-WebRequest http://localhost:8080/api/v1/auth/login -Method POST `
  -Body '{"username":"admin","password":"changeme123"}' -ContentType "application/json" `
  -SessionVariable s
Invoke-WebRequest http://localhost:8080/api/v1/menus/me -WebSession $s
```
Expected: `/menus/me` returns the Administration app tree.

- [ ] **Step 3: Commit**

```powershell
git add internal/modules/core
git commit -m "feat(core): post-boot grant baseline permissions to core.admin"
```

---

## Frontend

### Task 41: Vite + React + TypeScript scaffold

**Files:**
- Create `web/` with Vite template

- [ ] **Step 1: Scaffold**

```powershell
cd D:\DMS-2\web
npm create vite@latest . -- --template react-ts
```
Accept the prompts.

- [ ] **Step 2: Install dependencies**

```powershell
npm install
npm install @tanstack/react-query react-router-dom react-hook-form zod @hookform/resolvers
npm install lucide-react
npm install -D tailwindcss postcss autoprefixer @types/node
npx tailwindcss init -p
```

- [ ] **Step 3: Configure Tailwind**

Edit `web/tailwind.config.js`:
```js
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: { extend: {} },
  plugins: [],
};
```

Replace `web/src/index.css` content:
```css
@tailwind base;
@tailwind components;
@tailwind utilities;

:root { color-scheme: light dark; }
body { margin: 0; font-family: ui-sans-serif, system-ui, sans-serif; }
```

- [ ] **Step 4: Configure Vite proxy**

Replace `web/vite.config.ts`:
```ts
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
  build: { outDir: 'dist' },
});
```

- [ ] **Step 5: Commit**

```powershell
cd D:\DMS-2
git add web
git commit -m "feat(web): Vite + React + TS scaffold with Tailwind, proxy to Go server"
```

---

### Task 42: API client + auth context + login page

**Files:**
- Create: `web/src/api/client.ts`
- Create: `web/src/api/types.ts`
- Create: `web/src/app/auth/AuthContext.tsx`
- Create: `web/src/app/auth/LoginPage.tsx`
- Modify: `web/src/main.tsx`, `web/src/App.tsx`

- [ ] **Step 1: API types & client**

Write to `web/src/api/types.ts`:
```ts
export type ApiResponse<T> = { data: T; meta?: Record<string, any> };
export type ApiErrorBody = { code: string; message: string; fields?: Record<string, string[]>; trace_id?: string };

export class ApiError extends Error {
  constructor(public status: number, public body: ApiErrorBody) {
    super(`${body.code}: ${body.message}`);
  }
}

export type CurrentUser = { id: number; username: string; full_name?: string };
export type Permission = { code: string; module: string; resource: string; action: string };
export type MenuNode = {
  id: number; module: string; code: string;
  label: string; icon?: string; route?: string;
  is_app: boolean; sequence: number;
  children?: MenuNode[];
};
```

Write to `web/src/api/client.ts`:
```ts
import { ApiError, ApiErrorBody, ApiResponse } from './types';

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/api/v1${path}`, {
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', ...(init?.headers ?? {}) },
    ...init,
  });
  if (res.status === 204) return undefined as T;
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return (json as ApiResponse<T>).data;
}
```

- [ ] **Step 2: Auth context**

Write to `web/src/app/auth/AuthContext.tsx`:
```tsx
import { createContext, ReactNode, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { api } from '../../api/client';
import { CurrentUser, MenuNode } from '../../api/types';

type LoginResponse = { user_id: number; must_change_password: boolean };

type AuthState = {
  user: CurrentUser | null;
  menus: MenuNode[];
  mustChangePassword: boolean;
  ready: boolean;
};

type AuthApi = AuthState & {
  login(username: string, password: string): Promise<void>;
  logout(): Promise<void>;
  refreshMenus(): Promise<void>;
};

const Ctx = createContext<AuthApi | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>({
    user: null, menus: [], mustChangePassword: false, ready: false,
  });

  const refreshMenus = useCallback(async () => {
    try {
      const menus = await api<MenuNode[]>('/menus/me');
      setState((s) => ({ ...s, menus }));
    } catch {
      // ignore; menus will be empty
    }
  }, []);

  useEffect(() => {
    // optimistic: try to fetch menus; if it works we're authenticated
    (async () => {
      try {
        const menus = await api<MenuNode[]>('/menus/me');
        setState({ user: null, menus, mustChangePassword: false, ready: true });
      } catch {
        setState((s) => ({ ...s, ready: true }));
      }
    })();
  }, []);

  const login = useCallback(async (username: string, password: string) => {
    const res = await api<LoginResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    });
    await refreshMenus();
    setState((s) => ({
      ...s,
      user: { id: res.user_id, username },
      mustChangePassword: res.must_change_password,
    }));
  }, [refreshMenus]);

  const logout = useCallback(async () => {
    await api<void>('/auth/logout', { method: 'POST' });
    setState({ user: null, menus: [], mustChangePassword: false, ready: true });
  }, []);

  const value = useMemo(() => ({ ...state, login, logout, refreshMenus }), [state, login, logout, refreshMenus]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthApi {
  const v = useContext(Ctx);
  if (!v) throw new Error('useAuth outside AuthProvider');
  return v;
}
```

- [ ] **Step 3: Login page**

Write to `web/src/app/auth/LoginPage.tsx`:
```tsx
import { FormEvent, useState } from 'react';
import { useAuth } from './AuthContext';
import { ApiError } from '../../api/types';

export function LoginPage() {
  const { login } = useAuth();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await login(username, password);
    } catch (err) {
      if (err instanceof ApiError) setError(err.body.message);
      else setError('Login failed');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-slate-900 text-white">
      <form onSubmit={onSubmit} className="bg-slate-800 p-8 rounded-lg w-full max-w-sm space-y-3">
        <h1 className="text-xl font-semibold">Selamat Datang</h1>
        <p className="text-sm text-slate-400">Masuk ke akun Anda</p>
        <input
          className="w-full bg-slate-900 border border-slate-700 rounded px-3 py-2"
          placeholder="Username"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          required
          autoFocus
        />
        <input
          className="w-full bg-slate-900 border border-slate-700 rounded px-3 py-2"
          type="password"
          placeholder="Password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          required
        />
        {error && <div className="text-red-400 text-sm">{error}</div>}
        <button
          className="w-full bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 rounded py-2 font-medium"
          disabled={busy}
        >
          {busy ? 'Memproses...' : 'Masuk'}
        </button>
      </form>
    </div>
  );
}
```

- [ ] **Step 4: Wire App.tsx**

Replace `web/src/App.tsx`:
```tsx
import { useAuth } from './app/auth/AuthContext';
import { LoginPage } from './app/auth/LoginPage';
import { Layout } from './app/shell/Layout';

export default function App() {
  const { user, ready, menus } = useAuth();
  if (!ready) return <div className="p-8">Loading…</div>;
  if (!user && menus.length === 0) return <LoginPage />;
  return <Layout />;
}
```

Replace `web/src/main.tsx`:
```tsx
import React from 'react';
import ReactDOM from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { BrowserRouter } from 'react-router-dom';
import App from './App';
import { AuthProvider } from './app/auth/AuthContext';
import './index.css';

const queryClient = new QueryClient();

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <AuthProvider>
          <App />
        </AuthProvider>
      </BrowserRouter>
    </QueryClientProvider>
  </React.StrictMode>,
);
```

- [ ] **Step 5: Stub Layout (real version next task)**

Write to `web/src/app/shell/Layout.tsx`:
```tsx
import { useAuth } from '../auth/AuthContext';

export function Layout() {
  const { user, menus, logout } = useAuth();
  return (
    <div className="min-h-screen bg-slate-950 text-white p-6">
      <header className="flex justify-between mb-6">
        <h1>DMS Platform</h1>
        <button onClick={logout} className="px-3 py-1 bg-slate-800 rounded">Logout</button>
      </header>
      <pre className="text-xs opacity-60">user: {JSON.stringify(user)}</pre>
      <pre className="text-xs opacity-60">menus: {JSON.stringify(menus, null, 2)}</pre>
    </div>
  );
}
```

- [ ] **Step 6: Run dev and log in**

```powershell
cd D:\DMS-2\web
npm run dev
```

Open http://localhost:5173, log in as `admin / changeme123`. Expected: menus JSON rendered.

- [ ] **Step 7: Commit**

```powershell
cd D:\DMS-2
git add web
git commit -m "feat(web): API client, auth context, login page, stub layout"
```

---

### Task 43: Layout shell with AppSwitcher / Sidebar / Topbar

**Files:**
- Modify: `web/src/app/shell/Layout.tsx`
- Create: `web/src/app/shell/AppSwitcher.tsx`
- Create: `web/src/app/shell/Sidebar.tsx`
- Create: `web/src/app/shell/Topbar.tsx`
- Modify: `web/src/App.tsx` to use React Router

- [ ] **Step 1: AppSwitcher (left column)**

Write to `web/src/app/shell/AppSwitcher.tsx`:
```tsx
import { useNavigate, useLocation } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';

export function AppSwitcher() {
  const { menus } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const apps = menus.filter((m) => m.is_app);

  return (
    <div className="w-14 bg-indigo-950 flex flex-col items-center py-2 gap-2">
      {apps.map((a) => {
        const active = a.code && loc.pathname.startsWith('/' + a.code.split('.')[1]);
        return (
          <button
            key={a.code}
            title={a.label}
            onClick={() => {
              const firstLeaf = a.children?.find((c) => c.route);
              if (firstLeaf?.route) nav(firstLeaf.route);
            }}
            className={`w-9 h-9 rounded-lg flex items-center justify-center text-xs ${
              active ? 'bg-white/20 text-white' : 'bg-white/5 text-white/60 hover:bg-white/10'
            }`}
          >
            {a.icon ? a.icon[0].toUpperCase() : a.label[0]}
          </button>
        );
      })}
    </div>
  );
}
```

- [ ] **Step 2: Sidebar**

Write to `web/src/app/shell/Sidebar.tsx`:
```tsx
import { Link, useLocation } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { MenuNode } from '../../api/types';

export function Sidebar() {
  const { menus } = useAuth();
  const loc = useLocation();

  // Find the current app from the URL prefix
  const currentApp = menus.find((m) => {
    if (!m.is_app) return false;
    return loc.pathname.startsWith('/' + (m.code.split('.')[1] ?? ''));
  });

  const items = currentApp?.children ?? [];

  return (
    <aside className="w-56 bg-slate-900 border-r border-white/5 py-3 text-sm">
      <div className="px-4 mb-2 text-xs uppercase tracking-wider text-white/40">
        {currentApp?.label ?? '—'}
      </div>
      {items.map((m) => renderItem(m, loc.pathname))}
    </aside>
  );
}

function renderItem(m: MenuNode, currentPath: string) {
  if (m.route) {
    const active = currentPath === m.route;
    return (
      <Link
        key={m.code}
        to={m.route}
        className={`block px-4 py-1.5 ${
          active ? 'bg-indigo-600/20 text-white border-l-2 border-indigo-500' : 'text-white/75 hover:bg-white/5'
        }`}
      >
        {m.label}
      </Link>
    );
  }
  // section header (no route)
  return (
    <div key={m.code} className="px-4 mt-3 mb-1 text-xs uppercase tracking-wider text-white/40">
      {m.label}
    </div>
  );
}
```

- [ ] **Step 3: Topbar**

Write to `web/src/app/shell/Topbar.tsx`:
```tsx
import { useState } from 'react';
import { useAuth } from '../auth/AuthContext';

export function Topbar() {
  const { user, logout } = useAuth();
  const [open, setOpen] = useState(false);
  return (
    <header className="h-11 bg-slate-900 border-b border-white/5 px-4 flex items-center justify-between text-sm">
      <div className="text-white/70" />
      <div className="relative">
        <button
          onClick={() => setOpen((o) => !o)}
          className="flex items-center gap-2 hover:text-white"
        >
          <div className="w-7 h-7 rounded-full bg-indigo-600 flex items-center justify-center text-xs font-bold">
            {(user?.username ?? '?').slice(0, 2).toUpperCase()}
          </div>
          <span>{user?.username ?? 'Guest'} ▾</span>
        </button>
        {open && (
          <div className="absolute right-0 top-9 bg-slate-800 border border-white/10 rounded shadow-lg w-48">
            <button onClick={logout} className="w-full text-left px-3 py-2 hover:bg-white/5">
              Logout
            </button>
          </div>
        )}
      </div>
    </header>
  );
}
```

- [ ] **Step 4: Update Layout to be 3-zone with Router outlet**

Replace `web/src/app/shell/Layout.tsx`:
```tsx
import { Outlet } from 'react-router-dom';
import { AppSwitcher } from './AppSwitcher';
import { Sidebar } from './Sidebar';
import { Topbar } from './Topbar';

export function Layout() {
  return (
    <div className="min-h-screen flex bg-slate-950 text-white">
      <AppSwitcher />
      <div className="flex-1 flex flex-col">
        <Topbar />
        <div className="flex flex-1">
          <Sidebar />
          <main className="flex-1 p-6 overflow-auto">
            <Outlet />
          </main>
        </div>
      </div>
    </div>
  );
}
```

- [ ] **Step 5: Update App.tsx for router**

Replace `web/src/App.tsx`:
```tsx
import { Suspense, lazy } from 'react';
import { Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './app/auth/AuthContext';
import { LoginPage } from './app/auth/LoginPage';
import { Layout } from './app/shell/Layout';

const AdminModule = lazy(() => import('./modules/core'));

export default function App() {
  const { user, ready, menus } = useAuth();
  if (!ready) return <div className="p-8">Loading…</div>;

  const authenticated = menus.length > 0 || !!user;
  if (!authenticated) return <LoginPage />;

  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Navigate to="/admin/users" replace />} />
        <Route path="/admin/*" element={
          <Suspense fallback={<div>Loading…</div>}>
            <AdminModule />
          </Suspense>
        } />
      </Route>
    </Routes>
  );
}
```

- [ ] **Step 6: Stub modules/core**

Create `web/src/modules/core/index.tsx`:
```tsx
import { Routes, Route, Navigate } from 'react-router-dom';

export default function CoreModule() {
  return (
    <Routes>
      <Route index element={<Navigate to="users" replace />} />
      <Route path="users" element={<div>User list (todo Task 44)</div>} />
      <Route path="persons" element={<div>Persons (todo)</div>} />
      <Route path="groups" element={<div>Groups (todo)</div>} />
      <Route path="permissions" element={<div>Permissions (todo)</div>} />
      <Route path="modules" element={<div>Modules (todo)</div>} />
      <Route path="settings" element={<div>Settings (todo)</div>} />
      <Route path="audit" element={<div>Audit Log (todo)</div>} />
      <Route path="sessions" element={<div>Sessions (todo)</div>} />
    </Routes>
  );
}
```

- [ ] **Step 7: Run dev & verify layout**

Open http://localhost:5173, login as admin. Expected: 3-zone layout with app icon left, sidebar with menu items, topbar, main area shows "User list (todo Task 44)".

- [ ] **Step 8: Commit**

```powershell
git add web
git commit -m "feat(web): 3-zone layout shell (app switcher, sidebar, topbar) + lazy core module"
```

---

### Task 44: User list & detail pages with TanStack Query

**Files:**
- Create: `web/src/modules/core/users/UsersListPage.tsx`
- Create: `web/src/modules/core/users/api.ts`
- Modify: `web/src/modules/core/index.tsx` (wire route)

- [ ] **Step 1: API hooks**

Write to `web/src/modules/core/users/api.ts`:
```ts
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '../../../api/client';

export type User = {
  id: number;
  person_id: number;
  username: string;
  active: boolean;
  must_change_password: boolean;
  last_login_at?: string;
};

export type ListMeta = { page: number; page_size: number; total: number; total_pages: number };

export function useUsers(page = 1, pageSize = 20) {
  return useQuery({
    queryKey: ['users', page, pageSize],
    queryFn: async () => {
      const res = await fetch(`/api/v1/users?page=${page}&page_size=${pageSize}`, {
        credentials: 'same-origin',
      });
      const j = await res.json();
      return { items: j.data as User[], meta: j.meta as ListMeta };
    },
  });
}

export function useCreateUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { person_id: number; username: string; password: string }) =>
      api<User>('/users', { method: 'POST', body: JSON.stringify(input) }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['users'] }),
  });
}
```

- [ ] **Step 2: List page**

Write to `web/src/modules/core/users/UsersListPage.tsx`:
```tsx
import { useState } from 'react';
import { useUsers } from './api';

export function UsersListPage() {
  const [page, setPage] = useState(1);
  const { data, isLoading, error } = useUsers(page, 20);

  if (isLoading) return <div>Loading…</div>;
  if (error) return <div className="text-red-400">Error: {String(error)}</div>;

  return (
    <div>
      <h1 className="text-xl font-semibold mb-4">Users</h1>
      <table className="w-full text-sm">
        <thead>
          <tr className="text-left text-white/60 border-b border-white/10">
            <th className="py-2">ID</th>
            <th>Username</th>
            <th>Active</th>
            <th>Must Change PW</th>
          </tr>
        </thead>
        <tbody>
          {data?.items.map((u) => (
            <tr key={u.id} className="border-b border-white/5">
              <td className="py-2">{u.id}</td>
              <td>{u.username}</td>
              <td>{u.active ? 'Yes' : 'No'}</td>
              <td>{u.must_change_password ? 'Yes' : 'No'}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="mt-4 flex gap-2 text-sm">
        <button
          className="px-2 py-1 bg-slate-800 rounded disabled:opacity-50"
          onClick={() => setPage((p) => Math.max(1, p - 1))}
          disabled={page === 1}
        >Prev</button>
        <span>Page {page} / {data?.meta.total_pages ?? 1}</span>
        <button
          className="px-2 py-1 bg-slate-800 rounded disabled:opacity-50"
          onClick={() => setPage((p) => p + 1)}
          disabled={page >= (data?.meta.total_pages ?? 1)}
        >Next</button>
      </div>
    </div>
  );
}
```

- [ ] **Step 3: Wire route**

Update `web/src/modules/core/index.tsx`:
```tsx
import { Routes, Route, Navigate } from 'react-router-dom';
import { UsersListPage } from './users/UsersListPage';

export default function CoreModule() {
  return (
    <Routes>
      <Route index element={<Navigate to="users" replace />} />
      <Route path="users" element={<UsersListPage />} />
      <Route path="persons" element={<div>Persons (placeholder)</div>} />
      <Route path="groups" element={<div>Groups (placeholder)</div>} />
      <Route path="permissions" element={<div>Permissions (placeholder)</div>} />
      <Route path="modules" element={<div>Modules (placeholder)</div>} />
      <Route path="settings" element={<div>Settings (placeholder)</div>} />
      <Route path="audit" element={<div>Audit Log (placeholder)</div>} />
      <Route path="sessions" element={<div>Sessions (placeholder)</div>} />
    </Routes>
  );
}
```

- [ ] **Step 4: Verify**

Run dev, login, navigate to `/admin/users`. Expect table with seeded admin user.

- [ ] **Step 5: Commit**

```powershell
git add web
git commit -m "feat(web/core): users list page with TanStack Query pagination"
```

---

### Task 45: Change password page (forced flow)

**Files:**
- Create: `web/src/app/auth/ChangePasswordPage.tsx`
- Modify: `web/src/App.tsx`

- [ ] **Step 1: Page**

Write to `web/src/app/auth/ChangePasswordPage.tsx`:
```tsx
import { FormEvent, useState } from 'react';
import { api } from '../../api/client';
import { useAuth } from './AuthContext';
import { ApiError } from '../../api/types';

export function ChangePasswordPage() {
  const { refreshMenus } = useAuth();
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    if (next.length < 10) { setError('Password minimal 10 karakter'); return; }
    if (next !== confirm) { setError('Konfirmasi tidak cocok'); return; }
    setBusy(true);
    try {
      await api<void>('/auth/change-password', {
        method: 'POST', body: JSON.stringify({ current, new: next }),
      });
      // forced reload — session invalidated server-side; redirect to login
      window.location.href = '/';
    } catch (err) {
      if (err instanceof ApiError) setError(err.body.message);
      else setError('Gagal mengubah password');
      setBusy(false);
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-slate-900 text-white">
      <form onSubmit={onSubmit} className="bg-slate-800 p-8 rounded-lg w-full max-w-sm space-y-3">
        <h1 className="text-xl font-semibold">Ubah Password</h1>
        <input className="w-full bg-slate-900 rounded px-3 py-2" type="password" placeholder="Password saat ini"
               value={current} onChange={(e) => setCurrent(e.target.value)} required />
        <input className="w-full bg-slate-900 rounded px-3 py-2" type="password" placeholder="Password baru (min 10)"
               value={next} onChange={(e) => setNext(e.target.value)} required />
        <input className="w-full bg-slate-900 rounded px-3 py-2" type="password" placeholder="Konfirmasi password baru"
               value={confirm} onChange={(e) => setConfirm(e.target.value)} required />
        {error && <div className="text-red-400 text-sm">{error}</div>}
        <button className="w-full bg-indigo-600 hover:bg-indigo-500 rounded py-2 font-medium disabled:opacity-50" disabled={busy}>
          {busy ? 'Memproses…' : 'Simpan'}
        </button>
      </form>
    </div>
  );
}
```

- [ ] **Step 2: Wire forced redirect**

Update `web/src/App.tsx` to redirect on `mustChangePassword`:
```tsx
import { Suspense, lazy } from 'react';
import { Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './app/auth/AuthContext';
import { LoginPage } from './app/auth/LoginPage';
import { ChangePasswordPage } from './app/auth/ChangePasswordPage';
import { Layout } from './app/shell/Layout';

const AdminModule = lazy(() => import('./modules/core'));

export default function App() {
  const { user, ready, menus, mustChangePassword } = useAuth();
  if (!ready) return <div className="p-8">Loading…</div>;
  const authenticated = menus.length > 0 || !!user;
  if (!authenticated) return <LoginPage />;
  if (mustChangePassword) return <ChangePasswordPage />;

  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Navigate to="/admin/users" replace />} />
        <Route path="/admin/*" element={
          <Suspense fallback={<div>Loading…</div>}><AdminModule /></Suspense>
        } />
      </Route>
    </Routes>
  );
}
```

- [ ] **Step 3: Commit**

```powershell
git add web
git commit -m "feat(web): change-password page enforced on must_change_password"
```

---

## Deployment

### Task 46: Multi-stage Dockerfile + embed React in Go binary

**Files:**
- Create: `Dockerfile`
- Modify: `internal/platform/httpserver/static.go` (embed React build)
- Modify: `cmd/server/main.go` to mount static

- [ ] **Step 1: Embedded static handler**

Write to `internal/platform/httpserver/static.go`:
```go
package httpserver

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// staticFS is populated by build tag stub or by Dockerfile copying React build.
// During Go-only dev (no React build), embed is empty.
//
//go:embed all:webdist
var staticFS embed.FS

// StaticHandler serves the React SPA. Routes that don't exist as a file
// fall back to index.html (for client-side routing).
func StaticHandler() http.Handler {
	sub, err := fs.Sub(staticFS, "webdist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// API routes already mounted before this fallback
		// If file does not exist, serve index.html for SPA routing
		f, err := sub.Open(strings.TrimPrefix(r.URL.Path, "/"))
		if err != nil || isDir(f) {
			r2 := *r
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, &r2)
			return
		}
		_ = f.Close()
		fileServer.ServeHTTP(w, r)
	})
}

func isDir(f fs.File) bool {
	if f == nil { return false }
	stat, err := f.Stat()
	if err != nil { return false }
	return stat.IsDir()
}
```

Create placeholder `internal/platform/httpserver/webdist/.gitkeep` so `//go:embed` works in dev.

- [ ] **Step 2: Mount static in main**

In `cmd/server/main.go`, after `modulekit.MountAll(...)`:
```go
router.Handle("/*", httpserver.StaticHandler())
```

- [ ] **Step 3: Dockerfile**

Write to `Dockerfile`:
```dockerfile
# Stage 1: build React
FROM node:20-alpine AS web
WORKDIR /app/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: build Go
FROM golang:1.22-alpine AS gobuild
RUN apk add --no-cache git
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /app/web/dist /src/internal/platform/httpserver/webdist
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/migrate ./cmd/migrate
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/seed ./cmd/seed

# Stage 3: runtime
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=gobuild /out/server /usr/local/bin/server
COPY --from=gobuild /out/migrate /usr/local/bin/migrate
COPY --from=gobuild /out/seed /usr/local/bin/seed
EXPOSE 8080
ENV ENV=production
USER nobody
CMD ["/usr/local/bin/server"]
```

- [ ] **Step 4: Build image**

```powershell
docker build -t dms-2:dev .
```
Expected: successful image build.

- [ ] **Step 5: Commit**

```powershell
git add Dockerfile internal/platform/httpserver cmd/server
git commit -m "feat(deploy): multi-stage Dockerfile with embedded React build"
```

---

### Task 47: CI workflow (GitHub Actions)

**Files:**
- Create: `.github/workflows/ci.yml`

- [ ] **Step 1: Workflow**

Write to `.github/workflows/ci.yml`:
```yaml
name: CI
on:
  push: { branches: [main] }
  pull_request:

jobs:
  go:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:16-alpine
        env:
          POSTGRES_USER: test
          POSTGRES_PASSWORD: test
          POSTGRES_DB: test
        ports: ['5432:5432']
        options: >-
          --health-cmd="pg_isready -U test"
          --health-interval=5s --health-timeout=5s --health-retries=10
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: '1.22' }
      - run: go vet ./...
      - run: go test -race -count=1 ./...
      - env:
          DATABASE_URL: postgres://test:test@localhost:5432/test?sslmode=disable
        run: go test -tags=integration -count=1 ./...

  web:
    runs-on: ubuntu-latest
    defaults: { run: { working-directory: web } }
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with: { node-version: '20', cache: 'npm', cache-dependency-path: web/package-lock.json }
      - run: npm ci
      - run: npm run build

  docker:
    needs: [go, web]
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: docker/build-push-action@v6
        with: { context: ., tags: dms-2:ci, load: true }
```

- [ ] **Step 2: Commit**

```powershell
git add .github
git commit -m "ci: GitHub Actions workflow (Go tests + integration + web build + docker)"
```

---

### Task 48: Playwright smoke test

**Files:**
- Create: `web/playwright.config.ts`
- Create: `web/tests/smoke.spec.ts`
- Modify: `web/package.json` (add scripts)

- [ ] **Step 1: Install Playwright**

```powershell
cd D:\DMS-2\web
npm install -D @playwright/test
npx playwright install --with-deps chromium
```

- [ ] **Step 2: Config**

Write to `web/playwright.config.ts`:
```ts
import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  use: { baseURL: 'http://localhost:8080', headless: true },
  workers: 1,
});
```

- [ ] **Step 3: Smoke test**

Write to `web/tests/smoke.spec.ts`:
```ts
import { expect, test } from '@playwright/test';

test('admin can log in and see users list', async ({ page }) => {
  await page.goto('/');
  await page.fill('input[placeholder="Username"]', 'admin');
  await page.fill('input[placeholder="Password"]', 'changeme123');
  await page.click('button:has-text("Masuk")');

  // Must change password flow expected
  await expect(page.locator('h1:has-text("Ubah Password")')).toBeVisible();
});
```

- [ ] **Step 4: Add scripts**

In `web/package.json` `scripts`:
```json
{
  "scripts": {
    "test:e2e": "playwright test"
  }
}
```

- [ ] **Step 5: Run (manually)**

Build binary with embedded React (`go build ./cmd/server` after `cd web && npm run build && cp -r dist ../internal/platform/httpserver/webdist`), start it, then:

```powershell
cd D:\DMS-2\web
npm run test:e2e
```

Expected: test passes (login → change-password page).

- [ ] **Step 6: Commit**

```powershell
git add web
git commit -m "test(e2e): Playwright smoke covering login + change-password flow"
```

---

## Finishing

### Task 49: README finalization & manual verification

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Update README with verified quickstart**

Replace `README.md`:
```markdown
# DMS-2 Platform

Modular monolith platform foundation (Go + React + Postgres) for building DMS, HRIS, ERP, etc.

## Quickstart (development)

```powershell
# 1. Start Postgres
docker compose up -d postgres

# 2. Copy env
copy .env.example .env
# Edit .env if needed

# 3. Run migrations
go run ./cmd/migrate up

# 4. Seed admin (prints generated password if SEED_ADMIN_PASSWORD not set)
go run ./cmd/seed

# 5. Start Go server (terminal 1)
go run ./cmd/server

# 6. Start Vite dev server (terminal 2)
cd web && npm install && npm run dev
```

Open http://localhost:5173 and log in as `admin` with the password from step 4.

## Tests

```powershell
go test ./...                       # unit tests
go test -tags=integration ./...     # integration tests (requires Postgres)
cd web && npm run test:e2e          # E2E (requires running server)
```

## Production build

```powershell
docker build -t dms-2:latest .
docker run -p 8080:8080 -e DATABASE_URL=postgres://... dms-2:latest
```

## Layout

| Path | Purpose |
|---|---|
| `cmd/server` | HTTP server entrypoint |
| `cmd/migrate` | Migration CLI |
| `cmd/seed` | Initial admin bootstrap |
| `internal/platform/` | Cross-cutting: db, log, config, crypto, httpserver, **modulekit** |
| `internal/modules/core/` | Core module: person, user, auth, group, permission, menu, setting, audit |
| `web/` | React frontend |
| `docs/superpowers/specs/` | Design specifications |
| `docs/superpowers/plans/` | Implementation plans |

See `docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md` for full architecture.
```

- [ ] **Step 2: Manual full-flow verification**

Run the entire quickstart from a fresh clone. Verify:
1. Docker postgres comes up.
2. Migrations apply cleanly.
3. Seed creates admin.
4. Login via UI works.
5. Force-change-password screen appears; new password accepted.
6. After login, sidebar shows Administration menu, Users page lists admin.
7. Logout clears cookie; revisiting redirects to login.

- [ ] **Step 3: Commit**

```powershell
git add README.md
git commit -m "docs: finalize README with verified quickstart"
```

---

## Self-Review Notes (writing-plans skill)

This section is for the engineer (or supervising agent) running the plan — NOT a task to implement.

**Spec coverage** — each requirement in the spec is covered by one or more tasks:

| Spec section | Tasks |
|---|---|
| §3 Project layout | 1, 2 |
| §3 Stack choices | 3-8 (platform), 13, 41 (web) |
| §4 Module system | 10-14 |
| §5 Schema (full SQL) | 15 |
| §5 Seed | 15, 38, 40 |
| §6 Auth flow | 22-27 |
| §6 Brute-force protection | 22, 25 |
| §6 Password reset | 26 |
| §6 Session lifecycle | 24, 27 |
| §7 RBAC: groups + DAG | 28, 29 |
| §7 Permission catalog + sync | 30, 31, 32, 36 |
| §7 RequirePermission | 31 |
| §7 Superadmin bypass | 31 |
| §8 Menu framework | 33 |
| §9 Settings | 34, 36 |
| §10 Audit log + partition | 35 |
| §11 Frontend shell | 41-45 |
| §12 API conventions | 7, 8 (envelope), 16 (request id), 21+ (handlers) |
| §13 Migration strategy | 13, 39 |
| §14 Error handling | 7, 8, 16 |
| §15 Testing strategy | unit tests in 3-32, integration via testdb (19, 28, 29), E2E (48) |
| §17 Risks: cycle prevention | 12, 29 |
| §17 Risks: cache invalidation | 31, 32, 34 |
| §17 Risks: migration history | 13 |

**Known compromises & follow-ups** (not blockers for MVP):
- `web/src/app/shell/AppSwitcher.tsx` uses a brittle URL → app mapping (`a.code.split('.')[1]`). Replace with explicit `Module → URL prefix` map when more apps are added.
- The "is super" check in `web` is not exposed by API. Backend tells frontend via `permissions: ["*"]` when superadmin. Frontend logic that needs to know super should check for "*" in permissions list (refresh menus already returns full visible tree).
- Audit log `partition.go` runs once on boot. A weekly maintenance routine (future task) should detach partitions older than retention.
- Cache invalidation for permissions broadcasts to all sessions via `InvalidateAll`. For horizontal scale, switch to Postgres `LISTEN/NOTIFY`.

**Validation that Definition of Done items map to tasks:**

| DoD | Verified by |
|---|---|
| Server boots, migrations run | Task 37 smoke + Task 39 status |
| Admin can log in via React | Task 42 manual + Task 48 e2e |
| Admin can CRUD users/persons/groups | Tasks 21, 23, 28, 32 + Task 44 |
| Demo fixture module can be installed | Future task — covered structurally by 10-14, awaiting Phase 2 `attachment` |
| Permission enforcement enforced (403) | Task 31 |
| Session revoked on logout | Tasks 24, 27 |
| `docker run` deployable | Task 46 |
| CI passes | Task 47 |

Item 4 ("demo fixture module") is structurally enabled by the modulekit interface but no demo module is built in Phase 1. This is acceptable: the next phase (`attachment`) is the first real proof.

---

## Execution Handoff

Plan complete and saved to `docs/superpowers/plans/2026-05-21-platform-core-mvp.md`. Two execution options:

**1. Subagent-Driven (recommended)** — Dispatch a fresh subagent per task, review between tasks, fast iteration. Best for a plan this large because each task gets a clean context window and you can review diffs before moving on.

**2. Inline Execution** — Execute tasks in this session using executing-plans, batch execution with checkpoints. Slower but linear.

**Which approach?**








