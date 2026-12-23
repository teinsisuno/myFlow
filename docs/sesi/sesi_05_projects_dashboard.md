# Sesi 05 — Multi-Project, Workspace Folder, Dashboard & E2E Infrastructure

| Field | Nilai |
|---|---|
| Session ID | 05 |
| Phase | Phase 1 — Core Application |
| Prasyarat | Sesi 04 `DONE` |
| Lingkup | CRUD proyek, template, folder workspace, autosave, dashboard deterministik, single-instance, Playwright |

## Tujuan

Pengguna dapat membuat dan mengelola banyak proyek dengan template dan folder workspace, melihat dashboard yang dihitung dari data nyata, dan aplikasi memakai single-instance lock. Plus infrastruktur E2E Playwright.

## Baca dulu

- `docs/petunjuk3.md` §4.2, §7.5, §8, §11.4, §18 AC-002, §19
- `internal/db`, `app.go`, `frontend/src/components/layout/`

## Lingkup Pekerjaan

1. **`internal/projects`**
   - Model & service: `List` (aktif/arsip, exclude soft-deleted), `Get`, `Create(ProjectInput{name, description, templateKey, folderMode})`, `Update`, `Duplicate`, `Archive`, `Restore`, `SoftDelete`, `Purge` (hard delete + konfirmasi; seluruh anak ter-cascade).
   - **Template** (`project_templates` di-seed idempoten saat migrasi/startup): Blank Project, Web Application, Admin Dashboard, SaaS Application, REST API, Full-stack Application. Template berisi metadata tidak memaksa stack (stack = catatan awal di project_settings). CRUD template pengguna (simpan proyek sebagai template, hapus).
   - **Folder workspace** (`project_folders`): `CreateFolder` (buat folder baru + struktur minimal, gagal bila sudah ada/konflik), `ConnectFolder` (validasi path: ada, directory, bukan root drive, bukan di dalam data dir MyFlow, bukan system dir; symlink di-resolve `EvalSymlinks`; UNC/network drive → izinkan baca dengan flag peringatan `isNetwork=true`), `ChangeFolder`, `DetachFolder`. Path disimpan absolut.
   - **Deteksi perubahan eksternal**: `ScanFolder(projectID)` → snapshot `file_index` (walk relatif, exclude `.git`, `node_modules`, `dist`, `build/bin`; hash sha256; max file 2 MB; tidak mengikuti symlink keluar workspace) → ringkasan `{files, changed, added, removed}`.
   - Setting proyek via `project_settings`.
   - Audit log untuk create/delete/purge/archive/folder attach.
2. **Bindings** (semua di guard auth): `ProjectsList`, `ProjectGet`, `ProjectCreate`, `ProjectUpdate`, `ProjectArchive`, `ProjectRestore`, `ProjectDelete`, `ProjectPurge`, `ProjectDuplicate`, `ProjectsTemplates`, `ProjectTemplateSave`, `ProjectFolderConnect`, `ProjectFolderCreate`, `ProjectFolderDetach`, `ProjectFolderScan`.
3. **Single-instance lock** (`main.go`): named mutex `Local\MyFlow.SingleInstance` via `golang.org/x/sys/windows`; bila sudah ada instance → tampilkan pesan singkat (MessageBox) dan keluar dengan kode 0.
4. **Frontend**
   - `stores/project.ts`: daftar proyek, proyek aktif (persist `ui.last_project_id` di `app_settings`), refresh; header `ProjectSwitcher.vue`: dropdown ganti proyek, daftar proyek (aktif/arsip), tombol "Proyek Baru" → modal/dialog pembuatan (nama, deskripsi, template, folder: Buat Baru / Hubungkan Folder / Nanti Saja), aksi arsip/pulihkan/hapus/ganduplikasi di halaman proyek.
   - `views/DashboardView.vue` (menggantikan placeholder): widget nyata dari binding `DashboardSummary(projectId)`:
     - Active Projects, Overall Progress (rumus §4.2, diimplementasikan di Go + unit test), Architecture Status, Design System Status, UI/UX Status, Backend Status, AI Agent Status, Git Status, Recent Activities (dari `audit_logs`), Open Issues (`debug_logs` status open).
     - Data kosong → empty state jujur; proyek belum dipilih → ajakan memilih/membuat proyek.
   - `composeAutosave`/`useAutosave` (debounce 800ms, status `menyimpan|tersimpan|gagal`, flush saat unmount) — dipakai mulai sesi_06.
   - Semua teks lewat i18n.
5. **Test**
   - Go: CRUD proyek, isolasi data antarproyek (list/get proyek lain gagal), soft delete/restore/purge cascade, template seed, validasi folder (path tidak ada, di dalam data dir, symlink escape, network path flag), scan folder menghitung changed/added/removed, rumus progress (berbagai kondisi).
   - FE unit: ProjectSwitcher, DashboardView empty state, autosave composable (timer palsu).
   - **E2E Playwright** (`frontend/e2e/`): config menjalankan Vite dev server (port 5173) dan meng-inject mock `window.go` di `addInitScript` (mock auth terautentikasi + binding proyek). Skenario: buka dashboard tanpa proyek → buat proyek → proyek muncul di switcher → dashboard menampilkan progress nyata dari mock. Tambahkan `npm run test:e2e` dan jalankan di `verify.ps1` (bila Chromium Playwright tersedia; dokumentasikan `npx playwright install chromium`).
6. **Dokumentasi**: perbarui `docs/architecture.md` (alur project & folder) dan `docs/development.md` (cara E2E).

## Acceptance Criteria (AC-002)

- Buat, buka, arsipkan, pulihkan, gandakan, hapus proyek bekerja; data antarproyek tidak tercampur.
- Template tersedia dan dapat dipakai; folder workspace tervalidasi.
- Dashboard menampilkan nilai aktual (bukan dummy); progress deterministik.
- Dua instance aplikasi tidak berjalan bersamaan.
- Test Go, Vitest, Playwright lulus; `scripts/verify.ps1` lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Isi fitur tiap menu (sesi_06+); import/export proyek (sesi_18).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
