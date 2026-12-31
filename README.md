# CommanderZone

Monorepo for a manual online Magic: The Gathering Commander table.

## Local architecture

- `web-api/` runs the Go HTTP API, database migrations and background workers.
- `game-runtime/` runs the Go gameplay actor and WebSocket gateway.
- `frontend/` contains the Angular client and Playwright tests.
- Docker Compose provides PostgreSQL, Mercure and Mailpit.

The game remains a manual table. The runtime does not implement a complete Magic rules engine.

## Start locally on Windows

Install Docker Desktop with the Compose plugin and Node.js 22. Go and PHP are not required on the host.

From the repository root:

```powershell
docker compose up -d --build --wait
docker compose ps
docker compose exec -T api /web-api database-migrate --check
cd frontend
npm ci
npm start
```

Open [the frontend](http://localhost:4200). The API is available at [http://localhost:8000](http://localhost:8000), with readiness at [http://localhost:8000/readyz](http://localhost:8000/readyz). Mercure listens on port 3000, the game runtime on 8091 (with a compatibility mapping on 8081), PostgreSQL on 5433, and Mailpit on [http://localhost:8025](http://localhost:8025). Use the same hostname throughout a browser session.

Compose runs the Go migration service before starting the API and runtime. Existing database data is stored in the `commanderzone_database_data` volume. Back up important local data before applying migrations after a pull. Avoid `docker compose down -v` unless you intend to delete local data.

For a post-pull refresh on Windows, run:

```powershell
.\update-project.ps1
.\scripts\local-room-preflight.ps1
```

The update script rebuilds the Go images by default, installs frontend dependencies, applies and checks migrations, runs Go tests and vet, and builds the frontend. The preflight creates a local test account and rooms to check CORS and room creation. See [update options](docs/update-project.md).

## Validation

Run Go checks using Docker when Go is not installed locally:

```powershell
$root = (Get-Location).Path
foreach ($module in @('web-api', 'game-runtime')) {
  docker run --rm -v "${root}:/workspace:ro" -v cz-mana-go-cache:/root/.cache/go-build -v cz-mana-go-mod:/go/pkg/mod -w "/workspace/$module" golang:1.22.12-bookworm sh -c 'go test ./... && go vet ./...'
  if ($LASTEXITCODE -ne 0) { throw "Go checks failed for $module" }
}
cd frontend
npm test -- --watch=false
npm run build
```

The runtime's optional PostgreSQL integration tests are documented in [game-runtime/README.md](game-runtime/README.md). Playwright uses the running local backend and starts Angular when needed.

## Catalog maintenance

Check catalog counts before importing:

```powershell
docker compose exec -T api /web-api catalog-check
```

For a small Scryfall import, run `docker compose exec -T api /web-api scryfall-sync --limit=100`. A full import and catalog refresh can be expensive. See the Go command implementation before running maintenance against existing data. Catalog reset requires explicit destructive flags.

Full catalog updates also refresh the official Commander lists from [MTGJSON](https://mtgjson.com/downloads/all-files/). To populate Community on an existing card catalog, apply the database migrations and run `docker compose exec -T api /web-api precons-sync`. Local imports can supply `--precons-file=/path/to/AllDeckFiles.tar.gz`. The catalog keeps the original lists and each saved copy belongs to the player.

The API contract is in [docs/openapi.yaml](docs/openapi.yaml).

## GitHub Actions (CI/CD)

### CI workflows for PRs

- `backend-ci.yml`: Go API tests, migrations and vet.
- `frontend-ci.yml`: frontend build + unit tests on PRs touching `frontend/**`.

Both are also reusable workflows (`workflow_call`) so the release pipeline can invoke them on merges to `main`.

### Release workflow for `main`

- `repo-main-release.yml` runs on `push` to `main` (and manual dispatch).
- It orchestrates:
  1. Backend CI
  2. Frontend CI
  3. Backend deploy (Hetzner)
  4. Frontend deploy (Vercel production)

Deploy order is backend first, then frontend. If frontend deploy fails after backend deploy succeeded, the release workflow fails and remains visible for follow-up (no automatic rollback).

### Backend deploy guardrail 

`backend-deploy.yml` now runs via `workflow_call` (from the main release workflow) or manual dispatch.

For production safety, `HETZNER_ENV_FILE` is mandatory and must be exactly:

- `/opt/commanderZone/.env.prod`

Deploys are rejected if that path is missing, different, points to `.env`, or does not exist on the server.

The backend deploy starts and verifies one `lifecycle-sweeper` and one
`runtime-stop-worker` after migrations. They are required for the 120-second
hot grace, runtime hibernation, and final 30-minute cleanup of an entirely
offline game.

### Frontend deploy requirements

`frontend-deploy.yml` deploys to Vercel production (`vercel deploy --prod`) and requires these GitHub repository secrets:

- `VERCEL_TOKEN`
- `VERCEL_ORG_ID`
- `VERCEL_PROJECT_ID`

### E2E workflow (out of merge gate)

- `frontend-e2e.yml` is manual (`workflow_dispatch`) and runs the Playwright suite with artifact upload.
- It is intentionally outside the blocking PR/main merge gate to keep release validation focused on Go backend and frontend build/unit checks.
