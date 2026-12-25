#requires -Version 7
<#
.SYNOPSIS
    Mengukur cold start MyFlow: waktu dari proses mulai sampai log `app.ready`
    (OnDomReady, jendela & aset frontend siap) ditulis.

.DESCRIPTION
    Menjalankan build/bin/myflow.exe beberapa kali dengan root data sementara
    (MYFLOW_DATA_DIR), membaca atribut `since_start_ms` dari baris log
    `{"msg":"app.ready",...}` di logs/myflow.log, lalu melaporkan median/rata-rata.
    Target PRD §15.1/AC-015: cold start <= 5000 ms di perangkat referensi
    (lihat docs/performance.md).

.PARAMETER Exe
    Path executable (default build/bin/myflow.exe).

.PARAMETER Runs
    Jumlah pengukuran (default 3).

.PARAMETER TimeoutSeconds
    Batas tunggu per run (default 20 detik).

.PARAMETER TargetMs
    Ambang target (default 5000 ms). Exit 1 bila median melebihi target.
#>
param(
    [string]$Exe = '',
    [int]$Runs = 3,
    [int]$TimeoutSeconds = 20,
    [double]$TargetMs = 5000
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not $Exe) {
    $Exe = Join-Path $root 'build\bin\myflow.exe'
}
if (-not (Test-Path $Exe)) {
    Write-Host "Executable tidak ditemukan: $Exe — jalankan wails build terlebih dahulu." -ForegroundColor Red
    exit 1
}
if ($Runs -lt 1) { $Runs = 1 }

# Membaca file log yang sedang dibuka penulis (Go) dengan share ReadWrite/Delete.
function Read-SharedText([string]$Path) {
    $share = [System.IO.FileShare]::ReadWrite -bor [System.IO.FileShare]::Delete
    $fs = [System.IO.FileStream]::new($Path, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, $share)
    try {
        $reader = [System.IO.StreamReader]::new($fs)
        try { return $reader.ReadToEnd() } finally { $reader.Dispose() }
    }
    finally { $fs.Dispose() }
}

$results = @()
for ($i = 1; $i -le $Runs; $i++) {
    $dataRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("myflow-startup-" + [guid]::NewGuid().ToString('N'))
    $previous = $env:MYFLOW_DATA_DIR
    $env:MYFLOW_DATA_DIR = $dataRoot
    try {
        $proc = Start-Process -FilePath $Exe -PassThru
    }
    finally {
        if ($null -eq $previous) {
            Remove-Item Env:MYFLOW_DATA_DIR -ErrorAction SilentlyContinue
        }
        else {
            $env:MYFLOW_DATA_DIR = $previous
        }
    }

    $logPath = Join-Path $dataRoot 'logs\myflow.log'
    $readyLine = $null
    $deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
    try {
        while ([DateTime]::UtcNow -lt $deadline) {
            if ($proc.HasExited) { break }
            if (Test-Path $logPath) {
                try {
                    $content = Read-SharedText $logPath
                    foreach ($line in ($content -split "`n")) {
                        if ($line -match '"msg":"app\.ready"') {
                            $readyLine = $line.Trim()
                            break
                        }
                    }
                }
                catch {
                    # File masih dikunci sesaat — coba lagi pada iterasi berikutnya.
                }
                if ($readyLine) { break }
            }
            Start-Sleep -Milliseconds 20
        }
    }
    finally {
        if (-not $proc.HasExited) {
            Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
            try { $proc.WaitForExit(3000) | Out-Null } catch { }
        }
        # Beri waktu Windows melepas named mutex & handle file sebelum run berikutnya.
        Start-Sleep -Milliseconds 200
    }

    if (-not $readyLine) {
        Write-Host ("Run {0}: GAGAL — log app.ready tidak muncul dalam {1} dtk" -f $i, $TimeoutSeconds) -ForegroundColor Red
        $results += $null
    }
    else {
        $obj = $readyLine | ConvertFrom-Json
        $ms = [double]$obj.since_start_ms
        $results += $ms
        Write-Host ("Run {0}: app.ready since_start_ms = {1:F0} ms ({2})" -f $i, $ms, $obj.time)
    }
    Remove-Item -Recurse -Force $dataRoot -ErrorAction SilentlyContinue
}

$values = @($results | Where-Object { $null -ne $_ })
if ($values.Count -ne $Runs) {
    Write-Host ("STARTUP BENCHMARK GAGAL: hanya {0}/{1} run berhasil" -f $values.Count, $Runs) -ForegroundColor Red
    exit 1
}
$sorted = @($values | Sort-Object)
$median = $sorted[[int][Math]::Floor($sorted.Count / 2)]
$avg = ($values | Measure-Object -Average).Average
$max = ($values | Measure-Object -Maximum).Maximum
Write-Host ("Cold start: runs={0} median={1:F0} ms avg={2:F0} ms max={3:F0} ms (target <= {4:F0} ms)" -f $Runs, $median, $avg, $max, $TargetMs)
if ($median -gt $TargetMs) {
    Write-Host 'STARTUP BENCHMARK GAGAL: median melebihi target' -ForegroundColor Red
    exit 1
}
Write-Host 'STARTUP BENCHMARK LULUS' -ForegroundColor Green
exit 0
