# InternPilot Local Setup Guide

This guide covers running InternPilot locally for development and verification using either Docker Compose or native toolchains.

---

## 1. Prerequisites

- **Linux** (x86_64 or arm64)
- **Docker Engine** 24+ and **Docker Compose** v2 (`docker compose`)
- **Go** 1.26+
- **Node.js** 22+ and **npm**
- **GNU Make**, **Bash**, **OpenSSL**, and **curl**
- Optional: `postgresql-client` (`psql`) if running `scripts/migrate.sh` directly against a local PostgreSQL instance outside Docker.

---

## 2. Initial Configuration

1. Copy `.env.example` to `.env`:
   ```bash
   cp .env.example .env
   ```

2. Generate strong secrets for `.env`:
   ```bash
   openssl rand -hex 32   # set as AUTH_SESSION_SECRET
   openssl rand -hex 32   # set as BROWSER_WORKER_AUTH_SECRET (and BROWSER_WORKER_SECRET if running Go binaries natively)
   ```

3. Set `POSTGRES_PASSWORD` and `AUTH_ADMIN_PASSWORD` in `.env` to strong local values.
4. For offline/local testing without external LLM calls, set `LLM_PROVIDER=mock` in `.env`.

---

## 3. Running with Docker Compose (Recommended)

Start the full stack (`postgres`, `redis`, `browser-worker`, `worker`, `api`, `web`):
```bash
./scripts/dev-up.sh
```

Useful options:
- `./scripts/dev-up.sh --no-build` — start without rebuilding images
- `./scripts/logs.sh` — stream logs from all services (or `./scripts/logs.sh api worker`)
- `./scripts/dev-down.sh` — stop and remove containers
- `./scripts/reset-dev.sh` — stop containers and wipe local Docker volumes (prompts for confirmation)

Once healthy:
- Web Dashboard: `http://localhost:5173`
- API: `http://127.0.0.1:8080` (`GET /healthz`, `GET /readyz`)

---

## 4. Running Services Natively (Hot Development)

1. Start only `postgres` and `redis` via Docker Compose:
   ```bash
   ./scripts/dev-up.sh --no-build postgres redis
   ```

2. Export `.env` variables and run migrations (note: `cmd/api` and `cmd/worker` also run embedded `MigrateUp` automatically on startup):
   ```bash
   ./scripts/migrate.sh --docker up
   ```

3. Run the Go API and Worker in separate terminals:
   ```bash
   go run ./cmd/api
   go run ./cmd/worker
   ```

4. Run the Browser Worker:
   ```bash
   cd browser-worker && npm ci && npm run dev
   ```

5. Run the React Web UI:
   ```bash
   cd web && npm ci && npm run dev
   ```
   When running Vite standalone without Nginx, set `VITE_API_BASE_URL=http://localhost:8080/api/v1` in `web/.env.local` or your shell.

---

## 5. Running All Tests

Run the full verification suite across Go, `web/`, and `browser-worker/`:
```bash
./scripts/test-all.sh
```

Or run individual suites via `Makefile`:
```bash
make fmt-check
make vet
make test
make web-test
make browser-test
```
