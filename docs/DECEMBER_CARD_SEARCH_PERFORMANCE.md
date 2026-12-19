# December 2026 card search and language performance

Production baseline `88b68f9ed5fd9e3fa87146a0c8fca3609b93fd1d` (19 December, one VU, two-minute stable period) failed three endpoint budgets: filtered card search p95 1349 ms, languages 731.6 ms and prefix search 729.6 ms. Server gates passed. The dominant SQL delta included a 1981.85 ms ranked selection and a 1100.82 ms language coverage reconstruction.

Changes: folded B-tree prefix indexes complement existing trigram indexes; locale name and printed-name matching now uses independent indexable branches with the original minimum ranking. Search page and coverage caches retain their existing TTLs with probabilistic early recomputation disabled. The catalog sync and print backfill prepare coverage outside HTTP requests. After deploying or clearing the production cache, execute the following command using the normal production API container and environment, with the same cache directory used by HTTP workers:

```bash
php bin/console app:card-language-coverage:warm --env=prod --no-debug
```

Apply Doctrine migrations before running the production comparison. The five new indexes are created concurrently. A cache miss after expiry or an out-of-band catalog write can still rebuild coverage synchronously. Check the command output before measuring; there is no change to the API response contract.

Local diagnostics on 473,923 cards: three alternating-order before/after runs with both versions using the new indexes, bypassing selection cache. Ordered result hashes and totals match in every run (`sol`: 65; `dragon` page 2: 282). Median selection times before/after: 155.24/86.62 ms (`sol`), 294.33/313.97 ms (`dragon`). The corresponding warmed EXPLAIN medians are 43.62/50.78 ms and 231.38/147.61 ms. These measurements vary and do not establish production latency improvements. The five prefix indexes are valid and used in the prefix plan, totaling approximately 33 MB on the local catalog. The initial local pre-index samples were collected while other local work was running and should not be used as controlled A/B evidence.

Repeat the same production `web` profile at one user, with the same deck fixture, gzip negotiation and endpoint gates. Record the deployed merge commit. If all budgets pass, run ten users. For cold selection diagnostics use `scripts/explain-card-rules-search.php /app sol` and `... dragon` in a safe read-only diagnostic session. Repeat in alternating order and retain ordered IDs hashes. Do not equate warmed EXPLAIN execution with HTTP p95.

## Production confirmation — 19 December 2026

Deployed merge `700ab16ced01c15716df60d2f81f6ce38b9208c6`. One-user external run `czlt-20261219-171617`: k6 and server gates passed. Filtered search p95 321.7 ms, prefix 174 ms, languages 77.2 ms. Coverage was explicitly warmed before this run. Full backend validation: 1,415 tests / 16,237 assertions, 13 deprecations and 80 notices; targeted 75 tests / 639 assertions passed.

Monitoring repair: PowerShell captures all metric sections in one SSH connection, retries exit 255, preserves individual command failures, and closes command stdin to avoid consuming the remote script. Linux accepts an empty optional runtime metrics URL, falling back to localhost. Existing gate tests: 8 passed. Ten-user external run `czlt-20261219-173255` passed k6 and server gates with zero collector errors. Fifty-user external run `czlt-20261219-173739` completed the stable phase but lost SSH during ramp-down and was aborted by the watchdog. The final fifty-user run `czlt-20261219-164358` ran from the production server with local monitoring and the explicit runtime URL. It completed 746 iterations, zero interruptions, all HTTP and server gates passed, and zero collector errors. Stable samples per endpoint: 477–481. Highest stable p95 182.7 ms; highest p99 238.8 ms. No stable endpoint errors, no waiting locks in 30 samples, peak 13 PostgreSQL connections of 100. The cumulative deadlock counter stayed at its existing value of 1.

| Endpoint | 10 VU external p95 (ms) | 50 VU server-origin p95 (ms) |
| --- | ---: | ---: |
| Search options | 180.9 | 182.7 |
| Deck detail | 184.9 | 166.1 |
| Filtered search | 92.2 | 108.5 |
| Prefix search | 90.9 | 93.8 |
| Languages | 68.5 | 70.2 |

The fifty-user run uses a different network origin; its timings must not be interpreted as a controlled speed comparison against the external ten-user run. The two-minute stable period is an initial capacity gate. Subsequent 100-user testing should use the same generator position and collector configuration, with a longer stable period when establishing sustained capacity.

## Next capacity gate: 100 concurrent users

Use `scripts/run-production-web-100.sh` from the production server. The launcher fixes the web profile, 100 virtual users, five-minute stable period, explicit runtime metrics URL and deployed commit. Existing k6 thresholds and automatic stop conditions remain active. Allow approximately seven minutes plus setup, graceful shutdown and report collection. The test only reads the web/editor endpoints after authenticating the seeded accounts.

```bash
# Supply the existing test-account password through LOAD_TEST_USER_PASSWORD.
bash scripts/run-production-web-100.sh --confirm-production
```

Compare against the successful 50-user server-origin run `czlt-20261219-164358`. Require both k6 and server status to pass, with all metric samples collected. Retain the report before increasing concurrency further.

## 100-user production gate — 19 December 2026

Server-origin run `czlt-20261219-175007`, deploy `700ab16ced01c15716df60d2f81f6ce38b9208c6`, five-minute stable phase. Completed 2,487 iterations, zero interruptions, zero stable endpoint HTTP errors, 49 server snapshots and no collector errors. Server gates passed (no new deadlocks or restarts, peak 13 connections, zero waiting locks). k6 failed all twelve endpoint p95 budgets (567–684 ms, p99 708–838 ms). Deck detail 683.7 ms, search options 654.2 ms, filtered page 567.2 ms, prefix 575.3 ms, languages 593.0 ms. API CPU sampled maximum 93.05%, average 70.2%; PostgreSQL maximum 55.93%, average 42.0%. The generalized latency increase warrants investigation of PHP execution/queuing and shared request costs before increasing concurrency. Queue depth is unavailable in the collector, so CPU/thread samples alone cannot prove request queuing. Raw reports are preserved under `reports/load-tests/czlt-20261219-175007/users-100`.

After the options cache and deck read improvements, server-origin run `czlt-20261219-200841` passed all twelve endpoint budgets and server gates. It completed 2,775 iterations with zero interruptions; maximum stable p95 was 392.2 ms (deck detail). PHP had all four threads busy in 29 of 49 samples. The production-specific Caddyfile still needs metrics enabled for queue-depth measurement.

## Next capacity gate: 200 concurrent users

Run the dedicated launcher from the production server with the seeded account password available in `LOAD_TEST_USER_PASSWORD`.

```bash
bash scripts/run-production-web-200.sh --confirm-production
```

The scenario uses the same web profile, gzip transport, five-minute stable phase and one-minute ramp stages. It retains the existing HTTP and server gates, including the automatic stop conditions. Compare with `czlt-20261219-200841`, and require all endpoint and server gates to pass before increasing concurrency. Enable queue-depth metrics on the mounted production Caddyfile to measure PHP queuing during this test. The 200-user phase is also accepted by both generic runners for navigation; existing gameplay phase sizes are unchanged.
