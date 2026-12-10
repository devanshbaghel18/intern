# InternPilot Environment Configuration

This document describes all environment variables used by InternPilot across the Go API/worker (`internal/config/config.go`), Browser Worker (`browser-worker/src/config.ts`), Web frontend (`web/`), and Docker Compose (`deploy/docker-compose.yml`).

> **Security Rule:** Copy `.env.example` to `.env` for local or Compose deployments. Never commit `.env` or real credentials to version control.

---

## 1. Core Application & HTTP Server

| Variable | Default | Used By | Description |
|---|---|---|---|
| `APP_ENV` | `development` | API, Worker | Runtime environment (`development`, `production`, `test`) |
| `LOG_LEVEL` | `info` | All services | Log verbosity (`debug`, `info`, `warn`, `error`) |
| `HTTP_ADDR` | `:8080` | API | HTTP listen address for `cmd/api` |
| `API_PORT` | `8080` | Compose | Host-bound localhost port for `api` (`127.0.0.1:${API_PORT}:8080`) |
| `REQUEST_TIMEOUT` | `30s` | API | HTTP request and read-header timeout |
| `SHUTDOWN_TIMEOUT` | `15s` | API | Graceful HTTP shutdown timeout |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173` | API | Comma-separated allowed CORS origins |

---

## 2. Database & Redis

| Variable | Default | Used By | Description |
|---|---|---|---|
| `POSTGRES_DB` | `internpilot` | Compose | PostgreSQL database name |
| `POSTGRES_USER` | `internpilot` | Compose | PostgreSQL username |
| `POSTGRES_PASSWORD` | *(required in Compose)* | Compose | PostgreSQL password |
| `DATABASE_URL` | `""` | API, Worker, `migrate.sh` | Full PostgreSQL connection string (`postgres://user:pass@host:5432/db?sslmode=disable`) |
| `REDIS_ADDR` | `localhost:6379` | API, Worker | Redis host:port for Asynq |
| `REDIS_PASSWORD` | `""` | API, Worker | Optional Redis AUTH password |
| `REDIS_DB` | `0` | API, Worker | Redis logical database index |

---

## 3. Authentication & Rate Limiting

| Variable | Default | Used By | Description |
|---|---|---|---|
| `AUTH_BOOTSTRAP_EMAIL` | `""` | API (`internal/config`) | Initial owner email created on startup if set |
| `AUTH_BOOTSTRAP_PASSWORD` | `""` | API (`internal/config`) | Initial owner password created on startup if set |
| `AUTH_ADMIN_EMAIL` | `owner@example.edu` | Compose / `.env.example` | Bootstrap owner email key used by `.env.example` / Compose |
| `AUTH_ADMIN_PASSWORD` | *(required in Compose)* | Compose / `.env.example` | Bootstrap owner password key used by `.env.example` / Compose |
| `AUTH_SESSION_SECRET` | *(required in Compose)* | Compose / `.env.example` | 32+ byte random hex secret (`openssl rand -hex 32`) |
| `AUTH_SESSION_TTL` | `168h` (`7*24h`) | API (`internal/config`) | Session lifetime duration (`AUTH_SESSION_TTL_HOURS` in Compose) |
| `AUTH_COOKIE_SECURE` | `false` | API | Set `true` when serving behind HTTPS/TLS |
| `AUTH_LOGIN_RATE_PER_MIN` | `15` | API (`internal/config`) | Login attempts allowed per minute per IP |
| `API_RATE_PER_MIN` | `240` | API (`internal/config`) | Authenticated API requests allowed per minute |

---

## 4. Private File & Object Storage

