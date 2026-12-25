# Performa MyFlow — Target, Metode & Hasil Ukur

Dokumen ini mencatat target performa PRD §15.1 / AC-015 dan hasil pengukuran nyata di perangkat referensi (sesi 19).

## 1. Perangkat Referensi

| Komponen | Nilai |
|---|---|
| CPU | Intel Core i5-4590 @ 3.30 GHz — 4 core / 4 thread |
| RAM | 16 GB (15,9 GB terpakai OS) |
| Storage | SSD 240 GB (V-GEN03AS18EU240GB); sistem & data MyFlow di SSD |
| OS | Windows 10 Pro x64 (10.0.19045) |
| WebView2 Runtime | 159.0.4402.78 |
| Toolchain | Go 1.27.1, Node 24.21.0, Wails v2.17.4, Git 2.55.0 |
| Build | `scripts/build-release.ps1 -Version 1.0.0` (`-platform windows/amd64 -clean -nsis -ldflags ...`), mode production (frontend `vite build`, `vue-tsc`) |

PRD mendefinisikan perangkat referensi sebagai Windows 10/11 x64, 4 core, RAM 8 GB, SSD — mesin di atas setara/lebih tinggi pada RAM (16 GB).

## 2. Ringkasan Target vs Hasil

| Metrik | Target (PRD §15.1 / AC-015) | Hasil terukur | Status |
|---|---|---|---|
| Cold start (proses → `app.ready`) | ≤ 5000 ms | **median 571–656 ms** (build rilis; run terburuk 1892 ms saat profil WebView2 benar-benar dingin) | LULUS |
| Navigasi halaman internal | ≤ 300 ms | **router 0,6–1,5 ms; klik → konten tampil 24–103 ms** (6 route) | LULUS |
| Context Compiler (fixture 500 node) | ≤ 1 detik | **19,0–21,8 ms** (3 run; benchmark 17,6 ms/op) | LULUS |
| Klik INSPECT node kanvas | ≤ 100 ms | **median 29,5 ms** (5 klik: 27,8–58,5 ms) | LULUS |
| Log non-blocking | Buffer + writer goroutine | Async writer (buffer 2048, drop + ringkasan saat penuh); 100 write ke sink lambat (20 ms/write) selesai < 100 ms; Close men-flush seluruh 200 entri | LULUS |

## 3. Metode Pengukuran

### 3.1 Cold start — `scripts/measure-startup.ps1`

- `main.go` mencatat `processStartedAt` saat proses mulai; `App.domReady` (callback `OnDomReady` Wails, setelah aset frontend siap & DOM terbentuk) menulis log `{"msg":"app.ready","since_start_ms":...}`.
- Script menjalankan `build/bin/myflow.exe` dengan `MYFLOW_DATA_DIR` sementara (root data bersih) 3 kali, membaca baris `app.ready` (berbagi file `ReadWrite/Delete`), lalu melaporkan median/avg/max. Target default 5000 ms (exit 1 bila median melebihi).
- Hasil (2026-12-26, build rilis `1.0.0`):
  - commit `9cdc500` (build awal sesi 19): `571, 608, 560 ms` → median **571 ms**, avg 580 ms, max 608 ms.
  - commit `54fc4c8` (artefak final): `1892, 656, 612 ms` → median **656 ms**, max 1892 ms (run pertama memuat inisialisasi WebView2/profil yang lebih dingin; dua run berikut 612–656 ms). Semua jauh di bawah target 5000 ms.

```text
Run 1: app.ready since_start_ms = 1892 ms (final build)
Run 2: app.ready since_start_ms = 656 ms
Run 3: app.ready since_start_ms = 612 ms
Cold start: runs=3 median=656 ms avg=1053 ms max=1892 ms (target <= 5000 ms)
STARTUP BENCHMARK LULUS
```

- Catatan: log `myflow started` juga memuat `init_ms` (≈107–159 ms untuk config→logging→DB→migrasi→service init). Run pertama setelah instalasi bersih (profil WebView2 baru) terukur 1181 ms pada smoke test installer — tetap jauh di bawah target. Script memformat angka tanpa pemisah ribuan (`F0`) agar tidak ambigu di locale Indonesia. Perintah: `pwsh -File scripts/measure-startup.ps1 -Runs 3`.

### 3.2 Navigasi halaman internal — E2E `frontend/e2e/performance.spec.ts`

- Instrumentasi ringan `frontend/src/lib/perf.ts` dipasang di router (`installNavigationTiming` sebelum auth guard): `beforeEach` mencatat `performance.now()`, `afterEach` menyimpan `{from,to,durationMs}` ke `window.__myflowNavTimings` saat dev/test atau `window.__myflowPerfEnabled=true`. Di build rilis tidak menyimpan apa pun.
- E2E menjalankan Vite dev server + Chromium Playwright dengan Wails bindings di-mock (`installWailsMock`). Klik link sidebar diukur dalam halaman: `performance.now()` sebelum klik → heading halaman baru tampil (`waitForFunction` polling `raf`).
- Hasil (6 route, 1 run):

