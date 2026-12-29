# Production Load Testing

Use the seeded `test01@test.com` through `test500@test.com` accounts to run
controlled CommanderZone production load phases.

The load test keeps the product scope as a manual Commander table. It uses the
existing rooms, decks, game start, runtime WebSocket ticket, and runtime command
flows.

## Command From Windows

```powershell
$env:LOAD_TEST_USER_PASSWORD = "<seeded-user-password>"
powershell -ExecutionPolicy Bypass -File .\scripts\run-production-load-test.ps1 `
  -Users 100 `
  -ApiBaseUrl https://api.commanderzone.com `
  -ProductionHost <ssh-host> `
  -ProductionPath /opt/commanderZone `
  -ConfirmProduction
```

## Command Directly On The Linux Server

Run this from the production checkout, for example `/opt/commanderZone`:

```bash
cd /opt/commanderZone
export LOAD_TEST_USER_PASSWORD="<seeded-user-password>"
bash scripts/run-production-load-test.sh \
  --users 100 \
  --api-base-url https://api.commanderzone.com \
  --production-path /opt/commanderZone \
  --confirm-production
```

Run phases manually one by one:

```bash
bash scripts/run-production-load-test.sh --users 100 --api-base-url https://api.commanderzone.com --production-path /opt/commanderZone --confirm-production
bash scripts/run-production-load-test.sh --users 280 --api-base-url https://api.commanderzone.com --production-path /opt/commanderZone --confirm-production
bash scripts/run-production-load-test.sh --users 500 --api-base-url https://api.commanderzone.com --production-path /opt/commanderZone --confirm-production
```

Allowed phases:

- PowerShell: `-Users 100`, `-Users 280`, `-Users 500`, or `-AllPhases`.
- Linux Bash: `--users 100`, `--users 280`, `--users 500`, or `--all-phases`.
- `100`: 25 games with 4 connected users each.
- `280`: 70 games with 4 connected users each.
- `500`: 125 games with 4 connected users each.

Local validation:

```powershell
$env:LOAD_TEST_USER_PASSWORD = "<seeded-user-password>"
powershell -ExecutionPolicy Bypass -File .\scripts\run-production-load-test.ps1 `
  -Users 100 `
  -ApiBaseUrl http://127.0.0.1:8000 `
  -LocalDryRun
