# Web arayüzünü ve servisi derler: server/bin/local-ai-hub.exe
param([string]$Version = 'dev')
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
if (Test-Path "$root/web/package.json") {
    Push-Location "$root/web"
    try {
        if (-not (Test-Path node_modules)) { npm.cmd ci; if ($LASTEXITCODE) { throw 'npm ci başarısız' } }
        npm.cmd run build
        if ($LASTEXITCODE) { throw 'web derlenemedi' }
    } finally { Pop-Location }
}
Push-Location "$root/server"
try {
    # Açık anahtar yoksa program kendini güncellemez (ADR-0039).
    $key = if (Test-Path "$PSScriptRoot/update-key.txt") { (Get-Content "$PSScriptRoot/update-key.txt" -Raw).Trim() } else { '' }
    go build -trimpath -ldflags "-s -w -X main.version=$Version -X main.updateKey=$key" -o bin/local-ai-hub.exe ./cmd/hub
    if ($LASTEXITCODE) { throw 'servis derlenemedi' }
} finally { Pop-Location }
Write-Output "Hazır: $root\server\bin\local-ai-hub.exe ($Version)"
