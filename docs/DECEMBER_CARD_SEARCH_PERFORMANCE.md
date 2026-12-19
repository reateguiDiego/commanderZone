# December 2026 card search and language performance

Production baseline `88b68f9ed5fd9e3fa87146a0c8fca3609b93fd1d` (19 December, one VU, two-minute stable period) failed three endpoint budgets: filtered card search p95 1349 ms, languages 731.6 ms and prefix search 729.6 ms. Server gates passed. The dominant SQL delta included a 1981.85 ms ranked selection and a 1100.82 ms language coverage reconstruction.

Changes: folded B-tree prefix indexes complement existing trigram indexes; locale name and printed-name matching now uses independent indexable branches with the original minimum ranking. Search page and coverage caches retain their existing TTLs with probabilistic early recomputation disabled. The catalog sync and print backfill prepare coverage outside HTTP requests. After deploying or clearing the production cache, execute the following command using the normal production API container and environment, with the same cache directory used by HTTP workers:

```bash
php bin/console app:card-language-coverage:warm --env=prod --no-debug
```

Apply Doctrine migrations before running the production comparison. The five new indexes are created concurrently. A cache miss after expiry or an out-of-band catalog write can still rebuild coverage synchronously. Check the command output before measuring; there is no change to the API response contract.

Local diagnostics on 473,923 cards: three alternating-order before/after runs with both versions using the new indexes, bypassing selection cache. Ordered result hashes and totals match in every run (`sol`: 65; `dragon` page 2: 282). Median selection times before/after: 155.24/86.62 ms (`sol`), 294.33/313.97 ms (`dragon`). The corresponding warmed EXPLAIN medians are 43.62/50.78 ms and 231.38/147.61 ms. These measurements vary and do not establish production latency improvements. The five prefix indexes are valid and used in the prefix plan, totaling approximately 33 MB on the local catalog. The initial local pre-index samples were collected while other local work was running and should not be used as controlled A/B evidence.

Repeat the same production `web` profile at one user, with the same deck fixture, gzip negotiation and endpoint gates. Record the deployed merge commit. If all budgets pass, run ten users. For cold selection diagnostics use `scripts/explain-card-rules-search.php /app sol` and `... dragon` in a safe read-only diagnostic session. Repeat in alternating order and retain ordered IDs hashes. Do not equate warmed EXPLAIN execution with HTTP p95.
