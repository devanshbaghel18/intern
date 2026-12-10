#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
COMPOSE_FILE="${REPO_ROOT}/deploy/docker-compose.yml"
ENV_FILE="${ENV_FILE:-${REPO_ROOT}/.env}"

REMOVE_VOLUMES=0
REMOVE_ORPHANS=1

usage() {
  cat <<'EOF'
Usage: scripts/dev-down.sh [OPTIONS]

Stop the InternPilot Docker Compose stack.

Options:
  -v, --volumes       Remove named volumes (WARNING: deletes local DB and files)
  --keep-orphans      Do not pass --remove-orphans
  --env-file PATH     Path to .env file (default: <repo>/.env)
  -h, --help          Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -v|--volumes)
      REMOVE_VOLUMES=1
      shift
      ;;
    --keep-orphans)
      REMOVE_ORPHANS=0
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
      echo "ERROR: Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if ! command -v docker >/dev/null 2>&1; then
  echo "ERROR: docker is not installed or not in PATH." >&2
  exit 1
fi

DOWN_ARGS=(down)
if [[ "${REMOVE_VOLUMES}" -eq 1 ]]; then
  DOWN_ARGS+=(--volumes)
fi
if [[ "${REMOVE_ORPHANS}" -eq 1 ]]; then
  DOWN_ARGS+=(--remove-orphans)
fi

COMPOSE_CMD=(docker compose -f "${COMPOSE_FILE}")
if [[ -f "${ENV_FILE}" ]]; then
  COMPOSE_CMD=(docker compose --env-file "${ENV_FILE}" -f "${COMPOSE_FILE}")
fi

echo "Stopping InternPilot stack..."
"${COMPOSE_CMD[@]}" "${DOWN_ARGS[@]}"
echo "InternPilot stack stopped."
