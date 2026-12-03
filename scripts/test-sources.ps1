# Live-test the compiled built-in sources in a disposable, isolated project.
#
# Usage:
#   .\scripts\test-sources.ps1                 # all sources, 1 item per rank
#   .\scripts\test-sources.ps1 -Only qise      # one source
#   .\scripts\test-sources.ps1 -Limit 2 -Keep  # keep the project/state for inspection
#   .\scripts\test-sources.ps1 -SkipBuild      # reuse .tmp-src-test\reelkeep.exe
#
# Isolation: the server gets its own APPDATA under .tmp-src-test\appdata, so
# real source-state.json / secrets / project data are never read or written.
param(
    [int]$Port = 8801,
    [int]$Limit = 1,
    [string]$Only = '',
    [switch]$SkipBuild,
    [switch]$Keep
)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$base = Join-Path $root '.tmp-src-test'
$project = Join-Path $base 'project'
$appData = Join-Path $base 'appdata'
$exe = Join-Path $base 'reelkeep.exe'
$log = Join-Path $base 'server.log'
$url = "http://127.0.0.1:$Port"

function Wait-Healthy([int]$TimeoutSec = 30) {
    $deadline = (Get-Date).AddSeconds($TimeoutSec)
    while ((Get-Date) -lt $deadline) {
        try {
            $r = Invoke-RestMethod -Uri "$url/api/health" -TimeoutSec 2
            if ($r.ok) { return }
        } catch { }
        Start-Sleep -Milliseconds 250
    }
    throw "server not ready in ${TimeoutSec}s, see $log"
}

function Test-PortFree([int]$p) {
    $listener = $null
    try {
        $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, $p)
        $listener.Start()
        return $true
    } catch {
        return $false
    } finally {
        if ($listener) { $listener.Stop() }
    }
}

function Short([string]$s, [int]$n = 90) {
    if (-not $s) { return '' }
    if ($s.Length -le $n) { return $s }
    return $s.Substring(0, $n)
}

if (-not (Test-PortFree $Port)) {
    throw "port $Port is in use; close the process or pass -Port"
}

Push-Location $root
$oldAppData = $env:APPDATA
$oldLocalAppData = $env:LOCALAPPDATA
$child = $null
try {
    New-Item -ItemType Directory -Force $project, (Join-Path $project 'media'), $appData, (Join-Path $appData 'Local') | Out-Null
    Set-Content -LiteralPath (Join-Path $project 'project.json') -Value '{"version":1,"kind":"reelkeep-project"}' -Encoding utf8
    $env:APPDATA = $appData
    $env:LOCALAPPDATA = Join-Path $appData 'Local'

    if (-not $SkipBuild) {
        Write-Host 'building reelkeep.exe ...' -ForegroundColor Cyan
        $env:GOMODCACHE = Join-Path $root '.tmp-gomod'
        $env:GOCACHE = Join-Path $root '.tmp-gocache'
        $env:CGO_ENABLED = '0'
        $go = 'D:\software\Go\bin\go.exe'
        if (-not (Test-Path $go)) { $go = 'go' }
        & $go build -o $exe ./cmd/reelkeep
        if ($LASTEXITCODE -ne 0) { throw "build failed ($LASTEXITCODE)" }
    }
    if (-not (Test-Path $exe)) { throw "missing $exe; retry without -SkipBuild" }

    if (Test-Path $log) { Remove-Item -LiteralPath $log -Force }
    $child = Start-Process -FilePath $exe -ArgumentList @(
        '-project', $project, '-port', "$Port", '-no-browser'
    ) -WorkingDirectory $base -RedirectStandardOutput $log -RedirectStandardError "$log.err" -PassThru -WindowStyle Hidden
    Wait-Healthy

    $sources = Invoke-RestMethod -Uri "$url/api/sources" -TimeoutSec 15
    $items = @($sources.items)
    Write-Host ("sources: {0}" -f (($items | ForEach-Object { "$($_.id)($($_.ranks.Count))" }) -join ', ')) -ForegroundColor Cyan

    $health = Invoke-RestMethod -Method Post -Uri "$url/api/sources/health" -ContentType 'application/json' -Body '{}' -TimeoutSec 90
    Write-Host 'health:' -ForegroundColor Cyan
    $health.items | Select-Object id, ok, latencyMs, code, @{ n = 'error'; e = { Short $_.error 60 } } | Format-Table -AutoSize | Out-String -Width 140 | Write-Host

    $ids = $items | ForEach-Object { $_.id }
    if ($Only) {
        if ($ids -notcontains $Only) { throw "unknown source $Only (available: $($ids -join ', '))" }
        $ids = @($Only)
    }
    $failedRanks = 0
    foreach ($id in $ids) {
        $body = @{ id = $id; limit = $Limit } | ConvertTo-Json -Compress
        try {
            $r = Invoke-RestMethod -Method Post -Uri "$url/api/sources/test-all" -ContentType 'application/json' -Body $body -TimeoutSec 300
            $ok = [int]$r.passed
            $total = [int]$r.total
            $color = if ($ok -eq $total) { 'Green' } elseif ($ok -gt 0) { 'Yellow' } else { 'Red' }
            Write-Host ("{0}: {1}/{2} passed" -f $id, $ok, $total) -ForegroundColor $color
            foreach ($res in @($r.results | Where-Object { -not $_.ok })) {
                $failedRanks++
                $extra = @()
                if ($res.mode) { $extra += "mode=$($res.mode)" }
                if ($res.contentType) { $extra += "type=$($res.contentType)" }
                if ($res.resolveURL) { $extra += "url=$(Short $res.resolveURL 80)" }
                $suffix = if ($extra.Count -gt 0) { ' [' + ($extra -join ', ') + ']' } else { '' }
                Write-Host ("  - {0}: {1}{2}" -f $res.rank, (Short $res.error 100), $suffix) -ForegroundColor DarkYellow
            }
            foreach ($res in @($r.results | Where-Object { $_.mediaError })) {
                Write-Host ("  ~ {0}: 媒体探测未确认 - {1}" -f $res.rank, (Short $res.mediaError 100)) -ForegroundColor DarkGray
            }
        } catch {
            $failedRanks++
            Write-Host ("{0}: test failed - {1}" -f $id, (Short $_.Exception.Message 160)) -ForegroundColor Red
        }
    }

    Write-Host ''
    Write-Host "offline fixtures: go test ./internal/builtinsources/ -run 'TestBuiltinFixtures|TestQiseMergedRanks'" -ForegroundColor DarkGray
    Write-Host "project: $project" -ForegroundColor DarkGray
    if ($failedRanks -gt 0) { exit 2 }
} finally {
    if ($child -and -not $child.HasExited) {
        Stop-Process -Id $child.Id -Force -ErrorAction SilentlyContinue
        Start-Sleep -Milliseconds 300
    }
    $env:APPDATA = $oldAppData
    $env:LOCALAPPDATA = $oldLocalAppData
    Pop-Location
    if (-not $Keep) {
        Remove-Item -LiteralPath (Join-Path $base 'server.log.err') -Force -ErrorAction SilentlyContinue
    }
}
