# InternPilot Production Deployment Guide

This guide covers deploying InternPilot in a hardened single-host or reverse-proxied Linux production environment using `deploy/docker-compose.yml`.

---

## 1. Architecture & Network Boundaries

- **`web` (`deploy/Dockerfile.web`, Nginx unprivileged `101:101`)**:
  - Listens on `127.0.0.1:${WEB_PORT:-5173}:5173`.
  - Serves the built React SPA and proxies `/api/`, `/healthz`, and `/readyz` to `api:8080`.
  - Attached only to `internpilot_frontend`; has no network route to `postgres`, `redis`, or `browser-worker`, and no access to `resume_data` or `screenshot_data`.
- **`api` (`deploy/Dockerfile.api`, UID/GID `10001:10001`)**:
  - Listens on `127.0.0.1:${API_PORT:-8080}:8080`.
  - Attached to `internpilot_frontend` and `internpilot_backend`.
  - Mounts `resume_data:/data/resumes:rw` and `screenshot_data:/data/screenshots:ro`.
- **`worker` (`deploy/Dockerfile.worker`, UID/GID `10001:10001`)**:
  - Attached only to `internpilot_backend` (no exposed ports).
  - Mounts `resume_data:ro` and `screenshot_data:ro`.
- **`browser-worker` (`deploy/Dockerfile.browser`, UID/GID `10001:10001`)**:
  - Attached only to `internpilot_backend` (port `9090` internal-only, never published to host).
  - Mounts `resume_data:ro` and `screenshot_data:rw`, with `shm_size: 2gb` for Chromium.
  - Enforces `X-Worker-Auth` / HMAC signature verification and anti-SSRF domain/IP validation.
- **`postgres` (`postgres:16-alpine`) & `redis` (`redis:7-alpine`)**:
  - Attached only to `internpilot_backend`, persisted via `postgres_data` and `redis_data`.

---

## 2. Pre-Deployment Security Checklist

1. **Strong Secrets**:
   - Generate unique 32+ byte random secrets for `AUTH_SESSION_SECRET` and `BROWSER_WORKER_AUTH_SECRET` (`openssl rand -hex 32`).
   - Set strong `POSTGRES_PASSWORD` and `AUTH_ADMIN_PASSWORD`.
2. **Production Flags**:
   - `APP_ENV=production`
   - `ALLOW_LOCAL_TEST_FIXTURES=false` (mandatory — prevents SSRF to loopback/private fixture URLs)
   - `PLAYWRIGHT_HEADLESS=true`
   - `AUTH_COOKIE_SECURE=true` (when terminating TLS in front of InternPilot)
   - `CORS_ALLOWED_ORIGINS` set strictly to your HTTPS origin (e.g., `https://internpilot.example.com`)
3. **Host Firewall & TLS Termination**:
   - Both `web` and `api` bind to `127.0.0.1` only.
   - Place a TLS-terminating reverse proxy (Caddy, Nginx, or Traefik) on the host forwarding `https://your-domain` to `127.0.0.1:5173`.
   - Do not expose `api` (`8080`), `postgres` (`5432`), `redis` (`6379`), or `browser-worker` (`9090`) directly to the public internet.

---

## 3. Deploy & Upgrade Procedure

1. Pull the target release and verify configuration:
   ```bash
   git pull --ff-only
   docker compose --env-file .env -f deploy/docker-compose.yml config -q
   ```

2. Take a pre-upgrade backup (see `BACKUP_AND_RECOVERY.md`).

3. Build and roll out updated containers:
   ```bash
   ./scripts/dev-up.sh
   ```
   `cmd/api` and `cmd/worker` automatically apply pending embedded SQL migrations in `db/migrations/` on startup using PostgreSQL advisory locks (`internal/store/migrate.go`).

4. Verify readiness:
   ```bash
   make docker-ps
   curl -fsS http://127.0.0.1:8080/healthz
   curl -fsS http://127.0.0.1:8080/readyz
   ```
