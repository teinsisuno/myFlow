# Sesi 15 — Git Integration & MyFlow Versioning

| Field | Nilai |
|---|---|
| Session ID | 15 |
| Phase | Phase 7 — Git & Versioning (dimajukan sebelum Coding Agent) |
| Prasyarat | Sesi 14 `DONE` |
| Lingkup | Git CLI integration, hardening path, branch/diff/commit protection, snapshot proyek, diff & rollback |

## Tujuan

Integrasi Git inti berfungsi penuh melalui `git` CLI dengan proteksi perubahan pengguna, dan MyFlow Versioning (snapshot spesifikasi, diff, restore, rollback) bekerja. Ini adalah jaring pengaman sebelum Coding Agent menulis file.

## Baca dulu

- `docs/petunjuk3.md` §7.5, §8.3, §9, §18 AC-010, AC-013 (bagian versioning)
- `internal/ai/permissions` (L4 `git.history`), `internal/audit`, `internal/debugx`

## Lingkup Pekerjaan

1. **`internal/gitx`** (exec `git -C <workspace>`, tanpa shell; argumen array; timeout; `cmd.Env` aman `GIT_TERMINAL_PROMPT=0`; output diparse; error dinormalisasi `MF-GIT-*`)
   - `Detect(workspacePath)` (`.git` ada atau parent? hanya root workspace), `Init(path)` (main branch `main`), `Status` (branch, ahead/behind, staged/unstaged/untracked, clean), `CurrentBranch`, `ListBranches`, `CreateBranch(name)`, `Checkout(name)` (tolak bila working tree kotor kecuali force eksplisit), `ListCommits(limit, ref)`, `Diff(ref?, staged?, path?)` (unified), `Stage(paths)`, `Unstage(paths)`, `Commit(message)` (identitas user Git dari config; gagal jelas bila belum di-set), `Revert(commitHash)` (lewat approval), `CreateTag`, `Merge(branch, strategy)`, `DetectConflicts` (unmerged paths), `AheadBehind`.
   - Validasi nama branch/tag (`git check-ref-format` atau regex aman); **larang** force push/reset --hard/clean -fd di API v1; tidak ada push otomatis di v1 (hanya status/fetch? tanpa remote ops kecuali `git fetch` opsional — nyatakan out of scope push).
   - Sinkron tabel `git_repositories`, `git_branches`, `git_commits` (cache metadata, bukan pengganti Git).
   - **Proteksi**: `EnsureCleanForAgent(taskID)` — bila ada perubahan user belum di-commit, tolak membuat branch yang meng-overwrite; `CreateTaskBranch(taskID)` → `myflow/task-{taskID}` hanya dari working tree bersih (atau stash eksplisit dengan persetujuan); commit hanya atas persetujuan pengguna.
2. **`internal/versioning`** (MyFlow Versioning)
   - `CreateSnapshot(projectID, note)` — snapshot JSON seluruh entitas spesifikasi proyek (idea, requirements, stories, AC, decisions, modules, tokens, components, pages/nodes/states/interactions, endpoints, bindings, schemas, validation rules, requirement docs) ke `project_snapshots` (hash, note, author, created_at, app_version).
   - `ListSnapshots`, `GetSnapshot`, `DiffSnapshots(a, b)` → `version_changes` per entitas (added/removed/changed, ringkasan field), `RestoreSnapshot(id)` — buat snapshot pre-restore dulu, lalu tulis ulang entitas dalam transaksi; catat audit log; butuh konfirmasi (protected action — gunakan approval engine).
   - Auto-snapshot ringan sebelum perubahan besar via AI? Opsional; wajib: snapshot manual + otomatis saat restore.
   - Halaman & komponen sudah punya versi sendiri (sesi_08/09); snapshot mereferensikan versi terkini.
3. **Bindings**: `GitDetect`, `GitInit`, `GitStatus`, `GitBranches`, `GitBranchCreate`, `GitCheckout`, `GitCommits`, `GitDiff`, `GitStage`, `GitCommit`, `GitRevert`, `GitTagCreate`, `GitMerge`, `GitConflicts`, `SnapshotsList`, `SnapshotCreate`, `SnapshotGet`, `SnapshotDiff`, `SnapshotRestore`.
4. **Frontend**
   - Panel/komponen **Git** (di Dashboard widget Git Status + dialog Git di Header/ProjectSwitcher atau halaman detail proyek): status ringkas, daftar perubahan dengan diff viewer (unified, monospace, coloring tambah/hapus), staging, commit message, riwayat commit, branch (buat/pindah/merge dengan peringatan konflik), revert & tag dengan konfirmasi.
   - Panel **Versi Proyek** (di Settings proyek atau tombol di header): daftar snapshot, buat snapshot + catatan, lihat diff antar snapshot (pilih 2), restore dengan konfirmasi + preview perubahan.
   - i18n; loading/empty/error; konflik Git ditampilkan jelas (daftar file konflik), tidak pernah auto-resolve.
5. **Test**
   - Go dengan repo git temp nyata (`git init`): detect/init, status clean/dirty, stage/commit, branch create/checkout (tolak dirty), diff, commits, merge konflik terdeteksi, revert via approval, nama branch tidak valid ditolak, perubahan user tidak hilang, argumen injeksi (`--upload-pack`, `-c`, `;`) tidak dieksekusi sebagai shell.
   - Versioning: snapshot hash deterministik; diff a↔b; restore mengembalikan data persis + membuat snapshot pre-restore; transaksi rollback bila gagal; audit log.
   - FE: diff viewer, panel konflik, dialog konfirmasi restore.
   - E2E: mock bridge — status repo, diff tampil, commit, snapshot restore.

## Acceptance Criteria (AC-010, AC-013 bagian versioning)

- Repository dideteksi; diff ditampilkan; branch `myflow/task-{id}`; commit dilakukan; perubahan pengguna belum di-commit dilindungi; merge conflict terdeteksi; tidak ada operasi destruktif otomatis.
- Snapshot dibuat, diff dilihat, rollback/restore bekerja dan data tidak rusak.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Push/pull remote, force operation, manajemen kredensial Git (v1 manual di luar app).
- Pemakaian Git oleh Coding Agent (sesi_16).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
