# Local performance baseline on Windows

The existing k6 scenario supports `web` (deck list, editor detail/tokens, card search and language/options), `navigation` and `panels`. The PowerShell launcher uses the local Compose network and the pinned k6 image. It records the checkout, catalog counts, configuration and raw k6 summary under `reports/local-baseline-*`.

While Scryfall is importing, inspect the scenario and run the existing script tests without generating application traffic:

```powershell
.\scripts\run-local-performance-baseline.ps1 -InspectOnly
node --test scripts/navigation-web-profile.test.mjs scripts/load-test-gates.test.mjs scripts/sql-load-delta.test.mjs
```

Once the catalog import completes, use the existing local seeded account password in `USER_PASSWORD` (supply it through the environment). The launcher checks the completion marker in the catalog log. If a later import uses another log, pass `-CatalogLog` with its path.

```powershell
.\scripts\run-local-performance-baseline.ps1 -Mix web -Users 1
.\scripts\run-local-performance-baseline.ps1 -Mix navigation -Users 1
.\scripts\run-local-performance-baseline.ps1 -Mix web -Users 5
```

Each CI run performs two iterations per user. Use the one-user result to confirm fixture access and endpoint coverage, and the five-user result as a short local regression smoke. These sample sizes cannot establish production p95/p99 or server capacity. Keep the same account decks, catalog, code configuration and Docker resources for comparisons. The existing scenario retains its endpoint thresholds; failed gates are recorded rather than relaxed. After this smoke, longer runs and read-only SQL diagnostics can identify which endpoint warrants optimization.

The launcher does not seed users or modify the catalog. Existing test accounts must have a usable deck for the web profile. Keep database imports, index rebuilds and unrelated benchmarks idle during measurement.
