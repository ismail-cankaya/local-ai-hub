# Tek dosyalık kurulum programını hazırlar: dist/<sürüm>/local-ai-hub-setup.exe (ADR-0044).
param([string]$Version = 'dev', [switch]$SkipBuild)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
if (-not $SkipBuild) { & "$PSScriptRoot/build.ps1" -Version $Version }
$out = "$root/dist/$Version"
New-Item -ItemType Directory -Force $out | Out-Null
$payload = "$root/server/cmd/setup/payload"
Push-Location "$root/server"
try {
    go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$Version" -o "$payload/local-ai-hub-tray.exe" ./cmd/tray
    if ($LASTEXITCODE) { throw 'tepsi programı derlenemedi' }
    Copy-Item bin/local-ai-hub.exe $payload -Force
    go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$Version" -o "$out/local-ai-hub-setup.exe" ./cmd/setup
    if ($LASTEXITCODE) { throw 'kurulum programı derlenemedi' }
} finally {
    Remove-Item "$payload/*.exe" -ErrorAction SilentlyContinue
    Pop-Location
}
Write-Output "Hazır: $out\local-ai-hub-setup.exe"