```

`-LocalDryRun` uses 4 active users for 30 seconds while preserving selected
phase metadata.

## Server Metrics

The PowerShell runner captures server metrics through SSH when `-ProductionHost`
is provided. The Linux runner captures the same metrics directly on the
production server through `--production-path`.

Both runners capture:

- `docker stats` and `docker inspect` for `api`, `websocket`, `game-runtime`,
  and `database`;
- Go runtime `/metrics`;
- PostgreSQL activity, lock, transaction, deadlock, temp-file, and DB-size
  counters.

Reports are written under:

```text
reports/load-tests/<run-id>/users-<phase>/
```

Important files:

- `summary.md`: operator summary and server gate result.
- `k6-summary.md`: k6 threshold and client-side metrics summary.
- `k6-summary.json`: full k6 summary.
- `server-metrics-before.json`: server snapshot before the phase.
- `server-metrics-after.json`: server snapshot after the phase.
- `server-metrics-delta.json`: numeric deltas and restart deltas.
- `manifest.json`: users, rooms, games, and run metadata produced by k6.

## Re-Running A Failed Phase

Do not continue from `100` to `280` until the current phase has both:

- `k6 status: pass` in `summary.md`;
- `server status: pass` in `summary.md`.

If k6 reports `permission denied` for `/reports/k6-summary.json` on Linux,
update to the runner version that executes the k6 container with the current
Linux UID/GID. Old partial report folders can be kept for diagnosis or removed
before re-running the same phase.

Expected setup/cleanup responses such as `409` while resolving turn-order ties,
and `403`/`404` while cleaning up an already-closed game, are excluded from
`http_req_failed`. Unexpected responses are still tracked by
`cz_http_unexpected_failure_rate` and logged in `k6-output.log`.

## Critical Gates

The k6 thresholds fail the run when:

- HTTP error rate is at least `1%`;
- WebSocket command error rate is at least `0.1%`;
- WebSocket command resync rate is at least `0.5%`;
- WebSocket command ack p95 is at least `200ms`;
- WebSocket command ack p99 is at least `500ms`;
- WebSocket connect p95 is at least `1500ms`;
- setup or cleanup failure rate is non-zero.

The wrapper also fails when server deltas show container restarts, runtime queue
full or unsupported-command counters, runtime ownership rejects, PostgreSQL
deadlocks, or waiting lock growth.

## Gameplay capacity ladder

Run the gameplay-only scenario from the production server, one phase at a time.
The dedicated launcher uses ten minutes of gameplay and one command every two
seconds per table. Four connections per table remain open, with one active
command driver and three receiving players. Opening hands are confirmed before
the measured gameplay phase; players leave their test rooms during cleanup.

| Players | Games | Approximate commands/s |
| ---: | ---: | ---: |
| 40 | 10 | 5 |
| 100 | 25 | 12.5 |
| 200 | 50 | 25 |
| 300 | 75 | 37.5 |
| 500 | 125 | 62.5 |

```bash
# LOAD_TEST_USER_PASSWORD must already be set to the seeded-account password.
bash scripts/run-production-gameplay-capacity.sh 40 --confirm-production
```

Advance only after both k6 and server gates pass. The scenario additionally
requires all planned sockets to connect and complete their hold and at least 80%
of the nominal command acknowledgements. Command timeout, early disconnect and
insufficient samples must not count as a successful capacity test. The watchdog
stops on sustained command errors above 2% or ack p95 above 2000 ms. Collect
runtime actor queue depth, capacity, wait time, gateway backpressure, live actor
count, PHP, PostgreSQL and Docker samples. Actor count includes resident actors
and is not necessarily the number of actively connected games.

For alert calibration, use the largest passing phase and repeat it for a longer
hold under representative mixed traffic before treating it as sustainable.
Initially use 70%, 85% and 95% of that measured capacity as warning levels,
combined with command latency, queue saturation, host CPU/memory and error
rates. A gameplay-only result represents one command driver per table and cannot
establish capacity under simultaneous manual actions from all four players or
mixed web traffic. These alerts are proposed thresholds until the production
measurements are available.

## Combined navigation and gameplay

Run the combined ladder from the production server with 500 idle, verified
test accounts and their private load-test decks. The first accounts browse
and the next accounts play. Each phase creates its own rooms and reports.
The launcher stops at the first failed phase. A failed setup or an interrupted
run requires checking for remaining test rooms before starting another phase.

| Phase | Navigators | Tables | Players | Total |
|---:|---:|---:|---:|---:|
| 1 | 50 | 10 | 40 | 90 |
| 2 | 100 | 10 | 40 | 140 |
| 3 | 100 | 25 | 100 | 200 |
| 4 | 150 | 25 | 100 | 250 |
| 5 | 150 | 50 | 200 | 350 |
| 6 | 200 | 50 | 200 | 400 |
| 7 | 200 | 75 | 300 | 500 |

```bash
# Supply LOAD_TEST_USER_PASSWORD through the environment.
bash scripts/run-production-mixed-capacity.sh --confirm-production
```

The ten navigation reads start 30 seconds before the gameplay sockets.
Measure ten minutes of overlap, with one driver per table sending a command
every two seconds. The final 30 seconds allow the sockets to close. Setup
and teardown are additional. Use the per-route stable metrics, the connection
and ready timings, the command acknowledgements and server samples together.
All players must connect, become ready and complete their hold. Each navigation
route must stay below 500 ms p95, 1000 ms p99 and 1% errors. The gameplay
and server gates above also apply. The supervisor stops on a canceled
acquisition or sustained pool saturation. The last passing phase and first
failed phase bracket capacity for this traffic mix. If all pass, 500 is the
highest tested population. Repeat the last passing phase for a longer hold
before using it to calibrate alerts.
