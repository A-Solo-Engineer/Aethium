# Dot-source this script before building or testing Aethium:
#   . .\scripts\dev-env.ps1
# Keeps Go's generated files inside the repository, which avoids relying on machine-wide cache locations and makes a fresh development setup reproducible.

$ProjectRoot = Split-Path -Parent $PSScriptRoot
$CacheRoot = Join-Path $ProjectRoot '.cache'

$env:GOCACHE = Join-Path $CacheRoot 'go-build'
$env:GOMODCACHE = Join-Path $CacheRoot 'go-mod'
$env:APPDATA = Join-Path $CacheRoot 'appdata'
$env:LOCALAPPDATA = Join-Path $CacheRoot 'localappdata'

New-Item -ItemType Directory -Force -Path $env:GOCACHE, $env:GOMODCACHE, $env:APPDATA, $env:LOCALAPPDATA | Out-Null

Write-Host "Aethium Go environment is ready."
Write-Host "  GOCACHE:    $env:GOCACHE"
Write-Host "  GOMODCACHE: $env:GOMODCACHE"