| Route | Router (instrumentasi) | Klik → heading tampil |
|---|---|---|
| The Idea | 0,9 ms | 60,5 ms |
| Diskusi Arsitektur | 0,7 ms | 40,7 ms |
| Design System | 1,2 ms | 102,7 ms |
| Desain UI/UX | 1,5 ms | 29,9 ms |
| Integrasi Backend | 0,7 ms | 24,0 ms |
| Dashboard | 0,6 ms | 24,6 ms |

- Kedua angka diuji `≤ 300 ms`. Waktu render dev-server (React-like lazy chunk Vue + Vite transform) adalah skenario lebih berat daripada build rilis (aset lokal ter-embed); hasil tetap di bawah target. Perintah: `npm --prefix frontend run test:e2e -- e2e/performance.spec.ts`.

### 3.3 Context Compiler 500 node — `internal/ai/context/performance_test.go`

- Fixture `seedPerformanceProject`: proyek dengan 5 halaman × 100 node = **500 `ui_nodes`**, 20 requirement approved, 20 design token, 5 endpoint + 5 binding. `Compile` dengan halaman+node terpilih (`MaxTokens: 16000`), setelah 1 warm-up.
- Test `TestContextCompile500NodesPerformance` (assert tercepat ≤ 1 dtk):

```text
compile 500 node run 1: 19.5142ms (packs=1)
compile 500 node run 2: 18.9995ms (packs=1)
compile 500 node run 3: 21.796ms (packs=1)
```

- Benchmark: `go test ./internal/ai/context/ -run '^$' -bench BenchmarkContextCompile500Nodes -benchtime 5x` → `BenchmarkContextCompile500Nodes-4  17599120 ns/op` (≈17,6 ms/op).

### 3.4 Klik INSPECT kanvas — E2E `performance.spec.ts`

- Halaman dengan tiga tombol `data-myflow-id`, mode INSPECT aktif. Untuk setiap klik: timer `performance.now()` di parent diset sebelum `el.click()` di dalam iframe; `waitForFunction` (`raf`) menunggu `[data-panel-content="inspect"] [data-inspector-field="nodeKey"]` menampilkan node yang benar; selisih dibaca di parent. 5 klik bergantian A/B/C.
- Hasil: `58.5, 32.3, 27.8, 28.5, 29.5 ms` → **median 29,5 ms**, semua ≤ 100 ms.

### 3.5 Log & event non-blocking (`internal/logging`)

- `logging.New` menyalurkan JSON slog (setelah redaksi) ke `asyncWriter`: salinan buffer diantrekan ke channel (default 2048 entri) yang ditulis goroutine penulis; bila penuh, entri dibuang dan dihitung, lalu diringkas saat `Close`. `Close` men-flush seluruh antrean sebelum menutup file rotasi.
- Test `TestNewLoggerAsyncFlushesAllEntriesOnClose` (200 entri ter-flush utuh) dan `TestAsyncWriterNonBlockingDropsWhenFull` (100 `Write` ke sink 20 ms/baris selesai < 100 ms; sink menulis ≤ 10 baris; `dropped > 0`).
- Event Wails (`emitEvent`) hanya dipanggil saat context event bus tersedia; emitter dipasang guarded (`runtime.EventsEmit` tidak pernah dipanggil tanpa event bus, termasuk saat test).

## 4. Optimasi & Perubahan Terkait

- **Backup scheduler**: `VACUUM INTO` otomatis kini memakai context ber-timeout sendiri (2 menit) yang tidak dibatalkan oleh shutdown, sehingga SQLite tidak menahan handle DB melewati `Close` dan shutdown tetap graceful (sebelumnya bisa memicu kegagalan cleanup file DB pada test/Windows).
- **Preview Design System**: CSP disamakan dengan UI/UX (menambah `frame-src`/`object-src`/`font-src 'none'`); tidak menambah beban material.
- **Reset `app.ready`**: `OnDomReady` hanya satu log tambahan; `init_ms` di log `myflow started` untuk diagnosis.
- Tidak ditemukan metrik yang gagal target sehingga tidak diperlukan optimasi algoritmik tambahan.

## 5. Catatan Pengukuran

- Angka diambil sekali di mesin pengembangan (bukan benchmark statistik berulang); variasi dipengaruhi antivirus, profil WebView2, dan cache OS. E2E memakai Vite dev server + Chromium (sesuai strategi PRD §19), bukan WebView2.
- Test performa Context Compiler berjalan di `go test ./...` (CI windows-latest); target 1 detik memberi margin ±45× terhadap hasil referensi sehingga tahan terhadap mesin CI yang lebih lambat.
- Instrumentasi navigasi hanya aktif saat `import.meta.env.DEV`, mode test, atau `window.__myflowPerfEnabled` (E2E) — build produksi tidak mencatat data performa.
