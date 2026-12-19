#!/usr/bin/env bash
set -euo pipefail

# Production capacity gate: same web profile and generator origin as the
# successful 50-user run. The existing supervisor enforces all safety gates.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

if [[ "${1:-}" != "--confirm-production" || $# -ne 1 ]]; then
  echo "Usage: bash scripts/run-production-web-100.sh --confirm-production" >&2
  exit 2
fi
: "${LOAD_TEST_USER_PASSWORD:?Set the seeded account password in LOAD_TEST_USER_PASSWORD}"

export NAVIGATION_MIX=web
export DEPLOYED_COMMIT="$(git -C "$REPO_ROOT" rev-parse HEAD)"
exec bash "$SCRIPT_DIR/run-production-load-test.sh" \
  --users 100 \
  --scenario navigation \
  --duration-minutes 5 \
  --api-base-url https://api.commanderzone.com \
  --production-path "$REPO_ROOT" \
  --runtime-metrics-url http://127.0.0.1:8091/metrics \
  --confirm-production
