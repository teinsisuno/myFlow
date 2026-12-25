#requires -Version 7
<#
.SYNOPSIS
    Security gate MyFlow (sesi 19): menjalankan security test suite Go + Vitest
    dan memindai artefak build (myflow.exe, installer, frontend/dist) terhadap
    pola rahasia, sandbox longgar, dan isi terlarang.

.DESCRIPTION
    Dipanggil setelah `scripts/verify.ps1` (atau `wails build` + `npm run build`)
    agar artefak build tersedia untuk dipindai. Exit code != 0 bila ada temuan.

.PARAMETER SkipTests
    Lewati eksekusi test suite (hanya pindai artefak).

.PARAMETER SkipBinaryScan
    Lewati pemindaian artefak build (hanya jalankan test suite).
#>
param(
    [switch]$SkipTests,
    [switch]$SkipBinaryScan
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

$script:failures = [System.Collections.Generic.List[string]]::new()
function Fail([string]$Message) {
    $script:failures.Add($Message)
    Write-Host "  GAGAL: $Message" -ForegroundColor Red
}
function Ok([string]$Message) {
    Write-Host "  OK: $Message" -ForegroundColor DarkGreen
}

# ---------------------------------------------------------------------------
# 1. Security test suite
# ---------------------------------------------------------------------------
if (-not $SkipTests) {
    Write-Host '== 1. Go security test suite ==' -ForegroundColor Cyan
    $packages = @(
        './internal/security/...',
        './internal/agent/native',
        './internal/gitx',
        './internal/ai/permissions',
        './internal/mcp',
        './internal/localapi',
        './internal/auth',
        './internal/projects',
        './internal/backup',
        './internal/exportx',
        './internal/ai/context',
        './internal/uiux',
        './internal/design'
    )
    & go test -count=1 @packages
    if ($LASTEXITCODE -ne 0) { Fail 'go test paket keamanan gagal' } else { Ok 'go test paket keamanan lulus' }

    & go test -count=1 -run '^TestSecurity' .
    if ($LASTEXITCODE -ne 0) { Fail 'go test root TestSecurity gagal' } else { Ok 'go test root TestSecurity lulus' }

    if (Test-Path (Join-Path $root 'frontend\node_modules')) {
        Push-Location (Join-Path $root 'frontend')
        try {
            & npm run test:unit -- --run src/lib/security.spec.ts
            if ($LASTEXITCODE -ne 0) { Fail 'Vitest security spec gagal' } else { Ok 'Vitest security spec lulus' }
        }
        finally {
            Pop-Location
        }
    }
    else {
        Fail 'frontend/node_modules tidak ada — jalankan npm ci di folder frontend'
    }
}
else {
    Write-Host '== 1. Go security test suite (dilewati) ==' -ForegroundColor Yellow
}

# ---------------------------------------------------------------------------
# 2. Secret & sandbox pattern scan of build artifacts
# ---------------------------------------------------------------------------
if (-not $SkipBinaryScan) {
    Write-Host '== 2. Pemindaian artefak build ==' -ForegroundColor Cyan

    $secretPatterns = [ordered]@{
        'Private key block'        = '-----BEGIN (RSA |EC |DSA |OPENSSH |ENCRYPTED )?PRIVATE KEY-----'
        'OpenAI-style API key'     = '(?<![A-Za-z0-9])sk-[A-Za-z0-9_-]{20,}'
        'AWS access key'           = 'AKIA[0-9A-Z]{16}'
        'Google API key'           = 'AIza[0-9A-Za-z_-]{35}'
        'GitHub token'             = 'gh[pousr]_[A-Za-z0-9]{20,}'
        'Slack token'              = 'xox[baprs]-[A-Za-z0-9-]{10,}'
        # Token asli = prefix + base64url(32 byte acak) = tepat 43 karakter.
        'MCP token literal'        = 'mfmcp_[A-Za-z0-9_-]{43}(?![A-Za-z0-9_-])'
        'Local API token literal'  = 'mflapi_[A-Za-z0-9_-]{43}(?![A-Za-z0-9_-])'
        'Test fixture credential'  = 'rahasia-kuat-123|sk-app-rahasia|jangan-bocor|RahasiaSekali|sk-leak-test'
        'JWT-like bearer literal'  = 'Bearer [A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{10,}'
    }
    $compiled = @{}
    foreach ($key in $secretPatterns.Keys) {
        $compiled[$key] = [System.Text.RegularExpressions.Regex]::new(
            $secretPatterns[$key],
            [System.Text.RegularExpressions.RegexOptions]::Compiled
        )
    }

    $artifacts = @()
    $binDir = Join-Path $root 'build\bin'
    if (Test-Path $binDir) {
        $artifacts += Get-ChildItem -Path $binDir -File -Filter '*.exe' -ErrorAction SilentlyContinue
    }
    $distDir = Join-Path $root 'frontend\dist'
    if (Test-Path $distDir) {
        $artifacts += Get-ChildItem -Path $distDir -File -Recurse -ErrorAction SilentlyContinue
    }

    if (-not (Test-Path (Join-Path $binDir 'myflow.exe'))) {
        Fail 'build/bin/myflow.exe tidak ditemukan — jalankan wails build terlebih dahulu'
    }
    if (-not (Test-Path $distDir)) {
        Fail 'frontend/dist tidak ditemukan — jalankan npm run build terlebih dahulu'
    }
    $artifactPaths = @($artifacts | Where-Object { $_.Length -gt 0 } | ForEach-Object { $_.FullName })
    if ($artifactPaths.Count -eq 0) {
        Fail 'tidak ada artefak build untuk dipindai'
    }
    else {
        Write-Host "  Memindai $($artifactPaths.Count) file artefak..."
        $hits = 0
        foreach ($path in $artifactPaths) {
            $bytes = [System.IO.File]::ReadAllBytes($path)
            $text = [System.Text.Encoding]::Latin1.GetString($bytes)
            foreach ($key in $compiled.Keys) {
                $m = $compiled[$key].Match($text)
                if ($m.Success) {
                    $rel = [System.IO.Path]::GetRelativePath($root, $path)
                    Fail "pola rahasia '$key' ditemukan di $rel"
                    $hits++
                }
            }
        }
        if ($hits -eq 0) { Ok 'tidak ada pola rahasia ditemukan di artefak build' }
    }

    $binary = Join-Path $binDir 'myflow.exe'
    if (Test-Path $binary) {
        $binText = [System.Text.Encoding]::Latin1.GetString([System.IO.File]::ReadAllBytes($binary))
        $binCspOK = $true
        if ($binText -match 'allow-same-origin') {
            Fail 'myflow.exe memuat allow-same-origin (sandbox kanvas longgar)'
            $binCspOK = $false
        }
        foreach ($needle in @("default-src 'none'", "connect-src 'none'", "frame-src 'none'", "object-src 'none'")) {
            if ($binText -notmatch [regex]::Escape($needle)) {
                Fail "myflow.exe tidak memuat CSP ketat yang diharapkan: $needle"
                $binCspOK = $false
            }
        }
        if ($binCspOK) { Ok 'CSP ketat & tanpa allow-same-origin terverifikasi di myflow.exe' }
    }

    if (Test-Path $distDir) {
        $allDist = (Get-ChildItem -Path $distDir -File -Recurse | ForEach-Object {
            [System.Text.Encoding]::Latin1.GetString([System.IO.File]::ReadAllBytes($_.FullName))
        }) -join "`n"
        $distOK = $true
        if ($allDist -match 'allow-same-origin') {
            Fail 'frontend/dist memuat allow-same-origin'
            $distOK = $false
        }
        if ($allDist -notmatch 'allow-scripts') {
            Fail 'frontend/dist tidak memuat sandbox allow-scripts (SandboxFrame)'
            $distOK = $false
        }
        if ($distOK) { Ok 'bundle frontend memakai sandbox="allow-scripts" tanpa allow-same-origin' }
    }

    # Tidak ada file credential yang ter-track git.
    Write-Host '  Memeriksa file credential ter-track git...'
    $tracked = & git ls-files
    if ($LASTEXITCODE -eq 0) {
        $sensitive = @($tracked | Where-Object {
            ($_ -match '(?i)(^|/)\.env(\.|$)|\.(pem|key|p12|pfx|jks)$|(^|/)id_(rsa|ed25519)$|credentials\.json$|session\.bin$') -and
            ($_ -notmatch '(?i)\.env\.example$')
        })
        if ($sensitive.Count -gt 0) {
            foreach ($f in $sensitive) { Fail "file sensitif ter-track git: $f" }
        }
        else {
            Ok 'tidak ada file credential ter-track git'
        }
    }
    else {
        Write-Host '  (bukan repo git / git tidak tersedia — pemeriksaan tracked file dilewati)' -ForegroundColor Yellow
    }
}
else {
    Write-Host '== 2. Pemindaian artefak build (dilewati) ==' -ForegroundColor Yellow
}

# ---------------------------------------------------------------------------
# Ringkasan
# ---------------------------------------------------------------------------
Write-Host ''
if ($script:failures.Count -gt 0) {
    Write-Host "SECURITY CHECK GAGAL ($($script:failures.Count) temuan):" -ForegroundColor Red
    foreach ($f in $script:failures) { Write-Host "  - $f" -ForegroundColor Red }
    exit 1
}
Write-Host 'SECURITY CHECK LULUS' -ForegroundColor Green
exit 0
