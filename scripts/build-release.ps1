#requires -Version 7
<#
.SYNOPSIS
    Build rilis MyFlow: exe production + installer NSIS + checksum SHA-256
    (+ opsional code signing bila env SIGN_CERT diset).

.DESCRIPTION
    Langkah:
      1. wails build -platform windows/amd64 -clean -nsis dengan ldflags versi
         (myflow/internal/version.Version/Commit/BuildDate).
      2. Bila SIGN_CERT (path PFX) + SIGN_CERT_PASSWORD tersedia: tanda tangani
         exe dengan signtool, package ulang installer (makensis) agar memuat exe
         bertanda tangan, lalu tanda tangani installer.
      3. Tulis build/bin/SHA256SUMS.txt.

    Versi diambil dari -Version, env RELEASE_VERSION, tag git terakhir, atau
    default 1.0.0. Sertifikat TIDAK disertakan di repo; lihat docs/release.md.

.PARAMETER Version
    Versi semver tanpa awalan 'v' (mis. 1.0.0).

.PARAMETER SkipInstaller
    Hanya build exe (tanpa installer NSIS).

.PARAMETER RequireInstaller
    Gagalkan build bila installer NSIS tidak terbentuk (default: gagal bila
    -nsis dipakai dan makensis tersedia; lihat pesan peringatan).
