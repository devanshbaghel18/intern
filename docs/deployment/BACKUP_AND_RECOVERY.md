# InternPilot Backup and Recovery Guide

This guide covers backing up and restoring all persistent InternPilot state: PostgreSQL (`postgres_data`), Redis (`redis_data`), uploaded/tailored resumes (`resume_data`), and browser execution screenshots (`screenshot_data`).

> **Confidentiality:** Backups contain candidate resumes, profile facts, and application history. Always store backup archives encrypted (e.g., `gpg` or `age`) on restricted storage outside any web root.

---

## 1. PostgreSQL Backup & Restore

### Create a Consistent Logical Backup
```bash
BACKUP_DIR="/var/backups/internpilot"
mkdir -p "${BACKUP_DIR}"
TS="$(date -u +%Y%m%dT%H%M%SZ)"

docker compose --env-file .env -f deploy/docker-compose.yml exec -T postgres \
  pg_dump -U "${POSTGRES_USER:-internpilot}" -Fc "${POSTGRES_DB:-internpilot}" \
  > "${BACKUP_DIR}/postgres_${TS}.dump"
```

### Restore PostgreSQL from a `.dump` Archive
1. Stop `api` and `worker` so no active writes occur during restore:
   ```bash
   docker compose --env-file .env -f deploy/docker-compose.yml stop api worker
   ```
2. Restore the dump:
   ```bash
   docker compose --env-file .env -f deploy/docker-compose.yml exec -T postgres \
     pg_restore -U "${POSTGRES_USER:-internpilot}" -d "${POSTGRES_DB:-internpilot}" --clean --if-exists \
     < "${BACKUP_DIR}/postgres_${TS}.dump"
   ```
3. Restart services:
   ```bash
   docker compose --env-file .env -f deploy/docker-compose.yml start api worker
   ```

---

## 2. Private Resume & Screenshot Volumes

`resume_data` and `screenshot_data` are owned by UID/GID `10001:10001`. Preserve numeric ownership during backup and restore.

### Backup Volumes
```bash
TS="$(date -u +%Y%m%dT%H%M%SZ)"

docker run --rm -v internpilot_resume_data:/data:ro -v "${BACKUP_DIR}":/backup alpine:3.21 \
  tar czf "/backup/resumes_${TS}.tar.gz" -C /data .

docker run --rm -v internpilot_screenshot_data:/data:ro -v "${BACKUP_DIR}":/backup alpine:3.21 \
  tar czf "/backup/screenshots_${TS}.tar.gz" -C /data .
```

### Restore Volumes
```bash
docker run --rm -v internpilot_resume_data:/data -v "${BACKUP_DIR}":/backup alpine:3.21 \
  sh -c "rm -rf /data/* && tar xzf /backup/resumes_${TS}.tar.gz -C /data"

docker run --rm -v internpilot_screenshot_data:/data -v "${BACKUP_DIR}":/backup alpine:3.21 \
  sh -c "rm -rf /data/* && tar xzf /backup/screenshots_${TS}.tar.gz -C /data"
```

---

## 3. Redis Persistence (`redis_data`)

Redis runs with `--appendonly yes --save 60 1`. For point-in-time recovery, trigger a synchronous `BGSAVE` or stop `worker` and archive `redis_data` similarly to `resume_data`. Note that PostgreSQL is the system of record for jobs, assessments, applications, and audit logs; Redis holds transient Asynq task queues.

---

## 4. Migration Rollback

To inspect or roll back the latest SQL migration:
```bash
./scripts/migrate.sh --docker status
./scripts/migrate.sh --docker down
```
Always take a PostgreSQL backup before running `down` migrations in production.
