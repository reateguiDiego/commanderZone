#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

if [[ $# -ne 2 || "$2" != "--confirm-production" ]]; then
  echo "Usage: bash scripts/run-production-gameplay-capacity.sh 40|100|200|300|500 --confirm-production" >&2
  exit 2
fi
case "$1" in 40|100|200|300|500) ;; *) echo 'Invalid gameplay phase' >&2; exit 2 ;; esac
: "${LOAD_TEST_USER_PASSWORD:?Set the seeded account password in LOAD_TEST_USER_PASSWORD}"

export DEPLOYED_COMMIT="$(git -C "$REPO_ROOT" rev-parse HEAD)"
exec bash "$SCRIPT_DIR/run-production-load-test.sh" \
  --users "$1" --scenario gameplay --duration-minutes 10 \
  --command-interval-ms 2000 \
  --api-base-url https://api.commanderzone.com \
  --production-path "$REPO_ROOT" \
  --runtime-metrics-url http://127.0.0.1:8091/metrics \
  --confirm-production
