# InternPilot Operations Runbook

Routine operational procedures and incident troubleshooting for InternPilot.

---

## 1. Routine Operations

### Check Service Status & Logs
```bash
make docker-ps
./scripts/logs.sh --tail 200 api worker browser-worker
```

### Verify End-to-End Health
```bash
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/readyz
```

### Check Applied Database Migrations
```bash
./scripts/migrate.sh --docker status
```

---

## 2. Common Failure Modes & Remediation

### API `/readyz` Fails
1. Check `postgres` and `redis` container health via `make docker-ps`.
2. Inspect `api` logs (`./scripts/logs.sh --no-follow --tail 100 api`) for database connection or migration errors.
3. Verify `POSTGRES_PASSWORD` in `.env` matches the initialized `postgres_data` volume.

### Browser Worker Rejects Requests (`401 UNAUTHORIZED`)
- Confirm `BROWSER_WORKER_AUTH_SECRET` (used by `browser-worker` and Compose) matches the secret configured for `worker`/`api`.
- Confirm container clocks are synchronized (HMAC signatures enforce a 300-second timestamp skew window).

### Browser Worker Fails to Launch Chromium
- Ensure `shm_size: "2gb"` is present on `browser-worker` in `deploy/docker-compose.yml`.
- Ensure `HOME=/tmp`, `XDG_CONFIG_HOME=/tmp/.config`, and `XDG_CACHE_HOME=/tmp/.cache` are set so `read_only: true` does not block Chromium profile/cache writes.

### Applications Stuck in `HUMAN_INTERVENTION` / `PAUSED`
- By design, `browser-worker` halts and requests human intervention on CAPTCHA, MFA/login walls, unknown required fields, legal declarations, or unexpected redirects.
- Review the failure reason and screenshot in the InternPilot dashboard Review Queue, resolve manually if needed, and never bypass CAPTCHAs or bot-detection gates.

### Emergency Stop of Automated Discovery or Submissions
- Use the dashboard Control Panel (`/api/v1/control/discovery/pause` and `/api/v1/control/applications/pause`) to pause background discovery or application execution without taking down the API.
- To immediately stop all background processing at the infrastructure level:
  ```bash
  docker compose --env-file .env -f deploy/docker-compose.yml stop worker browser-worker
  ```
