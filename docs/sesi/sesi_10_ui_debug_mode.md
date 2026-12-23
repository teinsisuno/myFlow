# Sesi 10 — Canvas DEBUG Mode & Error Mapping

| Field | Nilai |
|---|---|
| Session ID | 10 |
| Phase | Phase 3 — Design Engineering |
| Prasyarat | Sesi 09 `DONE` |
| Lingkup | Mode DEBUG, bridge error/console, overlay, pemetaan error↔node, `debug_logs`, riwayat error |

## Tujuan

Mode **DEBUG** pada kanvas UI/UX bekerja: error runtime, unhandled rejection, dan `console.error` dari dalam iframe sandbox tertangkap, dipetakan ke node terkait, disimpan ke `debug_logs`, disorot di kanvas, dan dapat ditelusuri riwayatnya. Juga dipakai ulang oleh Backend Wiring (sesi_11).

## Baca dulu

- `docs/petunjuk3.md` §4.6 (DEBUG), §7.3, §14.1, §14.2, §18 AC-006
- `docs/sesi/sesi_09_ui_pages_canvas.md`, `lib/canvasBridge.ts`, `SandboxFrame.vue`

## Lingkup Pekerjaan

1. **Bridge runtime di dalam srcdoc** (`lib/canvasRuntime.ts` → di-generate sebagai `<script>` inline di dokumen srcdoc):
   - Memasang handler `window.onerror`, `window.addEventListener('unhandledrejection')`, pembungkus `console.error` (dan `console.warn` sebagai level `warning`).
   - Menentukan `node_key` terkait: (a) `event.target`/`document.activeElement` ber-ID saat error sinkron dari handler DOM; (b) stack trace dipetakan ke `data-myflow-id` terdekat/`data-myflow-node` bila ada; (c) bila tak dapat ditentukan → `node_key: null` (jujur, tidak menebak).
   - Mengirim `postMessage` `{source:"myflow-canvas", type:"runtime-error"|"console", payload:{message, stack, level, node_key, timestamp}}`.
   - Menyediakan `window.__myflow.reportError()`? tidak perlu. Mode non-DEBUG: pesan error diabaikan parent (atau dicatat tanpa overlay).
2. **`internal/debugx`**
   - `SaveError(projectID, ErrorInput{page_id, node_key?, task_id?, severity: error|warning|info, message, stack_trace, source: canvas|backend|ai|api|test, meta_json})` → `debug_logs`; validasi `node_key` harus ada di proyek bila diisi.
   - `ListErrors(projectID, filter{status, severity, page_id, node_key})`, `SetResolution(projectID, id, status: resolved|ignored|open)` — **resolved hanya lewat aksi eksplisit pengguna atau verifikasi** (tidak ada auto-resolve dari AI).
   - Binding: `DebugErrorsList`, `DebugErrorSave`, `DebugErrorResolve`.
3. **Frontend — mode DEBUG di `UiUxView`**
   - Toggle tiga mode: `PREVIEW | INSPECT | DEBUG` (mengaktifkan tombol DEBUG yang ditunda sesi_09).
   - Saat DEBUG: kanvas menyorot node bermasalah dengan outline `#EF4444` (dikirim parent → iframe via `postMessage` `{type:"highlight", node_keys:[...]}`); overlay daftar error di bawah/kanan kanvas; klik item error → highlight node + tampilkan stack trace (monospace) + metadata.
   - Error yang diterima parent → `DebugErrorSave` (dedupe sederhana: jam terakhir, message+node sama → tampilkan sebagai kejadian berulang, counter).
   - Panel "Error History": daftar dari `DebugErrorsList` dengan filter status/severity, tombol Tandai Selesai / Abaikan / Buka lagi (audit log).
   - Dashboard widget Open Issues (sesi_05) otomatis terisi dari `debug_logs` open.
   - Tombol "Perbaiki dengan AI" **belum ada** (sesi_14); sediakan hook `onFixRequest(error)` yang unused/dinonaktifkan berlabel jelas.
4. **Komponen reusable**: ekstrak `<CanvasDebugPanel>` / composable `useCanvasErrors` agar dipakai ulang di Backend Wiring.
5. **Test**
   - Go: save/list/filter/resolve error; validasi node_key milik proyek; tidak bisa resolve otomatis; isolasi proyek.
   - FE: bridge runtime menangkap error & mengirim payload benar (test dokumen srcdoc di jsdom/vitest); dedupe; panel render; tombol resolve memanggil binding.
   - E2E: buat halaman dengan script yang melempar error di tombol ber-ID → aktifkan DEBUG → klik tombol → error muncul di overlay & terpanggil `DebugErrorSave` dengan `node_key` benar → resolve → hilang dari open issues.

## Acceptance Criteria (AC-006 bagian DEBUG)

- Error runtime/console dari iframe tertangkap, dipetakan ke node bila sumbernya tersedia, tersimpan di `debug_logs`, tampil di overlay & riwayat.
- Error tanpa node terkait ditandai `node_key: null` (tidak ditebak).
- Resolved hanya melalui aksi pengguna/verifikasi.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- AI fix workflow (sesi_14); error backend/API dikumpulkan di sesi_11/13 lewat `SaveError` yang sama.

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
