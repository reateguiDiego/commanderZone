[CmdletBinding()]
param(
    [ValidatePattern('^\d+(,\d+)*$')]
    [string] $Games = '10,25,50',
    [ValidateRange(1,100)]
    [int] $Iterations = 3,
    [ValidateSet('actor','websocket')]
    [string] $Transport = 'websocket',
    [string] $Output = 'reports/gameplay-performance-baseline.latest.json'
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$report = [IO.Path]::GetFullPath((Join-Path $repoRoot $Output))
$parent = Split-Path -Parent $report
New-Item -ItemType Directory -Force -Path $parent | Out-Null
$reportName = Split-Path -Leaf $report

& docker run --rm -v "${repoRoot}:/workspace:ro" -v "${parent}:/reports" -v cz-mana-go-cache:/root/.cache/go-build -v cz-mana-go-mod:/go/pkg/mod -w /workspace/game-runtime golang:1.22.12-bookworm go run ./cmd/runtime-bench "-games=$Games" "-iterations=$Iterations" "-transport=$Transport" -fail-on-gate "-output=/reports/$reportName"
if ($LASTEXITCODE -ne 0) { throw "Go runtime benchmark failed. Report: $report" }
if (-not (Test-Path -LiteralPath $report)) { throw 'Benchmark produced no report.' }
$result = Get-Content -LiteralPath $report -Raw | ConvertFrom-Json
if ($result.gate.status -ne 'pass' -or @($result.scales).Count -eq 0) { throw 'Benchmark gates failed or no scales were measured.' }
Write-Host "Go gameplay baseline PASS. Report: $report"
