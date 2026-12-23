#requires -Version 7
<#
.SYNOPSIS
    Verifikasi lengkap MyFlow: gofmt, go vet, go test, Vitest, build frontend, wails build.

.DESCRIPTION
    Menambahkan folder toolchain lokal (Go bin, MSYS2 ucrt64 untuk C compiler) ke PATH
    bila tersedia, lalu menjalankan seluruh gerbang kualitas secara berurutan.

.PARAMETER SkipBuild
    Lewati tahap build frontend + wails build (hanya quality gates Go & FE test).
#>
param(
    [switch]$SkipBuild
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

function Invoke-Step {
    param([string]$Name, [scriptblock]$Action)
    Write-Host "== $Name ==" -ForegroundColor Cyan
    & $Action
    if ($LASTEXITCODE -ne 0) {
        Write-Host "GAGAL: $Name (exit $LASTEXITCODE)" -ForegroundColor Red
        exit $LASTEXITCODE
    }
}

Invoke-Step 'gofmt' {
    $unformatted = gofmt -l .
    if ($unformatted) {
        Write-Host "File belum diformat (jalankan gofmt -w .):" -ForegroundColor Red
        $unformatted | ForEach-Object { Write-Host "  $_" }
        $global:LASTEXITCODE = 1
    }
    else {
        $global:LASTEXITCODE = 0
    }
}

# Frontend dibangun lebih dulu karena main.go meng-embed frontend/dist.
Push-Location frontend
try {
    if (-not (Test-Path node_modules)) {
        Invoke-Step 'npm ci' { npm ci }
    }
    Invoke-Step 'vitest' { npm run test:unit -- --run }
    Invoke-Step 'npm run build' { npm run build }
}
finally {
    Pop-Location
}

Invoke-Step 'go vet' { go vet ./... }
Invoke-Step 'go test' { go test ./... }

if (-not $SkipBuild) {
    Invoke-Step 'wails build' { wails build }
}

Write-Host 'SEMUA VERIFIKASI LULUS' -ForegroundColor Green
