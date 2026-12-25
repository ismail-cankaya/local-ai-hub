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
    go build -trimpath -ldflags "-s -w -X main.version=$Version" -o bin/local-ai-hub.exe ./cmd/hub
    if ($LASTEXITCODE) { throw 'servis derlenemedi' }
} finally { Pop-Location }
Write-Output "Hazır: $root\server\bin\local-ai-hub.exe ($Version)"
