# Desain: Diskusi Arsitektur → 3 Dokumen Berversi

Tanggal: 2026-12-26
Status: menunggu persetujuan pengguna

## 1. Maksud dan tujuan

Diskusi Arsitektur saat ini hanya berupa chat bebas; hasilnya tidak otomatis
menjadi artefak arsitektur. Pengguna ingin diskusi itu menghasilkan **3 dokumen
terstruktur** yang bisa direvisi lewat chat AI per tab, disetujui menjadi final,
lalu diekspor dan dijadikan gerbang menuju menu **Design System** (04).

Tiga dokumen:

1. **Keputusan** — daftar keputusan arsitektur.
2. **Struktur Folder & Modul** — pohon folder proyek + daftar modul dan
   dependensinya.
3. **Diagram DB** — diagram ER database dalam Mermaid (`erDiagram`).

Alur yang disetujui pengguna:

- Diskusi di panel kiri (konteks **The Idea**) otomatis memperbarui draft ketiga
  dokumen.
- Di tiap tab, user bisa minta revisi lewat chat dengan AI; AI menghasilkan
  dokumen revisi; user membaca lalu menekan tombol **Setuju**.
- **Setuju** → dokumen menjadi **Final**. Semua 3 dokumen Final → tombol
  **Lanjut ke Desain Sistem** aktif dan membuka route `design-system`.
- **Reset** (dengan konfirmasi) mengulang Diskusi Arsitektur dari nol
  berdasarkan The Idea; The Idea tidak dihapus.

### Aturan versi (dari pengguna)

- Saat dokumen masih draft dan direvisi berkali-kali: **versi tetap sama**.
- Versi baru hanya lahir ketika dokumen yang **sudah Final** dibuka kembali
  untuk direvisi. Semua revisi sebelum disetujui berada di versi baru itu.

Contoh:

```
Draft v1 (diskusi + revisi bebas) ──Setuju──► Final v1
Final v1 ──user minta perubahan──► Draft v2 (revisi tetap v2) ──Setuju──► Final v2
```

## 2. Lingkup

### Termasuk
- Tabel dokumen, versi final, dan chat revisi per tab (migrasi 0016).
- Inisialisasi dokumen dari data arsitektur lama agar data tidak hilang.
- Sinkronisasi dokumen saat **Setuju** ke tabel yang sudah ada
  (`architecture_decisions`, `architecture_modules`, `architecture_diagrams`).
- Update otomatis draft dari chat Diskusi Arsitektur.
- Chat revisi + tombol Setuju di tiap tab.
- Tombol Reset + konfirmasi.
- Tombol Lanjut ke Desain Sistem (gerbang ke `design-system`).
- Export Markdown/JSON memasukkan ketiga dokumen; tambah simpan ke file.
- Test Go, Vitest, Playwright; dokumentasi (`database.md`, `architecture.md`,
  `user-guide.md`).

### Tidak termasuk
- Tidak mengubah isi/alur The Idea.
- Tidak mengunci akses sidebar ke menu lain; hanya tombol Lanjut yang
  digerbang. Route `design-system` tetap bisa dibuka lewat sidebar.
- Tidak menambah renderer Mermaid visual; diagram tetap ditampilkan sebagai
  source code block (+ notes), seperti panel Diagram sekarang.
- Tidak ada edit manual langsung pada dokumen; koreksi dilakukan lewat chat AI.
  API CRUD lama (`Decisions*`, `ArchitectureModule*`, `ArchitectureDiagram*`)
  tetap ada untuk kompatibilitas/MCP, tetapi UI panel lama tidak dipakai lagi
  di halaman Diskusi Arsitektur.

## 3. UI / UX

Struktur halaman `ArchitectureView.vue`:

```
┌─────────────────────────────┬───────────────────────────────────────┐
│ Diskusi Arsitektur [Reset]  │ [Keputusan][Struktur & Modul][Diagram DB][Export] │
│                             │                                       │
│  (chat streaming seperti    │  Judul dokumen   [Draft v1] [Setuju]  │
│   sekarang, konteks The     │  (Final v1 setelah setuju)            │
│   Idea)                     │  Isi dokumen terstruktur              │
│                             │  ─────────────────────────────────    │
│                             │  Chat revisi tab (riwayat + input)    │
│                             │                                       │
│                             │  [Lanjut ke Desain Sistem] (2/3 final)│
└─────────────────────────────┴───────────────────────────────────────┘
```

