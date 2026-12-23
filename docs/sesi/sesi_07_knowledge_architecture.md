# Sesi 07 — Project Knowledge Engine & Architecture Discussion

| Field | Nilai |
|---|---|
| Session ID | 07 |
| Phase | Phase 2 — Project Knowledge |
| Prasyarat | Sesi 06 `DONE` |
| Lingkup | Knowledge index + FTS5, file_index, chat arsitektur, decision registry + lock, compare, export |

## Tujuan

Project Knowledge Engine berjalan (indexing + pencarian FTS5), dan menu **Architecture Discussion** lengkap: riwayat chat tersimpan, registry keputusan dengan approval/lock/version, compare, serta export arsitektur.

## Baca dulu

- `docs/petunjuk3.md` §4.4, §5.1, §11.3, §14.4, §18 AC-004
- `internal/db`, `internal/audit`, `internal/projects`

## Lingkup Pekerjaan

1. **`internal/knowledge`**
   - `IndexEntity(ctx, projectID, entityType, entityID, title, body)`: upsert `knowledge_index` (FTS5 tersinkron via trigger); `RemoveEntity`; `ReindexProject(projectID)` membangun ulang dari sumber (idea, requirements, stories, AC, decisions, tokens, components, pages, nodes, bindings, tasks).
   - `Search(ctx, projectID, query, limit)` memakai `knowledge_fts` (bm25) — hanya proyek tsb; `Overview(ctx, projectID)` jumlah entitas per kategori.
   - Hook: panggil indexing dari service idea/architecture (dan sesi berikutnya) saat data berubah.
   - **File index**: `RefreshFileIndex(projectID)` memindai folder workspace (aturan sama dengan `ScanFolder` sesi_05) dan mengisi `file_index` (rel_path, sha256, size_bytes, language, indexed_at); `SearchFiles`.
2. **`internal/architecture`**
   - `architecture_chats`: `ListMessages(projectID, sessionID?)`, `AppendMessage(role: user|assistant|system, content, meta)`; sesi chat per proyek (`architecture_chats.session_id`/`ai_sessions` disiapkan; tanpa AI dulu hanya pesan pengguna yang tersimpan).
   - `architecture_decisions`: `decision_code` otomatis `ADR-001`, `ADR-002`, … per proyek; field title, description, rationale, alternatives_json, status draft|approved|locked|superseded, version, approved_at.
     - Transisi: draft→approved; approved→locked; locked→approved **hanya lewat `UnlockDecision` eksplisit** (konfirmasi pengguna di UI + audit log; field locked tidak bisa diedit oleh `Update` biasa). Edit decision non-locked → version+1. `CompareDecisions(ids)` mengembalikan field-wise diff. `SupersedeDecision` (locked tidak bisa di-supersede tanpa unlock).
     - `architecture_modules` CRUD ringan; `architecture_diagrams` (source mermaid/JSON) CRUD.
   - `ExportArchitecture(projectID, format: markdown|json)` → string lengkap (metadata, stack, decisions + status, modules, folder structure, schema, API).
   - Audit log untuk approve/lock/unlock/supersede/create/delete.
3. **Bindings**: `KnowledgeOverview`, `KnowledgeSearch`, `KnowledgeReindex`, `FileIndexRefresh`, `ArchitectureMessagesList`, `ArchitectureMessageAppend`, `DecisionsList/Create/Update/SetStatus/Unlock/Compare/Delete`, `ArchitectureExport` (+ simpan file via `runtime.SaveFileDialog` di Go, atau kembalikan konten + nama file saran).
4. **Frontend — `views/ArchitectureView.vue`**
   - Split 70/30 (§4.4). Kiri: daftar pesan (markdown tersanitasi: `markdown-it` `html:false` + DOMPurify; code block monospace), input prompt + tombol Kirim (menyimpan pesan pengguna; balasan AI berlabel jelas "Fitur AI aktif setelah provider dikonfigurasi (sesi 12–14)" — bukan respons palsu), selector provider/model/agent dinonaktifkan dengan tooltip alasan sampai sesi_12.
   - Kanan: tab **Decisions** (daftar per status; buat/edit; setujui; kunci; buka kunci dengan dialog konfirmasi; bandingkan 2+ decision; hapus), **Modules**, **Diagram**, **Export** (Markdown/JSON).
   - Indikator `LOCKED` mencolok pada decision terkunci; field terkunci read-only.
   - i18n penuh.
5. **Test**
   - Go: index + FTS search per proyek (tidak bocor lintas proyek), reindex; file_index refresh; decision code urut, lock menolak update, unlock + audit, compare diff, export markdown berisi decision locked.
   - FE: markdown tersanitasi (script di input → tidak tereksekusi), panel decisions lock state, compare modal.
   - E2E: buat proyek → tambah decision → lock → coba edit ditolak → export menghasilkan markdown.

## Acceptance Criteria (AC-004)

- Diskusi tersimpan; keputusan dibuat, disetujui, dikunci; keputusan locked tidak dapat diedit tanpa unlock eksplisit; unlock tercatat di audit log.
- Pencarian knowledge berfungsi (FTS5) dan terisolasi per proyek.
- Export arsitektur Markdown/JSON valid.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Balasan AI di chat & ekstraksi decision otomatis (sesi_14); diagram render mermaid interaktif (cukup source + preview teks/placeholder berlabel).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
