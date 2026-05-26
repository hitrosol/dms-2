# Stage 1: build React
FROM node:20-alpine AS web
WORKDIR /app/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: build Go
FROM golang:latest AS gobuild
RUN apk add --no-cache git 2>/dev/null || true
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Wipe placeholder webdist and copy real React build before go build
RUN rm -rf /src/internal/platform/httpserver/webdist
COPY --from=web /app/web/dist /src/internal/platform/httpserver/webdist
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/migrate ./cmd/migrate
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/seed ./cmd/seed

# Stage 3: runtime
FROM alpine:3.20
RUN apk add --no-cache ca-certificates ghostscript tzdata
COPY --from=gobuild /out/server /usr/local/bin/server
COPY --from=gobuild /out/migrate /usr/local/bin/migrate
COPY --from=gobuild /out/seed /usr/local/bin/seed
EXPOSE 8080
ENV ENV=production
USER nobody
CMD ["/usr/local/bin/server"]
