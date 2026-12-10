# InternPilot Deployment & Operations Guide

This guide covers local development, containerized deployment via Docker Compose, security hardening, and CI/CD verification for **InternPilot**.

---

## 1. Service Topology

| Service | Dockerfile | Port | Network(s) | Runtime User | Purpose |
|---|---|---|---|---|---|
| `postgres` | `postgres:16-alpine` | `5432` (internal) | `internpilot_backend` | `postgres` | Primary relational database |
| `redis` | `redis:7-alpine` | `6379` (internal) | `internpilot_backend` | `redis` | Asynq job queues and scheduling |
| `api` | `deploy/Dockerfile.api` | `127.0.0.1:8080 -> 8080` | `internpilot_frontend`, `internpilot_backend` | `10001:10001` | Go HTTP REST API (`cmd/api`) |
| `worker` | `deploy/Dockerfile.worker` | — | `internpilot_backend` | `10001:10001` | Go Asynq background worker (`cmd/worker`) |
| `browser-worker` | `deploy/Dockerfile.browser` | `9090` (internal only) | `internpilot_backend` | `10001:10001` | Playwright Chromium automation service |
| `web` | `deploy/Dockerfile.web` | `127.0.0.1:5173 -> 5173` | `internpilot_frontend` | `101:101` | Nginx serving React SPA + `/api/` reverse proxy |

### Network & Volume Isolation
- **`web`** sits exclusively on `internpilot_frontend` and proxies `/api/`, `/healthz`, and `/readyz` to `api:8080` (configured in `deploy/nginx.conf`). It cannot reach `postgres`, `redis`, or `browser-worker` directly and has no access to resume or screenshot volumes.
- **`browser-worker`** is exposed only on `internpilot_backend` (not published to host ports), requires `BROWSER_WORKER_AUTH_SECRET` (`X-Worker-Auth` / HMAC signature), enforces anti-SSRF domain/IP checks, mounts `resume_data` read-only (`/data/resumes:ro`), and writes screenshots to `screenshot_data` (`/data/screenshots:rw`).
- **`api`** owns `resume_data` (`/data/resumes:rw`) outside any static web root and serves PDFs only through authenticated download endpoints.

---

## 2. Prerequisites

- **Docker Engine** 24+ and **Docker Compose** v2 (`docker compose`)
- **Go** 1.26+ (for local development/tests)
- **Node.js** 22+ and **npm** (for `web/` and `browser-worker/`)
- **GNU Make** and **OpenSSL** (for secret generation)

---

## 3. Environment Configuration

1. Copy the template to `.env` (`.env` is gitignored — never commit it):
   ```bash
   cp .env.example .env
   ```

2. Generate strong random secrets for authentication and internal IPC:
   ```bash
   openssl rand -hex 32   # use for AUTH_SESSION_SECRET
   openssl rand -hex 32   # use for BROWSER_WORKER_AUTH_SECRET
   ```

3. Set all required values in `.env`:
   - `POSTGRES_PASSWORD`: strong database password
   - `AUTH_ADMIN_EMAIL` and `AUTH_ADMIN_PASSWORD`: owner login credentials
   - `AUTH_SESSION_SECRET`: 32+ byte random secret
   - `BROWSER_WORKER_AUTH_SECRET`: 32+ byte shared secret between `worker` and `browser-worker`
   - `LLM_API_KEY` (optional in mock/test setups; required for live LLM extraction and drafting)

4. Important safety defaults:
   - Keep `ALLOW_LOCAL_TEST_FIXTURES=false` outside isolated fixture tests.
   - Set `AUTH_COOKIE_SECURE=true` when terminating TLS/HTTPS in front of the app.
   - `min_stipend_monthly` is intentionally NOT configured via environment variables; it remains user-configurable (nullable) in database preferences.

---

## 4. Docker Compose Deployment

### Start the Full Stack
```bash
make docker-up
```
This builds all four multi-stage images (`Dockerfile.api`, `Dockerfile.worker`, `Dockerfile.browser`, `Dockerfile.web`), starts `postgres` and `redis`, waits for their healthchecks, then starts `browser-worker`, `worker`, `api`, and `web`.

### Verify Service Health
```bash
make docker-ps
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/readyz
```
- Dashboard URL: `http://localhost:5173`
- API URL (direct localhost bind): `http://localhost:8080`

### View Logs & Stop Services
```bash
make docker-logs
make docker-down
```

---

## 5. Local Development Commands

The root `Makefile` provides standard targets for all components:

| Target | Command Summary |
|---|---|
| `make fmt` | Formats Go files with `gofmt` |
| `make fmt-check` | Fails if any Go file is unformatted |
| `make vet` | Runs `go vet ./...` |
| `make test` | Runs `go test -race -count=1 ./...` |
| `make build` | Builds `bin/api` (`./cmd/api`) and `bin/worker` (`./cmd/worker`) |
| `make web-test` | Runs frontend test suite in `web/` (`CI=true npm test`) |
| `make browser-test` | Runs browser-worker test suite in `browser-worker/` (`CI=true npm test`) |
| `make docker-up` | Validates `.env` and starts Docker Compose stack |
| `make docker-down` | Stops Docker Compose stack |

---

## 6. Container Hardening Summary

All application containers enforce:
- **Multi-stage builds** so compilers, Go toolchains, and build caches are excluded from runtime images.
- **Non-root execution**: UID/GID `10001:10001` across `api`, `worker`, and `browser-worker` (matching volume ownership on `resume_data` and `screenshot_data`), and `101:101` (`nginx-unprivileged`) on `web`.
- **Read-only root filesystems** (`read_only: true`) with constrained `noexec,nosuid` `tmpfs` mounts.
- **Dropped Linux capabilities** (`cap_drop: [ALL]`) and `no-new-privileges:true`.
- **Localhost port binding** (`127.0.0.1`) for `api` and `web`; `postgres`, `redis`, and `browser-worker` are internal-only.

---

## 7. CI/CD Pipeline (`.github/workflows/ci.yml`)

Triggered on pushes to `main` and `agent/*`, and pull requests to `main`:
1. **`go`**: `gofmt` check, `go vet ./...`, `go test -race -count=1 -json ./...` (explicitly fails if zero test cases execute), and builds `./cmd/api` and `./cmd/worker`.
2. **`web`**: verifies `web/package.json` and test files exist, runs `npm ci`, `npm run typecheck`, `npm run lint`, `CI=true npm test`, and `npm run build`.
3. **`browser-worker`**: verifies `browser-worker/package.json` and test files exist, installs Playwright Chromium, runs `npm run typecheck`, `CI=true npm test`, and `npm run build`.
4. **`security`**: blocks tracked `.env`/key files, scans for hardcoded secret patterns, runs Gitleaks, validates non-root `USER` directives in `deploy/Dockerfile.*`, validates `deploy/docker-compose.yml`, and runs `govulncheck` + `npm audit --audit-level=high`.

---

## 8. Backup & Maintenance

### PostgreSQL Backup
```bash
docker compose --env-file .env -f deploy/docker-compose.yml exec -T postgres \
  pg_dump -U internpilot internpilot > backup_$(date +%Y%m%d_%H%M%S).sql
```

### Private Resume Volume Backup
```bash
docker run --rm -v internpilot_resume_data:/data:ro -v "$(pwd)":/backup alpine:3.21 \
  tar czf /backup/resumes_$(date +%Y%m%d_%H%M%S).tar.gz -C /data .
```
Store backups encrypted and outside any public directory.