- Tab kanan: **Keputusan**, **Struktur & Modul**, **Diagram DB**, **Export**.
  Tab "AI" lama dan aksi ekstrak/buat diagram dihapus dari halaman ini.
- Header dokumen: nama tab, badge status (`Draft vN` / `Final vN`),
  `approvedAt` bila final, dan tombol **Setuju** (hanya saat draft).
- **Setuju** aktif bila konten valid dan tidak kosong (minimal 1 keputusan /
  1 modul + 1 entri folder / title + source `erDiagram`). Bila tidak valid,
  tombol disabled + hint singkat.
- Chat revisi per tab: riwayat pesan tab (`architecture_document_messages`)
  + input. Saat dokumen Final dan user mengirim revisi yang benar-benar
  mengubah isi, tampilkan catatan bahwa dokumen masuk **Draft vN+1** sampai
  disetujui.
- Di tab **Keputusan**, bila proyek masih punya keputusan berstatus `locked`,
  tampilkan banner berisi kode/judulnya + tombol **Buka kunci** (memanggil
  binding `DecisionsUnlock` yang sudah ada) dan info bahwa AI tidak akan
  mengubahnya sampai dikunci ulang/dibuka. Ini jalur pemulihan in-app ketika
  Setuju ditolak karena perubahan menyentuh keputusan locked.
- Saat chat utama selesai streaming, tampilkan indikator "Memperbarui dokumen
  arsitektur…" sampai sinkronisasi selesai. Bila sinkronisasi gagal, chat tetap
  tampil dan muncul peringatan non-blocking; draft tidak berubah.
- **Reset** di header halaman, membuka modal konfirmasi yang menjelaskan bahwa
  chat diskusi, chat revisi, ketiga dokumen + riwayat versi, keputusan, modul,
  diagram, dan usulan AI arsitektur akan dihapus permanen; The Idea tidak
  terhapus. Tombol disabled saat ada operasi AI.
- **Lanjut ke Desain Sistem** di bawah tab kanan: enabled hanya bila ketiga
  dokumen berstatus `final`; menampilkan `x/3 final`; klik →
  `router.push({ name: 'design-system' })`.

## 4. Data model (migrasi `0016_architecture_documents.sql`)

### Tabel baru

```sql
CREATE TABLE architecture_documents (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    tab           TEXT NOT NULL CHECK (tab IN ('decisions','structure','db_diagram')),
    version       INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    status        TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','final')),
    content_json  TEXT NOT NULL DEFAULT '{}',
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    approved_at   TEXT,
    UNIQUE (project_id, tab)
);

-- Snapshot hanya dibuat saat dokumen menjadi Final.
CREATE TABLE architecture_document_versions (
    id          TEXT PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES architecture_documents(id) ON DELETE CASCADE,
    version     INTEGER NOT NULL CHECK (version >= 1),
    content_json TEXT NOT NULL,
    approved_at TEXT NOT NULL,
    UNIQUE (document_id, version)
);

CREATE TABLE architecture_document_messages (
    id          TEXT PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES architecture_documents(id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('user','assistant')),
    content     TEXT NOT NULL,
    meta_json   TEXT NOT NULL DEFAULT '{}',
    created_at  TEXT NOT NULL
);
CREATE INDEX idx_arch_doc_messages_doc ON architecture_document_messages(document_id, created_at);
```

`architecture_documents.content_json` adalah draft kerja saat ini. Saat Setuju,
salinan konten disimpan ke `architecture_document_versions` dan status menjadi
`final`. Saat dokumen final direvisi, `version` naik +1 dan `status='draft'`,
`approved_at=NULL`; snapshot versi lama tetap ada di tabel versions.

### Kolom tambahan pada tabel lama

- `architecture_decisions`: `doc_key TEXT NOT NULL DEFAULT ''` + unique partial
  index `(project_id, doc_key) WHERE doc_key <> ''`.
- `architecture_modules`: `doc_key TEXT NOT NULL DEFAULT ''`,
  `folder_path TEXT NOT NULL DEFAULT ''` + unique partial index yang sama.
