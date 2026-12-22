Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$report = Join-Path $repoRoot 'reports/runtime-final-smoke.json'

& (Join-Path $PSScriptRoot 'run-gameplay-baseline.ps1') -Games '10' -Iterations 1 -Transport websocket -Output 'reports/runtime-final-smoke.json'
$result = Get-Content -LiteralPath $report -Raw | ConvertFrom-Json
foreach ($scale in $result.scales) {
    if ($scale.commands -le 0 -or $scale.connectionsOpened -le 0 -or -not $scale.instrumentation.networkWebSocketMeasured) {
        throw 'Runtime WebSocket smoke was not exercised.'
    }
    if ($scale.runtime.runtimeCoveragePercent -ne 100 -or
        $scale.runtime.legacyFallbackCount -ne 0 -or
        $scale.runtime.unsupportedCommandCount -ne 0 -or
        $scale.runtime.patchEventContractInvalidCount -ne 0 -or
        $scale.runtime.initialStatePerCommandCount -ne 0 -or
        $scale.runtime.snapshotPostAppendFailureCount -ne 0) {
        throw 'Runtime correctness counters failed.'
    }
}
Write-Host "Runtime final smoke PASS. Report: $report"
