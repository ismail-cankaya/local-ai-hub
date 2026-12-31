# Yayımlanacak dosyaları hazırlar ve imzalar (ADR-0039). GitHub'a kendisi bir şey göndermez; komutu yazar.
param([Parameter(Mandatory)][ValidatePattern('^\d+\.\d+\.\d+$')][string]$Version, [switch]$SkipApp)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
if (git -C $root status --porcelain) { throw 'Kaydedilmemiş değişiklik var; önce commit et.' }
if (-not (Select-String -Path "$root/mobile/pubspec.yaml" -Pattern "^version: $([regex]::Escape($Version))\+" -Quiet)) { throw "mobile/pubspec.yaml sürümü $Version değil" }
# Gizli anahtar deponun dışındadır. Kaybolursa sonraki sürüm bir kez elle kurulur; yedeğini al, kimseyle paylaşma.
$key = Join-Path $env:USERPROFILE '.local-ai-hub-release\update.key'
$publicFile = "$PSScriptRoot/update-key.txt"
$out = "$root/dist/$Version"
New-Item -ItemType Directory -Force $out | Out-Null
Push-Location "$root/server"
try {
    if (Test-Path $publicFile) { $public = go run ./cmd/release -key $key } else { $public = go run ./cmd/release -key $key -create }
    if ($LASTEXITCODE) { throw 'güncelleme anahtarı okunamadı' }
    if (-not (Test-Path $publicFile)) {
        [IO.File]::WriteAllText($publicFile, "$public`n")
        throw "Anahtar üretildi: $key. Açık anahtarı (scripts/update-key.txt) commit et, sonra bu betiği yeniden çalıştır."
    }
    if ((Get-Content $publicFile -Raw).Trim() -ne $public) { throw 'scripts/update-key.txt bu bilgisayardaki anahtara ait değil' }
} finally { Pop-Location }
& "$PSScriptRoot/build.ps1" -Version $Version
Copy-Item "$root/server/bin/local-ai-hub.exe" $out -Force
& "$PSScriptRoot/installer.ps1" -Version $Version -SkipBuild
if (-not $SkipApp) {
    Push-Location "$root/mobile"
    try {
        flutter build apk --release
        if ($LASTEXITCODE) { throw 'uygulama derlenemedi' }
    } finally { Pop-Location }
    Copy-Item "$root/mobile/build/app/outputs/flutter-apk/app-release.apk" "$out/local-ai-hub.apk" -Force
}
Push-Location "$root/server"
try {
    go run ./cmd/release -key $key -version $Version -dir $out
    if ($LASTEXITCODE) { throw 'imzalanamadı' }
} finally { Pop-Location }
Write-Output "Hazır: $out"
Write-Output "Yayımlamak için: gh release create v$Version (Get-ChildItem '$out').FullName --title $Version --notes ''"
