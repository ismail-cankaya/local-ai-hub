# Bütün otomatik testler: servis ve web aynı anda koşar.
$root = Split-Path $PSScriptRoot
$jobs = @(
    Start-Job -Name server -ArgumentList "$root/server" -ScriptBlock {
        param($dir) Set-Location $dir
        $bad = gofmt -l .; if ($bad) { "gofmt: $bad"; 'EXIT=1'; return }
        go vet ./...; if ($LASTEXITCODE) { 'EXIT=1'; return }
        go test ./...; "EXIT=$LASTEXITCODE"
    }
)
if (Test-Path "$root/web/package.json") {
    $jobs += Start-Job -Name web -ArgumentList "$root/web" -ScriptBlock {
        param($dir) Set-Location $dir
        npm.cmd run check; "EXIT=$LASTEXITCODE"
    }
}
$failed = $false
foreach ($job in $jobs) {
    $out = @(Receive-Job $job -Wait -ErrorAction SilentlyContinue)
    "== $($job.Name)"; $out
    if ($out[-1] -ne 'EXIT=0') { $failed = $true }
}
$jobs | Remove-Job
if ($failed) { 'SONUÇ: başarısız'; exit 1 }
'SONUÇ: hepsi geçti'