- `architecture_diagrams`: `doc_key TEXT NOT NULL DEFAULT ''` + unique partial
  index yang sama.
- `doc_key` menandai baris yang dimiliki dokumen; baris dengan `doc_key=''`
  (dibuat lewat API lama setelah inisialisasi) tidak disentuh sinkronisasi.

### Inisialisasi dokumen (lazy, dalam transaksi)

Saat `ArchitectureDocumentsGet`/operasi dokumen pertama untuk proyek dan belum
ada baris `architecture_documents` untuk ketiga tab, buat 3 dokumen draft v1:

- `decisions`: dari `architecture_decisions` proyek. Tiap baris diberi `doc_key`
  unik (slug judul + suffix pendek; fallback `legacy-<8 char id>`), lalu
  dimasukkan ke konten `decisions[]` dengan key tersebut. Baris tidak dihapus.
- `structure`: `entries: []` (struktur folder lama tidak ada), `modules[]` dari
  `architecture_modules`; tiap baris diberi `doc_key`; `folder_path` diisi dari
  kolom baru (kosong untuk data lama).
- `db_diagram`: Bila ada diagram lama dengan `doc_key=''` dan `source` diawali
  `erDiagram`, ambil diagram pertama sebagai konten dan tandai
  `doc_key='db_diagram'`; selain itu konten kosong
  `{title: "Diagram Database", source: "", notes: ""}`.
- Diagram lama lain yang bukan DB diagram tetap di tabel/export, tidak
  ditampilkan di tab Diagram DB.

Semua dokumen mulai dengan `version=1`, `status='draft'`.

## 5. Bentuk konten dokumen & kontrak AI

Kontrak JSON Schema baru di `internal/ai/schemas/` (di-embed dan di-generate
ke TS lewat `scripts/gen-contracts.mjs`):

### Keputusan — `architecture_decisions_doc`
```json
{
  "decisions": [
    {
      "key": "slug-stabil-unik",
      "code": "ADR-001",
      "title": "string",
      "description": "string",
      "rationale": "string",
      "alternatives": ["string"]
    }
  ]
}
```
`code` opsional: echo `decision_code` untuk keputusan yang sudah ada di tabel
(harus dipertahankan AI); item baru mengosongkan/menghilangkan `code`.

### Struktur Folder & Modul — `architecture_structure_doc`
```json
{
  "summary": "string",
  "entries": [
    { "path": "internal/auth", "type": "folder", "description": "string" }
  ],
  "modules": [
    {
      "key": "slug-stabil-unik",
      "name": "Auth",
      "folder": "internal/auth",
      "responsibility": "string",
      "description": "string",
      "dependsOn": ["User"]
    }
  ]
}
```
Aturan validasi tambahan: `key` unik per dokumen (regex slug), `name` modul
wajib dan unik (case-insensitive) per dokumen, `path` relatif tanpa `..`/absolut,
path unik, `dependsOn` merujuk nama modul lain (bukan diri sendiri).

### Diagram DB — `architecture_db_diagram_doc`
```json
{
  "title": "string",
  "source": "erDiagram\n  USER ||--o{ ORDER : places ...",
  "notes": "string"
}
```
Validasi: `title` wajib, `source` wajib dan setelah trim diawali `erDiagram`.

### Kontrak aksi AI
- `architecture_discussion_sync`: `{ reply: string, decisions: <doc>, structure: <doc>, db_diagram: <doc> }`
  dipakai setelah balasan chat utama.
- `architecture_decisions_revision`, `architecture_structure_revision`,
  `architecture_db_diagram_revision`: `{ reply: string, document: <doc tab> }`.
- Semua output divalidasi JSON Schema + aturan tambahan di atas. Output
  invalid setelah retry validator → error task; dokumen tidak berubah.

## 6. Alur AI

### 6.1 Chat Diskusi utama → update draft otomatis

`ArchitectureChatSend` (atau `ChatSend` di `internal/ai/features/architecture.go`)
tetap streaming chat seperti sekarang. Setelah balasan assistant tersimpan:

1. Jalankan satu task terstruktur `architecture_document_sync`
   (`RunAssistantTask`, schema `architecture_discussion_sync`) dengan konteks:
   paket konteks proyek (The Idea dll.), riwayat chat diskusi, dan
   `content_json` ketiga dokumen saat ini.