| Variable | Default | Used By | Description |
|---|---|---|---|
| `RESUME_STORAGE_DIR` | `./data/resumes` | API, Worker, Browser Worker | Private directory for uploaded/tailored PDFs (`/data/resumes` in containers) |
| `MAX_RESUME_SIZE_BYTES` | `10485760` (10 MiB) | API (`internal/config`) | Maximum upload size (`1` to `50MiB`; `RESUME_MAX_SIZE_BYTES` in Compose) |
| `SCREENSHOT_STORAGE_DIR` | `./data/screenshots` | Browser Worker, API | Private directory for browser screenshots (`/data/screenshots` in containers) |
| `OBJECT_STORAGE_PROVIDER` | `s3` | API, Worker | Object storage backend (`local` or `s3`) |
| `S3_ENDPOINT` | `http://minio:9000` | API, Worker | S3-compatible endpoint URL (`http://minio:9000` in Compose, `http://localhost:9000` locally) |
| `S3_BUCKET` | `internpilot-resumes` | API, Worker | Private bucket name for resume objects (never exposed via public URLs) |
| `S3_ACCESS_KEY` | `internpilot_minio` | API, Worker, MinIO | S3 access key / `MINIO_ROOT_USER` in dev Compose |
| `S3_SECRET_KEY` | *(required in Compose)* | API, Worker, MinIO | S3 secret key / `MINIO_ROOT_PASSWORD` in dev Compose |
| `S3_USE_SSL` | `false` | API, Worker | Enable TLS (`true` in production S3 deployments, `false` for internal dev MinIO) |

---

## 5. Browser Worker IPC & Isolation

| Variable | Default | Used By | Description |
|---|---|---|---|
| `PORT` / `BROWSER_WORKER_PORT` | `9090` | Browser Worker | HTTP listen port for `browser-worker` |
| `BROWSER_WORKER_URL` | `http://localhost:9090` | API, Worker | Base URL of `browser-worker` (`http://browser-worker:9090` in Compose) |
| `BROWSER_WORKER_AUTH_SECRET` | *(required in Compose)* | Browser Worker, Compose | Shared HMAC/bearer secret (`X-Worker-Auth` / `X-Worker-Signature`) |
| `BROWSER_WORKER_SECRET` | `""` | API, Worker (`internal/config`) | Go-side shared secret matching `BROWSER_WORKER_AUTH_SECRET` |
| `BROWSER_WORKER_TIMEOUT` | `120s` | API, Worker (`internal/config`) | Go HTTP client timeout for browser tasks |
| `BROWSER_WORKER_TIMEOUT_SECONDS` | `120` | Browser Worker | Per-task timeout in seconds |
| `PLAYWRIGHT_HEADLESS` | `true` | Browser Worker | Run Chromium headlessly |
| `ALLOW_LOCAL_TEST_FIXTURES` | `false` | API, Worker, Browser Worker | Must remain `false` in production; `true` allows local HTTP fixture URLs in isolated tests only |

---

## 6. LLM & Worker Policy

| Variable | Default | Used By | Description |
|---|---|---|---|
| `LLM_PROVIDER` | `mock` (`openai` in `.env.example`) | API, Worker | `mock`, `openai`, or `gemini` |
| `LLM_API_KEY` | `""` | API, Worker | Required when `LLM_PROVIDER` is `openai` or `gemini` |
| `LLM_MODEL` | `gpt-4o-mini` | API, Worker | Model identifier |
| `LLM_BASE_URL` | `""` | API, Worker | Optional OpenAI-compatible base URL override |
| `LLM_TIMEOUT` | `30s` | API, Worker | LLM request timeout |
| `LLM_MAX_RETRIES` | `2` | API, Worker | Retry count (`0` to `5`) |
| `WORKER_CONCURRENCY` | `10` | Worker | Asynq concurrent worker goroutines |
| `WEB_PORT` | `5173` | Compose | Host-bound localhost port for `web` |
| `VITE_API_BASE_URL` | `/api/v1` | Web build | Relative `/api/v1` for Nginx proxy; `http://localhost:8080/api/v1` for standalone Vite dev |

> **Domain Invariant:** `min_stipend_monthly` is intentionally **not** an environment variable. It is user-configured (and nullable) in database preferences. LLMs are advisory only and never authorize submissions.
