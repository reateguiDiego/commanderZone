#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 1 || "$1" != "--confirm-production" ]]; then
  echo "Usage: bash scripts/run-production-mixed-capacity.sh --confirm-production" >&2
  exit 2
fi
: "${LOAD_TEST_USER_PASSWORD:?Set the seeded account password in LOAD_TEST_USER_PASSWORD}"
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$script_dir/.." && pwd)"
export DEPLOYED_COMMIT="$(git -C "$root" rev-parse HEAD)"

# Change one population at a time. Each phase has a separate report and teardown.
for phase in 50:40 100:40 100:100 150:100 150:200 200:200 200:300; do
  export MIXED_NAVIGATORS="${phase%:*}"
  players="${phase#*:}"
  echo "Navigators=$MIXED_NAVIGATORS players=$players tables=$((players / 4))"
  bash "$script_dir/run-production-load-test.sh" --scenario combined --users "$players" \
    --duration-minutes 10 --command-interval-ms 2000 --production-path "$root" \
    --runtime-metrics-url http://127.0.0.1:8091/metrics --confirm-production
done
