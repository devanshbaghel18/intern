# InternPilot Monitoring & Observability

This document describes InternPilot's health endpoints, structured logging, and Prometheus/Grafana observability configuration in `monitoring/`.

---

## 1. Built-in Health & Readiness Endpoints

| Service | Endpoint | Port | Behavior |
|---|---|---|---|
| `api` | `GET /healthz` | `8080` | Liveness probe; returns HTTP 200 when HTTP server is running |
| `api` | `GET /readyz` | `8080` | Readiness probe; verifies PostgreSQL and Redis connectivity |
| `browser-worker` | `GET /healthz` | `9090` (internal) | Returns `{"status":"ok","browser_ready":true\|false}` |
| `web` | `GET /` | `5173` | Nginx static SPA health check (also proxies `/healthz` and `/readyz` to `api`) |

### Structured Logging
- `api` and `worker` emit structured `slog` logs controlled by `LOG_LEVEL` (`debug`, `info`, `warn`, `error`) and `APP_ENV`.
- `internal/config.Config.LogValue()` redacts `DATABASE_URL`, `AUTH_BOOTSTRAP_PASSWORD`, `LLM_API_KEY`, and `BROWSER_WORKER_SECRET` before logging.
- `browser-worker` (`browser-worker/src/logger.ts`) avoids logging secrets or raw resume contents.

---

## 2. Prometheus Configuration (`monitoring/prometheus.yml`)

`monitoring/prometheus.yml` defines scrape jobs for:
- `prometheus`: self-monitoring (`localhost:9090`)
- `internpilot-api`: `api:8080/metrics`
- `internpilot-worker`: `worker:9091/metrics`
- `internpilot-browser-worker`: `browser-worker:9090/metrics`
- `internpilot-health-probes`: Blackbox Exporter (`blackbox-exporter:9115`) HTTP `2xx` probes against `api:8080/healthz`, `api:8080/readyz`, `browser-worker:9090/healthz`, and `web:5173/`
- `postgres-exporter`: `postgres-exporter:9187`
- `redis-exporter`: `redis-exporter:9121`

> **Note:** `api`, `worker`, and `browser-worker` currently expose `/healthz` (and `/readyz` on `api`). The `/metrics` targets in `prometheus.yml` are pre-configured for when Prometheus metrics handlers are enabled on those services; until then, `internpilot-health-probes`, `postgres-exporter`, and `redis-exporter` provide immediate availability and datastore telemetry.

---

## 3. Grafana Dashboard (`monitoring/grafana-dashboard.json`)

Import `monitoring/grafana-dashboard.json` into Grafana and select your Prometheus datasource (`DS_PROMETHEUS`). It includes panels for:
1. **Service Health Probes** (`probe_success`)
2. **API Request Rate & 5xx Errors** (`http_requests_total`)
3. **API Request Latency (P50 / P95)** (`http_request_duration_seconds_bucket`)
4. **Worker Queue Depth & Task Rate** (`asynq_queue_size`, `asynq_tasks_processed_total`)
5. **Browser Worker Execution Duration & Outcomes** (`browser_worker_task_duration_seconds_bucket`, `browser_worker_tasks_total`)
6. **PostgreSQL Connections & Redis Clients** (`pg_stat_database_numbackends`, `redis_connected_clients`)

---

## 4. Recommended Alert Conditions

- **API Readiness Down**: `probe_success{instance=~".*/readyz"} == 0` for > 1m.
- **Browser Worker Down**: `probe_success{instance=~".*9090/healthz"} == 0` for > 2m.
- **High 5xx Rate**: `sum(rate(http_requests_total{status=~"5.."}[5m])) > 0.05` for > 5m.
- **Queue Backlog**: `asynq_queue_size > 100` for > 10m.