#>
param(
    [string]$Version = '',
    [switch]$SkipInstaller
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$extraPaths = @(
    (Join-Path $env:USERPROFILE 'go\bin'),
    'C:\msys64\ucrt64\bin'
) | Where-Object { Test-Path $_ }
if ($extraPaths.Count -gt 0) {
    $env:Path = ($extraPaths -join ';') + ';' + $env:Path
}

function Fail([string]$Message) {
    Write-Host "GAGAL: $Message" -ForegroundColor Red
    exit 1
}

if (-not $Version) {
    $Version = $env:RELEASE_VERSION
}
if (-not $Version) {
    try {
        $tag = (& git describe --tags --abbrev=0 2>$null | Out-String).Trim()
        if ($tag -match '^v?\d+\.\d+\.\d+') { $Version = $tag }
    }
    catch { }
}
if (-not $Version) { $Version = '1.0.0' }
$Version = $Version.Trim().TrimStart('v')
if ($Version -notmatch '^\d+\.\d+\.\d+([-.][0-9A-Za-z.-]+)?$') {
    Fail "Versi tidak valid: '$Version' (gunakan semver, mis. 1.0.0)"
}

$commit = 'unknown'
try {
    $c = (& git rev-parse --short HEAD 2>$null | Out-String).Trim()
    if ($c -match '^[0-9a-f]{4,40}$') { $commit = $c }
}
catch { }
$buildDate = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')
$ldflags = "-X myflow/internal/version.Version=$Version -X myflow/internal/version.Commit=$commit -X myflow/internal/version.BuildDate=$buildDate"

Write-Host "== Build MyFlow v$Version (commit $commit, $buildDate) ==" -ForegroundColor Cyan
Write-Host "ldflags: $ldflags"

$wailsArgs = @('build', '-platform', 'windows/amd64', '-clean', '-ldflags', $ldflags)
if (-not $SkipInstaller) {
    $wailsArgs += '-nsis'
}
& wails @wailsArgs
if ($LASTEXITCODE -ne 0) { Fail "wails build gagal (exit $LASTEXITCODE)" }

$binDir = Join-Path $root 'build\bin'
$exeName = 'myflow.exe'
$exePath = Join-Path $binDir $exeName
if (-not (Test-Path $exePath)) { Fail "build/bin/myflow.exe tidak terbentuk" }

# --- Optional code signing (SIGN_CERT tidak pernah disimpan di repo) ---
$signCert = $env:SIGN_CERT
if ($signCert) {
    if (-not (Test-Path $signCert)) { Fail "SIGN_CERT tidak ditemukan: $signCert" }
    Write-Host '== Code signing (SIGN_CERT) ==' -ForegroundColor Cyan
    $signtool = $null
    $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($cmd) { $signtool = $cmd.Source }
    if (-not $signtool) {
        $kits = 'C:\Program Files (x86)\Windows Kits\10\bin'
        if (Test-Path $kits) {
            $signtool = Get-ChildItem -Path $kits -Recurse -Filter 'signtool.exe' -ErrorAction SilentlyContinue |
                Where-Object { $_.FullName -match '\\x64\\signtool\.exe$' } |
                Sort-Object FullName -Descending | Select-Object -First 1 -ExpandProperty FullName
        }
    }
    if (-not $signtool) { Fail 'signtool.exe tidak ditemukan (pasang Windows SDK Signing Tools) — signing diminta lewat SIGN_CERT' }

    $timestampUrl = if ($env:SIGN_TIMESTAMP_URL) { $env:SIGN_TIMESTAMP_URL } else { 'http://timestamp.digicert.com' }
    $signArgsBase = @('sign', '/fd', 'SHA256', '/tr', $timestampUrl, '/td', 'SHA256', '/f', (Resolve-Path $signCert).Path)
    if ($env:SIGN_CERT_PASSWORD) { $signArgsBase += @('/p', $env:SIGN_CERT_PASSWORD) }

    $signExeArgs = $signArgsBase + @($exePath)
    & $signtool @signExeArgs
    if ($LASTEXITCODE -ne 0) { Fail "signtool gagal menandatangani $exeName" }

    if (-not $SkipInstaller) {
        # Package ulang installer dengan exe yang sudah ditandatangani.
        $installerDir = Join-Path $root 'build\windows\installer'
        Push-Location $installerDir
        try {
            & makensis '-DARG_WAILS_AMD64_BINARY=..\..\bin\myflow.exe' 'project.nsi'
            if ($LASTEXITCODE -ne 0) { Fail "makensis gagal mem-build ulang installer (exit $LASTEXITCODE)" }
        }
        finally {
            Pop-Location
        }
    }
}

# --- Cari installer & checksum ---
$installerPath = $null
if (-not $SkipInstaller) {
    $installerPath = Get-ChildItem -Path $binDir -File -Filter '*-installer.exe' -ErrorAction SilentlyContinue |
        Sort-Object LastWriteTime -Descending | Select-Object -First 1 -ExpandProperty FullName
    if (-not $installerPath) {
        Fail 'Installer NSIS tidak terbentuk — pastikan makensis (NSIS) terpasang di PATH (lihat docs/release.md)'
    }
    if ($signCert -and $installerPath) {
        Write-Host '== Code signing installer ==' -ForegroundColor Cyan
        $signInstallerArgs = $signArgsBase + @($installerPath)
        & $signtool @signInstallerArgs
        if ($LASTEXITCODE -ne 0) { Fail 'signtool gagal menandatangani installer' }
    }
}

$files = @($exePath)
if ($installerPath) { $files += $installerPath }
$checksumPath = Join-Path $binDir 'SHA256SUMS.txt'
$lines = foreach ($f in $files) {
    $hash = (Get-FileHash -Algorithm SHA256 -Path $f).Hash.ToLowerInvariant()
    "{0}  {1}" -f $hash, (Split-Path -Leaf $f)
}
Set-Content -Path $checksumPath -Value $lines -Encoding ascii

Write-Host ''
Write-Host '== Artefak rilis ==' -ForegroundColor Cyan
Get-ChildItem -Path $binDir -File | Where-Object { $_.Name -in @($exeName, 'SHA256SUMS.txt') -or $_.Name -like '*-installer.exe' } |
    ForEach-Object { Write-Host ("  {0}  ({1:N1} MB)" -f $_.FullName, ($_.Length / 1MB)) }
Write-Host ''
Write-Host 'RELEASE BUILD LULUS' -ForegroundColor Green
exit 0
