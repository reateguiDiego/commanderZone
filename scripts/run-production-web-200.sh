#!/usr/bin/env bash
set -euo pipefail

# Match the successful 100-user server-origin web capacity test.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

if [[ "${1:-}" != "--confirm-production" || $# -ne 1 ]]; then
  echo "Usage: bash scripts/run-production-web-200.sh --confirm-production" >&2
  exit 2
fi
: "${LOAD_TEST_USER_PASSWORD:?Set the seeded account password in LOAD_TEST_USER_PASSWORD}"

export NAVIGATION_MIX=web
export DEPLOYED_COMMIT="$(git -C "$REPO_ROOT" rev-parse HEAD)"
exec bash "$SCRIPT_DIR/run-production-load-test.sh" \
  --users 200 \
  --scenario navigation \
  --duration-minutes 5 \
  --api-base-url https://api.commanderzone.com \
  --production-path "$REPO_ROOT" \
  --runtime-metrics-url http://127.0.0.1:8091/metrics \
  --confirm-production
