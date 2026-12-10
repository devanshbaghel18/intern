#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
COMPOSE_FILE="${REPO_ROOT}/deploy/docker-compose.yml"
ENV_FILE="${ENV_FILE:-${REPO_ROOT}/.env}"

TAIL_LINES="100"
FOLLOW=1
SERVICES=()

usage() {
  cat <<'EOF'
Usage: scripts/logs.sh [OPTIONS] [SERVICE...]

Inspect Docker Compose logs for InternPilot services
(api, worker, browser-worker, web, postgres, redis).

Options:
  -n, --tail N    Number of historical lines to show (default: 100)
  --no-follow     Print recent logs and exit instead of streaming
  --env-file PATH Path to .env file (default: <repo>/.env)
  -h, --help      Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -n|--tail)
      [[ $# -ge 2 ]] || { echo "ERROR: --tail requires a number" >&2; exit 1; }
      TAIL_LINES="$2"
      shift 2
      ;;
    --no-follow)
      FOLLOW=0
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

LOG_ARGS=(logs --tail "${TAIL_LINES}")
if [[ "${FOLLOW}" -eq 1 ]]; then
  LOG_ARGS+=(-f)
fi

COMPOSE_CMD=(docker compose -f "${COMPOSE_FILE}")
if [[ -f "${ENV_FILE}" ]]; then
  COMPOSE_CMD=(docker compose --env-file "${ENV_FILE}" -f "${COMPOSE_FILE}")
fi

exec "${COMPOSE_CMD[@]}" "${LOG_ARGS[@]}" "${SERVICES[@]}"
