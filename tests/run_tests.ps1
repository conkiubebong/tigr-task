# Runs every test of tigr-task from a clean checkout.
#   powershell -NoProfile -ExecutionPolicy Bypass -File tests\run_tests.ps1 [-Daomai PATH] [-NoLinux] [-NetPath DIR]
# Every pure test (no sockets) runs three ways: `daomai run` is skipped for the slow ones, a native Windows
# build, and a Linux x64 build executed in WSL. tests/test_driver.tg needs tigr-net (-NetPath, default
# ..\tigr-net) and picks its operating system layer with tests\select_windows or tests\select_linux.
# The Go golden vectors (tests/vectors/ops.txt, traces.txt) are checked in; regenerate them with
# tests\golden\regen.ps1 (needs Go 1.25+).
param([string]$Daomai = $(if ($env:DAOMAI) { $env:DAOMAI } else { 'daomai' }), [switch]$NoLinux, [string]$NetPath = '')
$ErrorActionPreference = 'Continue'
$root = Split-Path -Parent $PSScriptRoot
if ($NetPath -eq '') { $NetPath = Join-Path (Split-Path -Parent $root) 'tigr-net' }
$tmp = Join-Path ([IO.Path]::GetTempPath()) ('tigr-task-tests-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force $tmp | Out-Null
Set-Location $root
$fail = 0
$pure = @('test_wheel', 'smoke', 'test_golden', 'test_chan', 'test_ctx', 'test_sync', 'test_traces', 'example_readme', 'test_import')
$hasWsl = (-not $NoLinux) -and (Get-Command wsl -ErrorAction SilentlyContinue)
function ToWsl([string]$p) { $drive = $p.Substring(0, 1).ToLower(); '/mnt/' + $drive + $p.Substring(2).Replace('\', '/') }
foreach ($t in $pure) {
    if (-not (Test-Path "tests/$t.tg")) { continue }
    Write-Host "== $t (windows-x64)"
    & $Daomai build "tests/$t.tg" --path $root -o "$tmp\$t.exe"
    if ($LASTEXITCODE -ne 0) { $fail++ } else { & "$tmp\$t.exe"; if ($LASTEXITCODE -ne 0) { $fail++ } }
    if ($hasWsl) {
        Write-Host "== $t (linux-x64 in WSL)"
        & $Daomai build "tests/$t.tg" --target=linux --path $root -o "$tmp\${t}_linux"
        if ($LASTEXITCODE -ne 0) { $fail++ } else { wsl -- bash -c "cd '$(ToWsl $root)' && timeout 600 '$(ToWsl $tmp)/${t}_linux'"; if ($LASTEXITCODE -ne 0) { $fail++ } }
    }
}
if ((Test-Path "tests/test_driver.tg") -and (Test-Path $NetPath)) {
    Write-Host "== test_driver (windows-x64)"
    & $Daomai build tests/test_driver.tg --path $root --path $NetPath -o "$tmp\td.exe"
    if ($LASTEXITCODE -ne 0) { $fail++ } else { & "$tmp\td.exe"; if ($LASTEXITCODE -ne 0) { $fail++ } }
    if ($hasWsl) {
        Write-Host "== test_driver (linux-x64 in WSL)"
        & $Daomai build tests/test_driver.tg --target=linux --path "$root\tests\select_linux" --path $root --path $NetPath -o "$tmp\td_linux"
        if ($LASTEXITCODE -ne 0) { $fail++ } else { wsl -- bash -c "cd '$(ToWsl $root)' && timeout 600 '$(ToWsl $tmp)/td_linux'"; if ($LASTEXITCODE -ne 0) { $fail++ } }
    }
}
Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
if ($fail -gt 0) { Write-Host "FAILED: $fail"; exit 1 }
Write-Host 'ALL PASSED'
