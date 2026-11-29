# Fetch the latest yt-dlp.exe into dist\ for bundling with the Windows installer.
#
# Usage:
#   .\scripts\fetch-ytdlp.ps1
#   .\scripts\fetch-ytdlp.ps1 -Force
#   .\scripts\fetch-ytdlp.ps1 -OutDir D:\tmp
#
# The binary is verified against the release SHA2-256SUMS before being kept.
param(
    [string]$OutDir = '',
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
if (-not $OutDir) { $OutDir = Join-Path $root 'dist' }
New-Item -ItemType Directory -Force $OutDir | Out-Null
$dest = Join-Path $OutDir 'yt-dlp.exe'
if ((Test-Path $dest) -and -not $Force) {
    Write-Host "yt-dlp.exe already present: $dest" -ForegroundColor Green
    exit 0
}

$headers = @{ 'User-Agent' = 'Reelkeep/build' }
$rel = Invoke-RestMethod -Uri 'https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest' -Headers $headers -TimeoutSec 60
$asset = $rel.assets | Where-Object { $_.name -eq 'yt-dlp.exe' } | Select-Object -First 1
if (-not $asset) { throw 'latest release has no yt-dlp.exe asset' }

$want = ''
if ($asset.digest -and $asset.digest -like 'sha256:*') {
    $want = $asset.digest.Substring(7)
}
if (-not $want) {
    $sums = $rel.assets | Where-Object { $_.name -eq 'SHA2-256SUMS' } | Select-Object -First 1
    if ($sums) {
        $txt = (Invoke-WebRequest -Uri $sums.browser_download_url -UseBasicParsing -TimeoutSec 60).Content
        $line = ($txt -split "`n") | Where-Object { $_ -match '\byt-dlp\.exe$' } | Select-Object -First 1
        if ($line) { $want = ($line -split '\s+')[0] }
    }
}
if (-not $want) { throw 'release has no checksum for yt-dlp.exe; refusing to bundle' }

$tmp = "$dest.download"
Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $tmp -UseBasicParsing -TimeoutSec 900
$got = (Get-FileHash $tmp -Algorithm SHA256).Hash.ToLower()
if ($got -ne $want.ToLower()) {
    Remove-Item $tmp -Force -ErrorAction SilentlyContinue
    throw "sha256 mismatch: got $got, want $want"
}
Move-Item -Force $tmp $dest
Write-Host "bundled yt-dlp $($rel.tag_name) -> $dest" -ForegroundColor Green
