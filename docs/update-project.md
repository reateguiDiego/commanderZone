# Project Update Script

Run `.\update-project.ps1` from the repository root after pulling changes. If PowerShell blocks local scripts, use `powershell -ExecutionPolicy Bypass -File .\update-project.ps1`.

## What it does

- Installs frontend dependencies from the lockfile with lifecycle scripts disabled by default.
- Builds and starts the Go Compose stack.
- Applies and checks PostgreSQL migrations.
- Runs Go tests and vet in Docker for both modules.
- Builds the Angular frontend.

Back up important local data before running the script because migrations may change the database.

## Options

- `-SkipFrontend` skips frontend installation and build.
- `-SkipBackend` starts only the local dependencies and skips backend checks and migrations.
- `-SkipDocker` skips starting the stack. Backend migration and validation steps still use Docker unless skipped separately.
- `-SkipMigrations` skips migrations and starts only the local dependencies when Docker startup is enabled.
- `-SkipChecks` skips Go checks and the frontend build.
- `-BuildApi:$false` starts the existing images without rebuilding.
- `-AllowNpmLifecycleScripts`, `-SkipNpmSignatureAudit` and `-AllowRiskyTanStackPackages` override the corresponding installation safeguards.

## Room preflight

```powershell
.\scripts\local-room-preflight.ps1
```

This checks migration status and creates a local test account and private rooms to verify CORS for both loopback hostnames.