#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
COMPOSE_FILE="${REPO_ROOT}/deploy/docker-compose.yml"
ENV_FILE="${ENV_FILE:-${REPO_ROOT}/.env}"

AUTO_CONFIRM=0
CLEAR_LOCAL_DATA=0

usage() {
  cat <<'EOF'
Usage: scripts/reset-dev.sh [OPTIONS]

Reset local InternPilot development containers and volumes.

Options:
  -y, --yes           Skip interactive confirmation prompt
  --clear-local-data  Also remove files under ./data/resumes and ./data/screenshots
  --env-file PATH     Path to .env file (default: <repo>/.env)
  -h, --help          Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -y|--yes)
      AUTO_CONFIRM=1
      shift
      ;;
    --clear-local-data)
      CLEAR_LOCAL_DATA=1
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

if [[ "${AUTO_CONFIRM}" -ne 1 ]]; then
  echo "WARNING: This will stop containers and DELETE Docker volumes (postgres_data, redis_data, resume_data, screenshot_data)."
  read -r -p "Continue? [y/N] " reply
  case "${reply}" in
    y|Y|yes|YES) ;;
    *)
      echo "Aborted."
      exit 0
      ;;
  esac
fi

COMPOSE_CMD=(docker compose -f "${COMPOSE_FILE}")
if [[ -f "${ENV_FILE}" ]]; then
  COMPOSE_CMD=(docker compose --env-file "${ENV_FILE}" -f "${COMPOSE_FILE}")
fi

echo "Stopping containers and removing named volumes..."
"${COMPOSE_CMD[@]}" down --volumes --remove-orphans

if [[ "${CLEAR_LOCAL_DATA}" -eq 1 ]]; then
  echo "Clearing local ./data/resumes and ./data/screenshots..."
  rm -rf "${REPO_ROOT}/data/resumes" "${REPO_ROOT}/data/screenshots"
  mkdir -p "${REPO_ROOT}/data/resumes" "${REPO_ROOT}/data/screenshots"
fi

echo "Local development environment reset complete."
