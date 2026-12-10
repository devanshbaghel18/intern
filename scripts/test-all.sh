#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

RUN_GO=1
RUN_WEB=1
RUN_BROWSER=1

usage() {
  cat <<'EOF'
Usage: scripts/test-all.sh [OPTIONS]

Run verification suites across Go, web frontend, and browser-worker.

Options:
  --skip-go       Skip Go formatting, vet, test, and build checks
  --skip-web      Skip web typecheck, lint, test, and build checks
  --skip-browser  Skip browser-worker typecheck, test, and build checks
  -h, --help      Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --skip-go)
      RUN_GO=0
      shift
      ;;
    --skip-web)
      RUN_WEB=0
      shift
      ;;
    --skip-browser)
      RUN_BROWSER=0
      shift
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

if [[ "${RUN_GO}" -eq 1 ]]; then
  echo "=== [1/3] Go checks (fmt-check, vet, test -race, build) ==="
  (
    cd "${REPO_ROOT}"
    make fmt-check
    make vet
    make test
    make build
  )
fi

if [[ "${RUN_WEB}" -eq 1 ]]; then
  echo "=== [2/3] Web frontend checks (typecheck, lint, test, build) ==="
  (
    cd "${REPO_ROOT}/web"
    npm run typecheck
    npm run lint
    CI=true npm test
    npm run build
  )
fi

if [[ "${RUN_BROWSER}" -eq 1 ]]; then
  echo "=== [3/3] Browser worker checks (typecheck, test, build) ==="
  (
    cd "${REPO_ROOT}/browser-worker"
    npm run typecheck
    CI=true npm test
    npm run build
  )
fi

echo "All selected verification suites passed."
