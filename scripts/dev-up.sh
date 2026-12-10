#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
COMPOSE_FILE="${REPO_ROOT}/deploy/docker-compose.yml"
ENV_FILE="${ENV_FILE:-${REPO_ROOT}/.env}"

NO_BUILD=0
WAIT_HEALTH=1
SERVICES=()

usage() {
  cat <<'EOF'
Usage: scripts/dev-up.sh [OPTIONS] [SERVICE...]

Start the InternPilot Docker Compose stack.

Options:
  --no-build      Start containers without rebuilding images
  --no-wait       Return immediately without waiting for API healthcheck
  --env-file PATH Path to .env file (default: <repo>/.env)
  -h, --help      Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-build)
      NO_BUILD=1
      shift
      ;;
    --no-wait)
      WAIT_HEALTH=0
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
      SERVICES+=("$1")
      shift
      ;;
  esac
done

if ! command -v docker >/dev/null 2>&1; then
  echo "ERROR: docker is not installed or not in PATH." >&2
  exit 1
fi

if [[ ! -f "${ENV_FILE}" ]]; then
  echo "ERROR: Missing environment file at ${ENV_FILE}." >&2
  echo "Copy .env.example to .env and configure strong secrets first:" >&2
  echo "  cp \"${REPO_ROOT}/.env.example\" \"${ENV_FILE}\"" >&2
  exit 1
fi

UP_ARGS=(up -d)
if [[ "${NO_BUILD}" -eq 0 ]]; then
  UP_ARGS+=(--build)
fi

echo "Starting InternPilot stack using ${COMPOSE_FILE}..."
docker compose --env-file "${ENV_FILE}" -f "${COMPOSE_FILE}" "${UP_ARGS[@]}" "${SERVICES[@]}"

API_PORT="$(grep -E '^API_PORT=' "${ENV_FILE}" 2>/dev/null | tail -n1 | cut -d= -f2- || true)"
WEB_PORT="$(grep -E '^WEB_PORT=' "${ENV_FILE}" 2>/dev/null | tail -n1 | cut -d= -f2- || true)"
API_PORT="${API_PORT:-8080}"
WEB_PORT="${WEB_PORT:-5173}"

if [[ "${WAIT_HEALTH}" -eq 1 ]] && command -v curl >/dev/null 2>&1; then
  echo "Waiting for API readiness at http://127.0.0.1:${API_PORT}/readyz ..."
  for _ in $(seq 1 45); do
    if curl -fsS "http://127.0.0.1:${API_PORT}/readyz" >/dev/null 2>&1; then
      echo "InternPilot API is ready."
      break
    fi
    sleep 2
  done
fi

echo "Dashboard: http://localhost:${WEB_PORT}"
echo "API:       http://127.0.0.1:${API_PORT}"
