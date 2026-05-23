# DMS Collab — Hocuspocus Sidecar

Real-time WebSocket server for SP3 document collaboration.

## Architecture

See `docs/superpowers/specs/2026-05-23-sp3-collab-design.md`.

## Development

```bash
cd collab
npm install
COLLAB_PG_PASSWORD=... COLLAB_INTERNAL_TOKEN=... GO_BASE_URL=http://localhost:8080 npm run dev
```

## Production

Built and run via Docker — see top-level `docker-compose.yml` service `collab`.
