#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
COMPOSE_FILE="${REPO_ROOT}/deploy/docker-compose.yml"
ENV_FILE="${ENV_FILE:-${REPO_ROOT}/.env}"
MIGRATIONS_DIR="${REPO_ROOT}/db/migrations"

ACTION="up"
USE_DOCKER=0

usage() {
  cat <<'EOF'
Usage: scripts/migrate.sh [COMMAND] [OPTIONS]

Manage InternPilot PostgreSQL database migrations.
Note: cmd/api and cmd/worker also automatically apply embedded migrations
from db/migrations/ on startup.

Commands:
  up              Apply pending *.up.sql migrations (default)
  down            Roll back the latest applied migration using *.down.sql
  status          Show applied migration versions from schema_migrations

Options:
  --docker        Execute psql inside the running Compose postgres container
  --env-file PATH Path to .env file (default: <repo>/.env)
  -h, --help      Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    up|down|status)
      ACTION="$1"
      shift
      ;;
    --docker)
      USE_DOCKER=1
      shift
      ;;
    --env-file)
      [[ $# -ge 2 ]] || { echo "ERROR: --env-file requires a path" >&2; exit 1; }
      ENV_FILE="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ERROR: Unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

read_env_var() {
  local key="$1"
  local default_val="${2:-}"
  local val=""
  if [[ -n "${!key:-}" ]]; then
    printf '%s' "${!key}"
    return 0
  fi
  if [[ -f "${ENV_FILE}" ]]; then
    val="$(grep -E "^${key}=" "${ENV_FILE}" 2>/dev/null | tail -n1 | cut -d= -f2- || true)"
  fi
  printf '%s' "${val:-${default_val}}"
}

run_psql() {
  if [[ "${USE_DOCKER}" -eq 1 ]]; then
    local pg_user pg_db
    pg_user="$(read_env_var POSTGRES_USER internpilot)"
    pg_db="$(read_env_var POSTGRES_DB internpilot)"
    docker compose --env-file "${ENV_FILE}" -f "${COMPOSE_FILE}" exec -T postgres \
      psql -v ON_ERROR_STOP=1 -U "${pg_user}" -d "${pg_db}" "$@"
  else
    local db_url
    db_url="$(read_env_var DATABASE_URL "")"
    if [[ -z "${db_url}" ]]; then
      echo "ERROR: DATABASE_URL is not set and --docker was not specified." >&2
      exit 1
    fi
    if ! command -v psql >/dev/null 2>&1; then
      echo "ERROR: psql is not installed. Install postgresql-client or pass --docker." >&2
      exit 1
    fi
    psql -v ON_ERROR_STOP=1 "${db_url}" "$@"
  fi
}

ensure_schema_table() {
  run_psql -c "CREATE TABLE IF NOT EXISTS schema_migrations (version BIGINT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW());" >/dev/null
}

case "${ACTION}" in
  status)
    ensure_schema_table
    echo "Applied migrations:"
    run_psql -c "SELECT version, applied_at FROM schema_migrations ORDER BY version;"
    ;;
  up)
    ensure_schema_table
    shopt -s nullglob
    files=("${MIGRATIONS_DIR}"/*.up.sql)
    shopt -u nullglob
    if [[ ${#files[@]} -eq 0 ]]; then
      echo "No *.up.sql files found in ${MIGRATIONS_DIR}."
      exit 0
    fi
    IFS=$'\n' sorted=($(sort <<<"${files[*]}"))
    unset IFS
    for file in "${sorted[@]}"; do
      base="$(basename "${file}")"
      version="$((10#${base%%_*}))"
      applied="$(run_psql -tAc "SELECT 1 FROM schema_migrations WHERE version = ${version};" | tr -d '[:space:]')"
      if [[ "${applied}" == "1" ]]; then
        echo "Skipping ${base} (already applied)"
        continue
      fi
      echo "Applying ${base}..."
      run_psql < "${file}"
      run_psql -c "INSERT INTO schema_migrations (version) VALUES (${version}) ON CONFLICT (version) DO NOTHING;" >/dev/null
    done
    echo "Migrations up to date."
    ;;
  down)
    ensure_schema_table
    latest="$(run_psql -tAc "SELECT COALESCE(MAX(version), 0) FROM schema_migrations;" | tr -d '[:space:]')"
    if [[ -z "${latest}" || "${latest}" == "0" ]]; then
      echo "No applied migrations to roll back."
      exit 0
    fi
    padded="$(printf '%06d' "${latest}")"
    shopt -s nullglob
    matches=("${MIGRATIONS_DIR}/${padded}"_*.down.sql)
    shopt -u nullglob
    if [[ ${#matches[@]} -eq 0 ]]; then
      echo "ERROR: Missing down migration for version ${padded} in ${MIGRATIONS_DIR}." >&2
      exit 1
    fi
    echo "Rolling back $(basename "${matches[0]}")..."
    run_psql < "${matches[0]}"
    run_psql -c "DELETE FROM schema_migrations WHERE version = ${latest};" >/dev/null
    echo "Rolled back version ${latest}."
    ;;
esac