2. Instruksi: perbarui ketiga dokumen berdasarkan diskusi terbaru; pertahankan
   `key` (dan `code`) item yang tidak berubah; kembalikan dokumen lengkap;
   jangan mengubah item yang sudah tidak relevan tanpa alasan di diskusi.
   Sertakan daftar keputusan `locked` (kode + judul) di konteks dan perintahkan
   AI tidak mengubah/menghapusnya.
3. Pada sukses: update `content_json` hanya untuk dokumen berstatus `draft`
   (dokumen `final` tidak diubah otomatis; revisinya lewat chat tab), dengan
   `version` tetap.
4. Pada gagal: chat tetap sukses; dokumen tidak berubah; `ChatResult` membawa
   field peringatan (mis. `docsSyncError`) yang ditampilkan UI sebagai
   peringatan non-blocking.

Task sync tercatat di Activity Panel/usage seperti task AI lain.

### 6.2 Chat revisi per tab → draft → Setuju

Binding baru `ArchitectureDocumentRevise(projectID, tab, message)`:

1. Validasi input, proyek, dan AI terkonfigurasi.
2. Simpan pesan user ke `architecture_document_messages`.
3. Baca dokumen; simpan `baseVersion` dan status awal untuk optimistic check.
4. Jalankan task terstruktur `architecture_document_revision` dengan schema
   sesuai tab; konteks: paket konteks proyek, konten ketiga dokumen saat ini,
   riwayat chat revisi tab, pesan user, dan daftar keputusan `locked` (agar
   tidak diubah). AI mengembalikan `reply` (ringkasan perubahan) + dokumen
   lengkap tab itu.
5. Validasi output. Bila valid, dalam satu transaksi (hanya jika dokumen masih
   ada, `version == baseVersion`, dan perubahan belum bentrok):
   - Bandingkan konten baru dengan konten saat ini secara kanonik. Bila
     **sama persis** (mis. user hanya bertanya dan AI menjawab tanpa perubahan):
     pertahankan `status` dan `version` (dokumen Final tetap Final vN), hanya
     simpan pesan assistant. Tidak ada kenaikan versi.
   - Bila berbeda dan status awal `final` → `version = baseVersion + 1`,
     `status='draft'`, `approved_at=NULL`. Bila sudah draft → versi tetap.
   - Simpan `content_json` baru, `updated_at`, dan pesan assistant (`reply`).
   - Meta pesan assistant boleh memuat `taskId` dan flag `changed`.
6. Pada gagal/konflik: return error; dokumen & versi tidak berubah; pesan user
   tetap tersimpan (pola sama dengan chat saat ini).

Tombol **Setuju** memanggil `ArchitectureDocumentApprove(projectID, tab)`:

1. Validasi dokumen draft, skema konten, dan aturan non-kosong.
2. Sinkronkan dokumen ke tabel lama (lihat §7) dalam transaksi yang sama; bila
   ada konflik (mis. keputusan locked berubah) → rollback + error jelas, status
   tetap draft.
3. Set `status='final'`, `approved_at=now`, `updated_at=now`; upsert snapshot
   ke `architecture_document_versions` (document_id, version, content_json,
   approved_at).
4. Kembalikan dokumen final.

### Optimistic concurrency
Semua penulisan hasil AI memakai `version` (dan `updated_at`) yang dibaca di
awal request; bila dokumen berubah selama AI berjalan (approve/reset/revisi
lain), hasil dibuang dengan error konflik. UI menonaktifkan input/aksi selama
operasi tab berjalan.

## 7. Sinkronisasi saat Setuju (Pendekatan A)

Hanya dijalankan di transaksi approval, untuk proyek & tab terkait:

- **Keputusan** (`architecture_decisions`):
  - Cocokkan item berurutan: (1) `doc_key = key`; (2) bila tidak ada dan item
    punya `code`, cocokkan `decision_code = code` lalu ikat `doc_key = key`
    (menangani AI yang mengganti key untuk keputusan lama tanpa kehilangan ID /
    kode ADR); (3) selain itu item baru.
  - Item baru → insert dengan `decision_code` berikutnya (`ADR-nnn`), status
    `approved`, `version = doc.version`, `approved_at = now`.
  - Item ada → update `title, description, rationale, alternatives_json,
    status='approved', version=doc.version, updated_at, approved_at`; ID dan
    `decision_code` lama dipertahankan.
  - Baris milik dokumen (`doc_key <> ''`) yang tidak cocok lagi → delete.
  - Baris `locked`: bila kontennya berubah atau item dihapus → approval ditolak
    (rollback) dengan pesan agar user membuka kuncinya lewat banner di tab
    Keputusan; bila tidak berubah, biarkan (status/versi tidak diubah).
  - Baris dengan `doc_key=''` tidak disentuh.
  - Prompt sync/revisi selalu menyertakan daftar keputusan locked agar AI tidak
    mengubahnya lebih dulu.
- **Struktur & Modul**:
  - `entries` (pohon folder) hanya disimpan di `content_json` dokumen; tidak ada
    tabel lama untuk rencana struktur folder.
  - `modules` → upsert ke `architecture_modules` berdasarkan `doc_key` (fallback
    bila key baru tetapi `name` sama dengan baris ber-`doc_key` milik dokumen:
    perbarui baris itu dan ikat `doc_key` baru), isi
    `name, folder_path, description, responsibility, depends_on_json`; item yang
    hilang → delete. Nama modul unik (case-insensitive) divalidasi sebelum
    sinkronisasi.
  - Bila nama modul dokumen bentrok dengan baris `doc_key=''` (buatan API
    lama/MCP), approval ditolak dengan pesan jelas agar user mengganti nama
    modul atau menghapus baris lama; baris `doc_key=''` tidak diadopsi diam-diam.
- **Diagram DB**:
  - Satu baris `architecture_diagrams` dengan `doc_key='db_diagram'`,
    `kind='mermaid'`, `title=doc.title`, `source=doc.source`; insert/update
    (update `updated_at`). Tidak menyentuh diagram lain.
- Mutasi memakai audit log yang sesuai (mis. action `architecture.document.approve`).
- Setelah sinkronisasi, data lama (dashboard, export lama, MCP) otomatis melihat
  data final yang sama.

## 8. Reset

Binding `ArchitectureReset(projectID)` + modal konfirmasi UI.

- Tolak jika masih ada task AI berjalan/antri untuk proyek (pesan jelas; UI
  juga disable tombol saat operasi AI aktif).
- Dalam satu transaksi hapus untuk proyek:
  `architecture_document_messages`, `architecture_document_versions`,
  `architecture_documents`, `architecture_chats`,
  `architecture_decisions`, `architecture_modules`, `architecture_diagrams`,
  serta `ai_proposals` bertipe `decision`/`architecture_diagram`.
- Catat audit `architecture.reset` (audit log tidak dihapus).
- Best-effort bersihkan indeks pengetahuan untuk entitas arsitektur yang
  dihapus (lewat hook yang ada; kegagalan hanya di-log).
- The Idea, design system, database schema, dan data proyek lain tidak
  disentuh. Dokumen baru akan dibuat lazy saat halaman dibuka kembali (draft v1
  kosong), lalu diskusi dimulai lagi dengan konteks The Idea.

## 9. Export

- `ArchitectureExport(projectID, format)` tetap mengembalikan
  `{format, filename, content}` untuk pratinjau.
- JSON: tambah array `architectureDocuments` berisi `{tab, version, status,
  approvedAt, content}`; field lama tetap ada untuk kompatibilitas.
- Markdown: bagian **Dokumen Arsitektur** (status/versi, keputusan, pohon folder
  + modul, blok kode mermaid Diagram DB) menggantikan bagian lama yang
  duplikat (`Keputusan Arsitektur`, `Modul`, `Diagram`). Diagram non-dokumen
  (`doc_key=''`) tetap ditampilkan di bagian terpisah **Diagram Lain** bila ada.
  Bagian stack, workspace, database schema, dan API tetap.
- Tambah binding `ArchitectureExportSave(projectID, format)` yang memakai
  `saveFileDialog` + menulis file (pola `ExportProject`), mengembalikan path
  (string kosong bila dibatalkan). Panel Export menambah tombol **Simpan ke
  file** di samping tombol pratinjau Markdown/JSON yang ada.

## 10. Binding Wails baru

- `ArchitectureDocumentsGet(projectID) ([]architecture.Document, error)` —
  memastikan inisialisasi dan mengembalikan 3 dokumen + konten ter-parse.
