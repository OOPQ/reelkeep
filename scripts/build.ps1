# Build script: produce a single binary with web/dist embedded.
#
# Usage:
#   .\scripts\build.ps1                    # local Windows build
#   .\scripts\build.ps1 -All               # cross-compile 5 targets into dist\
#   .\scripts\build.ps1 -Version 0.2.0     # override version
#
# Keep this file ASCII-only: Windows PowerShell 5.1 reads BOM-less UTF-8 as ANSI.
param(
    [string]$Version = '',
    [switch]$All
)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
try {
    $cmd = Get-Command go -ErrorAction SilentlyContinue
    $go = if ($cmd) { $cmd.Source } else { '' }
    if (-not $go) {
        foreach ($p in @('D:\software\go\bin\go.exe', "$env:ProgramFiles\Go\bin\go.exe", "$env:LOCALAPPDATA\Programs\Go\bin\go.exe")) {
            if (Test-Path $p) { $go = $p; break }
        }
    }
    if (-not $go) { throw 'go not found; install Go 1.26+ or add it to PATH' }

    if (-not $Version) { $Version = (Get-Content (Join-Path $root 'VERSION') -Raw -Encoding ascii).Trim() }

    function New-SourceZip {
        $dist = Join-Path $root 'dist'
        if (-not (Test-Path $dist)) { New-Item -ItemType Directory -Path $dist | Out-Null }
        $tmp = Join-Path $env:TEMP ('reelkeep-sources-' + [guid]::NewGuid().ToString('N'))
        New-Item -ItemType Directory -Path $tmp | Out-Null
        try {
            $index = Join-Path $root 'sources\index.json'
            if (Test-Path $index) { Copy-Item $index $tmp -Force }
            $zip = Join-Path $dist "reelkeep-sources-$Version.zip"
            Compress-Archive -Path (Join-Path $tmp '*') -DestinationPath $zip -Force
            Write-Host "packaged $zip" -ForegroundColor Green
        } finally {
            Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
        }
    }

    if (-not (Test-Path (Join-Path $root 'web\dist\index.html'))) {
        throw 'web\dist is missing. Build the frontend first: cd web; pnpm install; pnpm build'
    }

    $env:CGO_ENABLED = '0'
    $ldflags = "-s -w -X main.version=$Version"
    if ($env:REELKEEP_UPDATE_PUBLIC_KEY) {
        $ldflags += " -X github.com/OOPQ/reelkeep/internal/update.PublicKey=$env:REELKEEP_UPDATE_PUBLIC_KEY"
    }

    # In this workspace the test builds use a project-local module cache. A
    # clean checkout without network access otherwise fails halfway through
    # "go: downloading ..."; use the local cache when it is available.
    if (-not $env:GOMODCACHE) {
        $localMod = Join-Path $root '.tmp-gomod'
        if (Test-Path $localMod) { $env:GOMODCACHE = $localMod }
    }
    if (-not $env:GOCACHE) {
        $localBuild = Join-Path $root '.tmp-gocache'
        if (Test-Path $localBuild) { $env:GOCACHE = $localBuild }
    }

    # Native stderr (notably "go: downloading ...") is treated as terminating
    # when $ErrorActionPreference is Stop. Run Go with Continue and inspect the
    # real exit code instead.
    function Invoke-GoBuild {
        param([string[]]$GoArgs)
        $old = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        & $go @GoArgs 2>&1 | ForEach-Object { Write-Host $_ }
        $code = $LASTEXITCODE
        $ErrorActionPreference = $old
        if ($code -ne 0) { throw "go build failed ($code): go $($GoArgs -join ' ')" }
    }

    if (-not $All) {
        Invoke-GoBuild -GoArgs @('build', '-trimpath', '-ldflags', $ldflags, '-o', 'reelkeep.exe', './cmd/reelkeep')
        $mb = [math]::Round((Get-Item 'reelkeep.exe').Length / 1MB, 2)
        Write-Host "built reelkeep.exe ($Version, $mb MB)" -ForegroundColor Green

        # Desktop shell (Wails v3 + WebView2, CGO disabled)
        Invoke-GoBuild -GoArgs @('build', '-trimpath', '-ldflags', "-H windowsgui $ldflags", '-o', 'reelkeep-desktop.exe', './desktop')
        $dmb = [math]::Round((Get-Item 'reelkeep-desktop.exe').Length / 1MB, 2)
        Write-Host "built reelkeep-desktop.exe ($Version, $dmb MB)" -ForegroundColor Green
        New-SourceZip
        return
    }

    $targets = @(
        @{ os = 'windows'; arch = 'amd64'; ext = '.exe' },
        @{ os = 'darwin';  arch = 'amd64'; ext = '' },
        @{ os = 'darwin';  arch = 'arm64'; ext = '' },
        @{ os = 'linux';   arch = 'amd64'; ext = '' },
        @{ os = 'linux';   arch = 'arm64'; ext = '' }
    )
    $outDir = Join-Path $root 'dist'
    if (-not (Test-Path $outDir)) { New-Item -ItemType Directory -Path $outDir | Out-Null }
    foreach ($t in $targets) {
        $name = "reelkeep-$Version-$($t.os)-$($t.arch)$($t.ext)"
        $env:GOOS = $t.os
        $env:GOARCH = $t.arch
        Write-Host "building $name ..." -ForegroundColor Cyan
        Invoke-GoBuild -GoArgs @('build', '-trimpath', '-ldflags', $ldflags, '-o', (Join-Path $outDir $name), './cmd/reelkeep')
    }

    # Desktop shell is Windows-only for now (WebView2)
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $deskName = "reelkeep-$Version-windows-amd64-desktop.exe"
    Write-Host "building $deskName ..." -ForegroundColor Cyan
    Invoke-GoBuild -GoArgs @('build', '-trimpath', '-ldflags', "-H windowsgui $ldflags", '-o', (Join-Path $outDir $deskName), './desktop')

    New-SourceZip
    Get-ChildItem $outDir -File | ForEach-Object {
        "{0}  {1:N1} MB" -f $_.Name, ($_.Length / 1MB)
    }
}
finally {
    Pop-Location
}
