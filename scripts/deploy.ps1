# Build Reelkeep and update the normal-folder desktop copy.
#
# Usage:
#   .\scripts\deploy.ps1
#   .\scripts\deploy.ps1 -Project D:\project\pektino-project
#   .\scripts\deploy.ps1 -NoBuild -NoLaunch
#
# The workspace copy is low-integrity under the DSH sandbox, so the desktop
# executable must be copied to a normal folder before it can write projects.
param(
    [string]$Target = 'D:\Reelkeep',
    [string]$Project = '',
    [switch]$NoBuild,
    [switch]$NoLaunch,
    [switch]$SkipWeb
)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
$oldCache = $env:GOCACHE
$oldTmp = $env:GOTMPDIR
try {
    if (-not $NoBuild) {
        if (-not $SkipWeb) {
            $pnpm = Get-Command pnpm -ErrorAction SilentlyContinue
            if ($pnpm) {
                Write-Host 'building frontend...' -ForegroundColor Cyan
                Push-Location (Join-Path $root 'web')
                try { & $pnpm.Source build } finally { Pop-Location }
                if ($LASTEXITCODE -ne 0) { throw "frontend build failed ($LASTEXITCODE)" }
            } else {
                Write-Host 'pnpm not found; using existing web\dist' -ForegroundColor Yellow
            }
        }
        $env:GOCACHE = Join-Path $root '.tmp-gocache'
        $env:GOTMPDIR = Join-Path $root '.tmp-gotmp'
        New-Item -ItemType Directory -Force $env:GOCACHE, $env:GOTMPDIR | Out-Null
        Write-Host 'building reelkeep.exe + reelkeep-desktop.exe...' -ForegroundColor Cyan
        & (Join-Path $root 'scripts\build.ps1')
        if ($LASTEXITCODE -ne 0) { throw "build failed ($LASTEXITCODE)" }
    }

    if (-not (Test-Path $Target)) { New-Item -ItemType Directory -Force $Target | Out-Null }
    $dest = Join-Path $Target 'reelkeep-desktop.exe'
    Get-Process reelkeep-desktop -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -and $_.Path.Equals($dest, [StringComparison]::OrdinalIgnoreCase) } |
        Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 500

    Copy-Item (Join-Path $root 'reelkeep.exe') $Target -Force
    Copy-Item (Join-Path $root 'reelkeep-desktop.exe') $Target -Force
    # Bundle yt-dlp next to the app when it was fetched for the installer,
    # so the deployed copy matches the installed layout.
    $bundledYtDlp = Join-Path $root 'dist\yt-dlp.exe'
    if (Test-Path $bundledYtDlp) { Copy-Item $bundledYtDlp $Target -Force }
    $cfg = Join-Path $Target 'configs'
    if (-not (Test-Path $cfg)) { New-Item -ItemType Directory -Force $cfg | Out-Null }
    Copy-Item (Join-Path $root 'configs\sources.json') $cfg -Force
    Write-Host "updated $Target" -ForegroundColor Green

    if (-not $NoLaunch) {
        # An empty -ArgumentList array is rejected by parameter validation,
        # so launch without arguments when no project is given.
        if ($Project) {
            Start-Process -FilePath $dest -ArgumentList @('-project', $Project) -WorkingDirectory $Target
        } else {
            Start-Process -FilePath $dest -WorkingDirectory $Target
        }
        Write-Host "started $dest" -ForegroundColor Green
    }
} finally {
    $env:GOCACHE = $oldCache
    $env:GOTMPDIR = $oldTmp
    Remove-Item (Join-Path $root '.tmp-gocache'), (Join-Path $root '.tmp-gotmp') -Recurse -Force -ErrorAction SilentlyContinue
    Pop-Location
}
