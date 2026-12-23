# Sesi 14 — AI Features di Menu 2–5 & AI Fix Workflow

| Field | Nilai |
|---|---|
| Session ID | 14 |
| Phase | Phase 5 — AI Intelligence Layer (3/3) |
| Prasyarat | Sesi 13 `DONE` |
| Lingkup | Integrasi AI ke The Idea, Architecture, Design System, UI/UX, Backend Wiring + draft/approval + AI fix workflow |

## Tujuan

Fitur AI yang dijanjikan PRD aktif di lima menu: analisis ide, draft requirement, diskusi & ekstraksi keputusan arsitektur, revisi token/komponen desain, generate/modifikasi halaman UI dengan `data-myflow-id` yang dipertahankan, draft binding backend, dan alur perbaikan error. Semua hasil AI tampil sebagai usulan yang harus disetujui pengguna sebelum menjadi data resmi.

## Baca dulu

- `docs/petunjuk3.md` §4.3–§4.7, §5.2–§5.5, §6, §14.3, §18 AC-003/AC-006/AC-009
- `internal/ai` (sesi_12/13), `internal/idea`, `internal/architecture`, `internal/design`, `internal/uiux`, `internal/backend`, `internal/debugx`

## Lingkup Pekerjaan

1. **Pola umum usulan AI (proposal)**
   - Semua task asisten dibuat via Task Manager (`engine: assistant`) → status task & usage terlihat di Activity Panel; UI menampilkan loading/streaming/error.
   - Output tervalidasi (schema + referensi) → ditampilkan sebagai **Usulan** (preview/diff) → pengguna **Setujui / Tolak / Edit** → baru dipersist sebagai data resmi (status `approved` / binding `draft` tetap draft sampai disetujui). Hasil invalid tidak pernah ditawarkan untuk disetujui (tampilkan raw + error validator).
   - Pemilihan provider/model dari Settings proyek; bila belum ada provider → tombol AI menampilkan state "Belum ada provider AI terkonfigurasi" dengan tautan ke Settings (bukan error mentah).
2. **The Idea (`IdeaView`)**
   - Tombol: Analyze Idea, Refine Requirement, Detect Missing Requirements, Generate User Stories, Generate Acceptance Criteria, Generate Requirement Document.
   - Schemas: `requirement_draft.schema.json` (requirements[], user_stories[], acceptance_criteria[], missing[], risks[]). Draft masuk `requirements` dengan `source: ai, status: draft` + tampil di panel "Usulan AI" dengan tombol Setujui/Tolak per item. Generate Requirement Document → preview markdown (bisa diekspor nanti).
3. **Architecture (`ArchitectureView`)**
   - Chat aktif: kirim pesan → task assistant dengan context proyek → balasan streaming (markdown tersanitasi, bahasa pengguna) disimpan `architecture_chats` role assistant.
   - Ekstraksi keputusan: tombol "Jadikan Keputusan" pada pesan atau otomatis usulan dari `decision_extraction.schema.json` (title, description, rationale, alternatives) → form decision `draft` untuk dikonfirmasi pengguna. AI tidak bisa membuat/mengubah `locked`.
   - Generate Architecture Diagram → mermaid source usulan (preview teks/placeholder; tidak mengeksekusi script).
4. **Design System (`DesignSystemView`)**
   - Textarea instruksi perubahan aktif: `design_tokens_patch.schema.json` → usulan patch token/komponen (diff sebelum/sesudah) → Setujui → terapkan + versi baru; Tolak → tidak ada perubahan. ID komponen `component_key` tidak boleh berubah; validator menolak perubahan key.
5. **UI/UX (`UiUxView`)**
   - Generate page HTML dari deskripsi + design token + komponen (`ui_page_generation.schema.json`: `{html, notes}`) dan Modify node/halaman dengan instruksi.
   - Sebelum disimpan: HTML hasil melewati **rekonsiliasi §6**; bila output menghilangkan ID lama tanpa izin → retry validator (maks 2×) lalu tampilkan error; key baru ditetapkan sistem. Preview usulan di kanvas sandbox sebelum Setujui.
   - UX suggestion: tombol "Usulkan UX Flow/State" mengisi usulan `ui_states`/`interactions` yang harus disetujui.
6. **Backend Wiring (`BackendWiringView`)**
   - Tombol "Usulkan Binding dengan AI": dari node terpilih + konteks halaman → `binding_draft.schema.json` (method, route, payload, validation rules, table/columns, response schema, error handling) → drawer menampilkan usulan → pengguna setujui/edit → tersimpan sebagai binding `draft`; binding/route/kolom `locked` tidak pernah diubah AI.
7. **AI Fix Workflow (dari DEBUG panel sesi_10 & error backend)**
   - Pilih error → "Perbaiki dengan AI": context report (error + node + spec + binding + source terkait) → `error_fix.schema.json` (analysis, root_cause, proposed_changes[{file, description, diff?}], verification_steps) → tampilkan analisis & rencana; untuk perubahan file nyata delegasikan ke Native Agent (sesi_16) atau tampilkan instruksi bila belum tersedia (jujur); setelah verifikasi (test/error hilang) pengguna/gate yang menandai resolved — AI tidak pernah auto-resolve.
8. **Hooks/index**: hasil approval meng-update knowledge index, audit log mencatat siapa menyetujui usulan AI.
9. **Test**
   - Go: tiap fitur dengan mock provider (respons fixture valid & invalid): draft tidak pernah auto-approved; validasi schema menolak; node key preserved/ditolak; locked decision/binding tidak berubah; usage & task events tercatat; provider belum ada → error terstruktur.
   - FE: komponen `AiProposalPanel`/diff preview approve/reject; tombol AI disabled state saat tanpa provider; streaming render aman (markdown tersanitasi).
   - E2E (mock bridge/provider): The Idea Generate → usulan muncul → setujui → requirement approved; Architecture kirim pesan → balasan muncul; Design System instruksi → diff → setujui → versi baru; UI generate → preview muncul → setujui → halaman tersimpan dengan key valid.

## Acceptance Criteria

- Semua hasil AI di menu 2–5 menunggu persetujuan; yang ditolak/tidak valid tidak mengubah data resmi.
- AI tidak dapat mengubah keputusan/binding/route/kolom locked atau ID node tanpa izin.
- Streaming & error state bekerja; task dan usage tercatat di Activity Panel.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Perubahan file workspace nyata oleh agent (sesi_16); tes terhadap API provider nyata (manual, bukan CI).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
