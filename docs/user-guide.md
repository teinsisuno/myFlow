# Panduan Pengguna MyFlow

MyFlow adalah aplikasi desktop Windows untuk mengelola seluruh spesifikasi dan alur kerja pengembangan aplikasi dalam satu tempat (single source of truth), dengan bantuan AI dan coding agent yang terkendali.

## 1. Pertama Kali & Masuk

1. Buka **MyFlow**. Pada pemakaian pertama muncul layar **Setup Akun**: isi username dan password minimal 8 karakter, lalu klik **Buat Akun**.
2. Login berikutnya memakai username/password tersebut. Setelah 5 kali gagal dalam 15 menit login dikunci sementara (60 detik); 10 kali gagal → 15 menit.
3. **Keluar** (menu pengguna di header atau tombol di sidebar) mencabut sesi. Sesi otomatis berakhir setelah idle 8 jam atau 7 hari sejak login.
4. Data aplikasi tersimpan di `%LOCALAPPDATA%\MyFlow` (`data\myflow.db`, `backups\`, `logs\`, `config\`). Folder proyek Anda tetap berada di lokasi pilihan Anda sendiri.

## 2. Proyek & Workspace

- Buat proyek dari Dashboard (**Buat Proyek Baru**), pilih template (mis. `web-app`), lalu kelola lewat **Project Switcher** di sidebar (ganti proyek, **Kelola Proyek**: ubah, arsipkan, pulihkan, duplikat, hapus permanen dengan konfirmasi nama).
- Hubungkan **folder workspace** proyek (folder existing atau buat folder baru berisi `.myflow/project.json`). Folder sistem, folder data MyFlow, network drive untuk-menulis, dan path dengan traversal/reserved name ditolak.
- **Scan Folder** memperbarui `file_index` (dibatasi 2 MiB/file; `.git`, `node_modules`, `dist`, `build/bin` dilewati). Git Panel (dialog dari header/Dashboard) mendeteksi repository, status, diff, stage/unstage, commit, branch, merge, tag, dan revert.
- Snapshot spesifikasi (**Snapshots**, dari header/Dashboard): buat snapshot, lihat daftar, bandingkan dua snapshot (added/removed/changed per field), pulihkan (butuh approval di Activity Panel + snapshot `pre_restore` otomatis).

### Convert Proyek Lama

- Buka Dashboard → **Convert Proyek** (atau tautan **Convert** di sidebar). Pilih sumber: **Clone Git** (URL repo + branch opsional → folder tujuan baru), **Salin Folder** (folder sumber → folder tujuan baru; symlink dan folder dependensi/build dilewati, `.git` disalin), atau **Pakai Folder Ada** (folder existing dihubungkan tanpa diubah).
- Folder hasil clone/salin mendapat `.myflow/project.json`; folder existing tidak ditulisi apa pun. Setelah workspace siap, MyFlow memindai `file_index` dan mendeteksi stack proyek.
- Bila provider/model AI sudah dikonfigurasi (model default disalin dari proyek lain yang memilikinya), AI menganalisis kode lalu membuat draft: **The Idea**, tiga dokumen **Arsitektur** (Keputusan, Struktur & Modul, Diagram DB — tetap Draft sampai Anda klik **Setuju** di Diskusi Arsitektur), token/komponen **Design System**, halaman **UI/UX**, serta endpoint & skema **Backend**. Bila belum ada AI, langkah AI dilewati dan dapat dijalankan lewat **Jalankan analisis** setelah mengatur provider di Settings.
- Setiap temuan menyimpan **pointer** ke file sumber (`path:baris`, simbol, catatan) yang tampil di kartu modul pada halaman hasil Convert.
- **Analisis ulang** bersifat idempoten: tidak menimpa field The Idea yang sudah diisi, dokumen arsitektur Final, atau token yang disunting manual; endpoint terkunci dan skema berkolom terkunci dilewati dengan peringatan. Clone/salin dapat dibatalkan dan sisa folder tujuan dibersihkan.
- File rahasia (`.env*`, `*.pem`, `*.key`, kredensial, isi `.git`) tidak pernah dikirim ke provider AI. Clone memakai credential helper/SSH agent sistem; URL berisi kredensial ditolak.

## 3. Enam Menu Utama

### 01 — The Idea
Isi empat field wajib (yang dibangun, masalah, solusi, hasil yang diharapkan) — autosave 800 ms + tombol **Simpan**. Field tambahan (target pengguna, scope, out-of-scope, batasan, asumsi, risiko, dll.) dapat dibuka lewat bagian collapsible. Tab **Requirements**, **User Stories**, dan **Acceptance Criteria** mendukung tambah/edit/hapus, filter status, serta **Setujui/Tolak**. Butir berstatus Draft dari AI tidak otomatis menjadi resmi — harus disetujui. Bar AI (setelah provider dikonfigurasi) dapat membuat draft requirement atau menjadikan pesan chat sebagai usulan keputusan (`source=ai` selalu draft).

### 02 — Diskusi Arsitektur
- **Diskusi**: kirim pesan (Markdown aman, streaming AI) dengan konteks **The Idea**. Setelah balasan AI, draft ketiga dokumen arsitektur diperbarui otomatis (dokumen yang sudah Final tidak diubah otomatis).
- **Tiga dokumen** di tab kanan: **Keputusan** (ADR), **Struktur Folder & Modul**, dan **Diagram DB** (Mermaid `erDiagram`). Tiap tab menampilkan status `Draft vN` / `Final vN`.
- **Revisi per tab**: tulis permintaan di chat revisi tab → AI menghasilkan dokumen revisi → baca hasilnya → klik **Setuju** untuk memfinalkan. Selama masih draft, semua revisi tetap di versi yang sama; mengubah dokumen **Final** menaikkan versi (`Draft vN+1`) dan versi lama tetap tersimpan sebagai snapshot.
- Saat Final, dokumen disinkronkan ke keputusan/modul/diagram proyek. Keputusan **LOCKED** tidak bisa diubah dokumen sampai dibuka lewat banner **Buka kunci** di tab Keputusan.
- **Reset** (dengan konfirmasi) menghapus diskusi, chat revisi, ketiga dokumen + riwayat versi, keputusan, modul, diagram, dan usulan AI arsitektur; The Idea tidak terhapus. Reset ditolak bila masih ada task AI berjalan.
- **Lanjut ke Desain Sistem** aktif setelah ketiga dokumen Final dan membuka menu **Design System**.
- **Export** Markdown/JSON memuat ketiga dokumen (status/versi) + pratinjau; tombol **Simpan ke file** menyimpan hasil ke disk. Diagram lama non-dokumen tampil di bagian **Diagram Lain**.

### 03 — Design System
- Kelola **token desain** (color, typography, spacing, radius, shadow, breakpoint, layout) — 21 token default di-seed saat proyek dibuat.
- **Komponen** punya key stabil `ds-<type>-<variant>-<nnn>`; 10 komponen bawaan dapat disalin, diedit, dan disimpan sebagai **versi baru** (riwayat + pulihkan).
- Preview kanvas berjalan di iframe sandbox dengan CSP ketat; klik komponen di kanvas membuka **Inspector** (ID, tag, deskripsi, token desain terpakai).
- AI dapat mengusulkan patch token/komponen; usulan ditinjau (diff + preview) sebelum disetujui.

### 04 — Desain UI/UX
- Buat halaman (nama + route), tulis/edit HTML di editor, klik **Terapkan HTML** untuk menyimpan versi baru.
- Semua node ber-`data-myflow-id` menjadi `node_key` stabil; elemen tanpa ID mendapat key sistem. Menghapus ID milik node akan ditolak (`MF-VAL-NODE_ID_LOST`) dan menampilkan daftar key yang hilang untuk dihapus eksplisit.
- Toolbar kanvas: mode **PREVIEW** (interaksi halaman berjalan di sandbox), **INSPECT** (klik node menampilkan panel Inspeksi — node, parent, anak, relasi, classes, token, state/interaksi), **DEBUG** (menangkap error JS/console, overlay, sorotan node `#EF4444`, Error History, AI Fix).
- Breakpoint 1280 / 768 / 390 px; panel **Definisi** (state/interaksi/relasi per node), **Alur UX**, **Riwayat** (versi + pulihkan).
- Usulan AI (UX suggestion / edit halaman) mempertahankan `data-myflow-id` dan ditinjau dulu di tab AI.

### 05 — Integrasi Backend
- Daftar halaman/node dari kanvas; pilih node (INSPECT) membuka **SpecDrawer**: endpoint API (method, route, ringkasan, status, lock/unlock), binding node ↔ endpoint, skema database + kolom (kolom **locked** imutabel, tabel tak dapat dihapus bila direferensikan), Request/Response JSON Schema, aturan validasi, error handling, mock outcome (`mock:true`).
- **Test Endpoint** memeriksa target hanya pada allowlist proyek (default `localhost`; ubah lewat modal allowlist berperingatan), timeout 10 detik, respons maks 1 MB; hasil tercatat di `test_runs`/`test_results`, error binding otomatis masuk Debug Log (`source: api`).
- Binding dengan validator JSON Schema; perubahan/penghapusan binding terkunci butuh persetujuan.

## 4. Settings

- **Umum**: tema dark/light, bahasa Indonesia/English.
- **AI Providers**: tambah provider OpenAI-compatible / Anthropic / Ollama / **OpenCode (Console)**, base URL, API key (disimpan terenkripsi DPAPI, tidak pernah ditampilkan kembali — isi ulang hanya untuk mengganti), **Test Connection** + latency, daftar model (tambah manual atau ambil dari provider; untuk OpenCode tombol **Lihat Model Provider** mengambil katalog `https://opencode.ai/inference/v1/models`), model default proyek. Kunci API dapat dihapus kapan saja.
  - **OpenCode (Console)**: memakai API key OpenCode Console (Bearer) untuk API inference `https://opencode.ai/inference`; endpoint family (OpenAI Chat Completions, OpenAI Responses, Anthropic Messages, Gemini generateContent) dipilih otomatis berdasarkan model yang dipilih dari katalog. Model gratis hanya dapat dipakai di dalam aplikasi OpenCode — gunakan API key berbayar/Go di MyFlow. Aksi Test Connection memverifikasi kunci lewat katalog model (kunci salah → 401).
- **Agent & Permission**:
  - **Max auto level** L1–L3 (default L2). **L4 PROTECTED selalu butuh approval** dan tidak bisa diotomatiskan.
  - **Allowlist terminal** per proyek: entri exact (mis. `go version`) atau prefix (mis. `npm test:*`); karakter shell (`&& ; | > < $() backtick`, newline, wildcard selain `:*`) ditolak. Tanpa allowlist, perintah LEVEL 3 selalu meminta approval.
  - **OpenCode Adapter**: feature flag eksperimental (default nonaktif); status ketersediaan jujur (binary/versi/kontrak terverifikasi).
- **MCP & Local API**:
  - **MCP Server**: nonaktif default, 127.0.0.1 port 34115 (dapat diubah saat nonaktif). Mengaktifkan wajib konfirmasi. Buat token (label, scope `read`/`write`/`read_write`, project scope) — token asli tampil **sekali** dengan tombol salin, setelah itu hanya tersamar; ubah scope atau cabut kapan saja. Contoh konfigurasi klien MCP tersedia di panel. Rate limit default 60 request/menit/token.
  - **Local API**: nonaktif default, read-only, token terpisah (`mflapi_`), rate limit.
  - **CLI stdio**: `build\bin\myflow.exe mcp --stdio --project <id>` dengan `MYFLOW_MCP_TOKEN` (atau `--token-file`/`--token`).
- **Backup & Restore**:
  - **Backup Sekarang** membuat salinan `VACUUM INTO` di `backups\myflow-YYYYMMDD-HHMMSS.db` + `manifest.json` (waktu, versi, schema, SHA-256, ukuran, jumlah proyek).
  - **Auto backup**: aktif/nonaktif, interval (default 24 jam), retensi auto (default 7; backup manual & pre-restore tidak pernah dihapus otomatis). Scheduler berjalan saat startup & periodik.
  - **Pulihkan**: pilih file (internal/eksternal) → **Validasi** read-only (integrity_check, versi schema ≤ aplikasi, checksum manifest, jumlah proyek) → ketik jumlah proyek untuk konfirmasi → restore membuat backup `pre_restore`, mengganti DB, migrasi & cek integritas (gagal → rollback otomatis), dan **mewajibkan login ulang**.
- **Import/Export**:
  - Export pilih bagian (entire/requirements/architecture/design/uiux/backend/ai_context/knowledge) dan format JSON/Markdown/HTML/ZIP/SQL/OpenAPI/Git. Tidak ada rahasia yang ikut.
  - Import JSON/ZIP MyFlow: pratinjau (versi, proyek, jumlah baris, konflik), konfirmasi, lalu transaksi penuh membuat proyek baru; konflik (`node_key`/route/`decision_code`/ID/referensi) dilaporkan dan menghentikan import tanpa perubahan DB.
- **Tentang**: nama, versi aplikasi & database, lokasi data/log.

## 5. AI, Approval & Agent Console

- **Activity Panel** (ikon header): daftar task berjalan/antri + canel, approval pending (level, risiko, detail JSON target/params) dengan **Setujui/Tolak** + catatan, dan riwayat approval. Badge header menunjukkan jumlah task berjalan + approval menunggu.
- **Agent Console**:
  1. Tulis instruksi, pilih level izin task (L1–L3) dan engine (`native`; `opencode` bila flag aktif).
  2. Opsional buat branch task `myflow/task-{id}` (memerlukan working tree bersih).
  3. Agent menyusun rencana (planner LLM), lalu menjalankan tool: `fs.read/list/search/write/delete`, `terminal.exec` (hanya `git/go/npm/npx/node/wails`, tanpa shell), `test.run`, `git.status/diff/commit`.
  4. Aksi L4 (mis. `fs.delete`, commit Git oleh agent, perintah di luar allowlist) menampilkan approval inline; task menunggu sampai Anda memutuskan. Approval berlaku 15 menit, hanya untuk aksi identik, dan sekali pakai.
  5. Timeline real-time: log, tool activity, diff file, hasil test, usage; tombol **Cancel** menghentikan proses & tool berikutnya.
- Event `approval:new`/`approval:update`/`task:update` diperbarui real-time; task yang aktif saat aplikasi crash ditandai `interrupted` saat startup.

## 6. Troubleshooting Singkat

| Gejala | Solusi |
|---|---|
| Muncul pesan *MyFlow memerlukan WebView2 Runtime* | Pasang WebView2 Runtime (tautan ada di pesan) atau jalankan ulang installer MyFlow; lalu buka aplikasi lagi. |
| Aplikasi tidak mau dibuka saat sudah berjalan | Hanya satu instance MyFlow per sesi Windows; tutup instance yang lain. |
| Login terkunci | Tunggu 60 detik (5 gagal) atau 15 menit (10 gagal). |
| Provider AI gagal | Periksa base URL/API key, klik Test Connection; provider lokal (Ollama) harus berjalan di mesin. |
| Path/folder ditolak | Folder tidak boleh di dalam folder data MyFlow/folder sistem/root drive, tidak boleh memakai `..`, nama perangkat Windows (`CON`, `NUL`, …), atau prefix `\\?\`. |
| Backup gagal divalidasi | File harus SQLite MyFlow dengan `integrity_check` ok dan schema tidak lebih baru dari aplikasi. |
| Log | `%LOCALAPPDATA%\MyFlow\logs\myflow.log` (rotasi 5 MB × 5, rahasia teredaksi). |
