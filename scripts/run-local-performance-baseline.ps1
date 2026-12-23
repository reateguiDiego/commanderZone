param(
    [ValidateSet('web', 'navigation', 'panels')]
    [string] $Mix = 'web',
    [ValidateRange(1, 5)]
    [int] $Users = 1,
    [string] $CatalogLog = 'reports/catalog-refresh-20261219.log',
    [switch] $InspectOnly
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path $PSScriptRoot -Parent
$scenario = Join-Path $repo 'load-tests'
$network = 'commanderzone_default'
$image = 'grafana/k6:2.1.0'
$commonArgs = @('run', '--rm', '--network', $network,
    '-e', 'K6_NO_USAGE_REPORT=true', '-e', 'PROFILE=ci',
    '-e', "USERS=$Users", '-e', "NAVIGATION_MIX=$Mix",
    '-e', 'API_BASE_URL=http://web-api:8092', '-v', "${scenario}:/scripts:ro")

Push-Location $repo
try {
    if ($InspectOnly) {
        & docker @commonArgs $image inspect /scripts/commanderzone-navigation.k6.js
        if ($LASTEXITCODE -ne 0) { throw 'k6 scenario inspection failed.' }
        return
    }

    if (-not (Test-Path -LiteralPath $CatalogLog) -or
        -not (Select-String -LiteralPath $CatalogLog -SimpleMatch 'Card catalog full import completed.' -Quiet)) {
        throw 'Catalog refresh completion has not been confirmed. Wait for the import or select its completed log with -CatalogLog.'
    }
    if ([string]::IsNullOrWhiteSpace($env:USER_PASSWORD)) {
        throw 'Set USER_PASSWORD to the local seeded test account password before running.'
    }
    $health = Invoke-WebRequest -Uri 'http://127.0.0.1:8092/readyz' -TimeoutSec 10
    if ($health.StatusCode -ne 200) { throw 'Local API is not ready.' }

    $stamp = Get-Date -Format 'yyyyMMdd-HHmmss-fff'
    $report = Join-Path $repo "reports/local-baseline-$stamp-$Mix"
    New-Item -ItemType Directory -Path $report | Out-Null
    $commit = & git rev-parse HEAD
    if ($LASTEXITCODE -ne 0) { throw 'Could not identify the checkout.' }
    $catalog = & docker compose -f docker-compose.web-api-local.yml exec -T web-api /web-api catalog-maintain --mode=check
    if ($LASTEXITCODE -ne 0) { throw 'Catalog check failed.' }
    $catalog | Set-Content -LiteralPath (Join-Path $report 'catalog.txt') -Encoding utf8
    [ordered]@{
        commit = $commit
        date = [DateTimeOffset]::Now.ToString('o')
        profile = 'ci'
        mix = $Mix
        users = $Users
        target = 'local Docker API'
        k6Image = $image
        workingTree = @(& git status --short)
    } | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $report 'manifest.json') -Encoding utf8

    & docker @commonArgs '-e' 'USER_PASSWORD' '-v' "${report}:/reports" $image run --summary-export /reports/summary.json /scripts/commanderzone-navigation.k6.js 2>&1 |
        Tee-Object -FilePath (Join-Path $report 'k6.log')
    $result = $LASTEXITCODE
    Write-Host "Reports: $report"
    if ($result -ne 0) { throw "k6 failed ($result). Inspect the saved report." }
} finally {
    Pop-Location
}
