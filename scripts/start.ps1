# Asistanı başlatır ve tarayıcıda açar. Durdurmak için bu pencereyi kapat.
$url = 'http://127.0.0.1:7410'
$exe = Join-Path (Split-Path $PSScriptRoot) 'server\bin\local-ai-hub.exe'
$Host.UI.RawUI.WindowTitle = 'Yerel asistan (kapatınca durur)'
function Test-Ready { try { $null = Invoke-WebRequest "$url/api/v1/health" -UseBasicParsing -TimeoutSec 8; $true } catch { $false } }
if (Test-Ready) { Start-Process $url; exit }
if (-not (Test-Path $exe)) { Write-Host 'Önce scripts\build.ps1 çalıştır.'; Read-Host 'Kapatmak için Enter'; exit 1 }
$null = Start-Job -ArgumentList $url -ScriptBlock {
    param($url)
    for ($i = 0; $i -lt 30; $i++) {
        try { $null = Invoke-WebRequest "$url/api/v1/health" -UseBasicParsing -TimeoutSec 8; Start-Process $url; break } catch { Start-Sleep 1 }
    }
}
& $exe
