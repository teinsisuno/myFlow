# Sesi 06 — The Idea & Requirements

| Field | Nilai |
|---|---|
| Session ID | 06 |
| Phase | Phase 2 — Project Knowledge |
| Prasyarat | Sesi 05 `DONE` |
| Lingkup | The Idea 4 field + autosave, requirements, user stories, acceptance criteria, status approval |

## Tujuan

Menu **The Idea** berfungsi penuh untuk menyimpan gagasan proyek dengan autosave, dan pengguna dapat mengelola requirements, user stories, serta acceptance criteria berstatus draft → approved. Struktur data siap menerima draft AI di sesi_14.

## Baca dulu

- `docs/petunjuk3.md` §4.3, §11.3, §11.4, §18 AC-003
- `internal/db`, `internal/projects`, `composeAutosave`

## Lingkup Pekerjaan

1. **`internal/idea`**
   - `project_ideas`: `GetIdea(projectID)`, `SaveIdea(projectID, IdeaInput)` upsert. Field wajib: `what_to_build`, `problem`, `solution`, `expected_outcome` (trim; field wajib boleh kosong saat draft autosave, tetapi status `complete` dihitung bila keempatnya non-kosong). Field tambahan: `description`, `target_users`, `business_objectives`, `scope`, `out_of_scope`, `constraints`, `assumptions`, `risks`, `functional_requirements`, `non_functional_requirements`.
   - `requirements` CRUD: `{id, title, description, kind: functional|nonfunctional|constraint|assumption|risk|scope, status: draft|approved|rejected|superseded, source: user|ai, version}`; edit → version+1; transisi status tervalidasi (draft→approved/rejected; approved→superseded; rejected→draft); setiap transisi audit log. **Draft dari AI tidak otomatis approved.**
   - `user_stories` CRUD (`as_a`, `i_want`, `so_that`, priority, status) dan `acceptance_criteria` CRUD (`given`, `when`, `then`, status) terhubung ke requirement/story (`requirement_id`/`story_id` nullable, minimal salah satu atau berdiri sendiri).
   - Binding: `IdeaGet`, `IdeaSave`, `RequirementsList/Create/Update/SetStatus/Delete`, `UserStoriesList/Create/Update/Delete`, `AcceptanceCriteriaList/Create/Update/Delete` — semua di guard auth + filter proyek.
2. **Frontend — `views/IdeaView.vue`**
   - Grid 2×2 empat textarea besar berlabel pertanyaan (Apa yang ingin dibangun? Masalah apa yang dihadapi? Solusi yang diinginkan? Gambaran hasil yang diharapkan?) + panel field tambahan (collapsible).
   - Autosave debounce 800ms via komponen autosave dari sesi_05; indikator status; tombol "Simpan" eksplisit; peringatan bila ada field wajib kosong (bukan blocking autosave).
   - Tab/panel "Requirements": daftar requirement dengan badge status & sumber; form tambah/edit; tombol Setujui/Tolak untuk draft; filter status/kind.
   - Tab "User Stories" dan "Acceptance Criteria" dengan CRUD dan relasi.
   - Area AI (Analyze/Refine/Generate) **belum ditampilkan sebagai tombol aktif**; tampilkan catatan "Fitur AI tersedia setelah provider dikonfigurasi (sesi 12–14)".
   - i18n penuh.
3. **Test**
   - Go: upsert idea; persist 4 field; validasi; requirement versioning & transisi status; draft AI tidak menjadi approved tanpa aksi; AC/story relasi; isolasi proyek.
   - FE: autosave IdeaView (debounce palsu), badge status, aksi approve/reject.
   - E2E: buat proyek → isi 4 field → reload halaman (mock) → data tersimpan tampil.

## Acceptance Criteria (AC-003)

- Empat field utama tersedia; autosave bekerja; data bertahan setelah restart.
- Requirement/story/AC dapat dibuat, diedit, disetujui; draft tidak otomatis resmi.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Pemanggilan AI (sesi_14); export requirement (sesi_18).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