- `ArchitectureDocumentMessagesList(projectID, tab) ([]architecture.DocumentMessage, error)`.
- `ArchitectureDocumentRevise(projectID, tab, message) (architecture.RevisionResult, error)`.
- `ArchitectureDocumentApprove(projectID, tab) (architecture.Document, error)`.
- `ArchitectureReset(projectID) error`.
- `ArchitectureExportSave(projectID, format) (string, error)`.
- Semua lewat wrapper `protectedArchitecture`/pola proteksi auth yang sudah ada.

Tipe Go baru di `internal/architecture`: `Document`, `DocumentVersion`,
`DocumentMessage`, `RevisionResult`, plus konstanta tab/status. Konten dokumen
disimpan sebagai JSON tervalidasi; tipe ter-typed untuk konten dapat didefinisikan
di Go/TS melalui kontrak schema.

## 11. Rencana verifikasi

- **Go unit/service** (`internal/architecture`):
  - migrasi 0016 berhasil pada DB baru dan DB berisi data lama; init seeding
    memetakan decisions/modules/diagram DB tanpa kehilangan ID/kode.
  - aturan versi: revisi draft tetap v1; Setuju → final + snapshot v1; revisi
    setelah final → draft v2 (revisi berikutnya tetap v2); Setuju → final v2.
  - sinkronisasi: insert/update/delete by `doc_key`, ID/kode lama tetap, baris
    locked memblokir perubahan, baris `doc_key=''` tidak tersentuh.
  - reset menghapus seluruh data arsitektur + proposal, mempertahankan The Idea
    dan audit; menolak saat task berjalan.
  - export memuat ketiga dokumen (status/versi).
- **Go AI features**: sync hanya mengubah dokumen draft; dokumen final tidak
  berubah; output invalid tidak mengubah dokumen; revisi final menaikkan versi
  sekali; optimistic conflict; user message tersimpan saat AI gagal.
- **App bindings**: proteksi auth, dialog simpan file (stub `saveDialog`).
- **Frontend Vitest**: tab 3 dokumen + Export, badge `Draft vN`/`Final vN`,
  tombol Setuju disabled bila kosong, chat revisi, peringatan sync, modal Reset,
  tombol Lanjut (x/3 final → route design-system).
- **Playwright E2E** (`wails-mock`): alur diskusi → draft terisi → revisi tab →
  Setuju → 3 final → Lanjut; reset mengosongkan dialog & dokumen; mock binding
  baru ditambahkan di `frontend/e2e/wails-mock.ts`.
- **Verifikasi penuh**: `scripts/verify.ps1` + `scripts/security-check.ps1`
  lulus; perbarui `docs/database.md`, `docs/architecture.md`,
  `docs/user-guide.md`.

## 12. Keputusan yang diambil sebagai builder call

- Render Diagram DB sebagai source mermaid + notes (tanpa dependency renderer
  baru), mengikuti panel diagram yang ada.
- Diagram lama non-DB dan baris lama dengan `doc_key=''` dipertahankan untuk
  kompatibilitas/export, tidak ditampilkan di tab dokumen baru.
- Panel/komponen lama (DecisionsPanel, ModulesPanel, DiagramPanel, tab AI)
  tidak dipakai di halaman arsitektur baru; file-nya boleh dipertahankan
  sementara agar test/kompatibilitas tidak rusak.
- Tombol Setuju langsung memfinalkan (tanpa modal tambahan); hanya Reset yang
  memakai modal konfirmasi.
- Satu panggilan AI terstruktur per pesan diskusi untuk memperbarui ketiga
  dokumen (bukan tiga panggilan terpisah), dan satu panggilan per revisi tab.
- Revisi yang menghasilkan konten identik tidak menaikkan versi/menurunkan
  status Final (hanya menambah balasan chat).
- Identitas item lama saat sinkronisasi memakai `doc_key` dengan fallback
  `code` (keputusan) / `name` (modul) agar ID dan kode ADR tidak hilang bila AI
  mengganti key.
- Keputusan `locked` tetap dilindungi; jalur buka kunci disediakan lewat banner
  di tab Keputusan, dan daftar locked ikut dikirim ke prompt AI.
- Markdown export tidak menduplikasi bagian lama; JSON tetap kompatibel.
