# Sesi 16 — Task Contract & Native Coding Agent

| Field | Nilai |
|---|---|
| Session ID | 16 |
| Phase | Phase 6 — Coding Agent Integration |
| Prasyarat | Sesi 15 `DONE` |
| Lingkup | ExecutionEngine interface + Task Contract, Native Agent (planner, file ops, terminal, test runner, git), approval flow, execution logs, crash recovery, halaman Agent/Tasks |

## Tujuan

Native Agent internal menjalankan tugas coding nyata di workspace proyek dengan kontrol penuh Permission Engine: merencanakan langkah, membaca/menulis file, menjalankan perintah allowlist, menjalankan test, dan melaporkan perubahan — semua tercatat, dapat di-approve, dibatalkan, dan dilindungi Git.

## Baca dulu

- `docs/petunjuk3.md` §5.5, §6, §7, §9.1, §9.2, §13.3, §18 AC-011
- `internal/ai` (providers, context, validator, tasks, permissions), `internal/gitx`, `internal/versioning`

## Lingkup Pekerjaan

1. **Kontrak engine (`internal/agent`)**
   - `ExecutionEngine` interface (§5.5) + tipe `TaskRequest`, `TaskHandle`, `Capabilities`, `Event` (callback ke Task Manager: `task.status`, `task.log`, `tool.activity`, `file.change`, `approval.request`, `usage`).
   - Registry engine (`native` tersedia; `opencode` didaftarkan sesi_17).
2. **Native Agent (`internal/agent/native`)**
   - **Tool layer** (semua lewat `permissions.Authorize` sebelum eksekusi; setiap tool call → event `tool.activity` + audit):
     - `fs.read` (L1): baca file dalam workspace (batas ukuran 512 KB, baris bernomor, path validation §7.5).
     - `fs.list`/`fs.search` (L1): daftar file, pencarian teks sederhana (exclude `.git`, `node_modules`).
     - `fs.write` (L2): tulis/edit file (create/update, diff dicatat sebagai `changed_files`).
     - `fs.delete` (L4 → approval).
     - `terminal.exec` (L3 bila cocok allowlist, selain itu L4 approval): eksekusi via `exec.CommandContext` **tanpa shell** untuk allowlist (`git`, `go`, `npm`, `npx`, `node`, `wails` + argumen yang di-parse); timeout default 120 detik; output stdout/stderr dibatasi & di-stream ke log; cwd = workspace; env minimal.
     - `test.run` (L3): deteksi perintah test proyek (`npm test`/`go test ./...`/`npx vitest run`) via allowlist — hasil ke `test_runs`/`test_results`.
     - `git.status/diff/commit` melalui `gitx` (commit butuh approval pengguna).
   - **Planner & loop**: `agent_plan.schema.json` — LLM menghasilkan rencana langkah (id, title, tool, args, rationale, expected result); eksekusi berurutan; setiap langkah memperbarui `ai_tasks` events; setelah aksi mengubah file → tampilkan ringkasan diff; batas iterasi (configurable, default 20) & batas token; error → retry terbatas atau task `failed` dengan pesan jelas; cancel kapan pun menghentikan proses & tool.
   - **Approval**: bila `Authorize` mengembalikan `NeedsApproval` → task status `waiting_approval`, event `approval.request`, tunggu `PermissionEngine` decision (approve/deny/expire) → lanjut/gagal; approval untuk aksi berbeda hash ditolak.
   - **Laporan**: `final_summary` (apa yang diubah, file, test, sisa masalah); changed files dari nyata; `input_context_hash`; `context_json`; semua tercatat di `ai_tasks`/`ai_task_events`/`approvals`/`audit_logs`.
   - **Git guidance**: sebelum task mengubah file, UI menawarkan `CreateTaskBranch(taskID)` (dari sesi_15); agent tidak pernah membuat commit tanpa approval.
   - **Crash recovery**: task `running` → `interrupted` (engine sesi_13); proses anak yang masih hidup dihentikan saat shutdown (`Kill` job object/process group — pastikan child ikut berhenti).
3. **Task Coordinator**: `StartAgentTask(projectID, AgentTaskInput{instruction, permissionLevel, engineId, providerId, modelId})` → buat `ai_tasks` + context compile → jalankan engine di worker; **engine default `native`**; OpenCode hanya bila feature flag aktif & engine tersedia.
4. **Bindings**: `AgentTaskStart`, `AgentEnginesList` (capabilities jujur), `AgentTaskEvents` (atau event subscribe), perluas `TasksList/TaskGet` dengan detail tool activity, changed files, test results.
5. **Frontend**
   - **Agent Console** (komponen `components/agent/AgentConsole.vue` + halaman/panel `views/AgentView.vue`, juga tombol di Workspace/Dashboard): pilih proyek & agent (Native), tulis instruksi, level permission (L1/L2/L3), mulai task → timeline real-time: status, log, tool activity, diff per file, approval request (inline Setujui/Tolak), hasil test, summary akhir; tombol Cancel; riwayat task.
   - Approval di Activity Panel & Agent Console konsisten (satu store).
   - Bila OpenCode belum diaktifkan → tidak muncul / berlabel unavailable (jujur).
   - i18n; semua state.
6. **Test**
   - Go: planner dengan mock provider (fixture rencana); eksekusi tool di workspace temp nyata (read/write/list/search/delete via approval); terminal exec allowlist vs approval, injeksi shell `&&`, `;`, `|`, `$()` ditolak/aman; path traversal & symlink keluar workspace ditolak; cancel; approval deny → task gagal dengan alasan; batas iterasi; git branch sebelum task; crash recovery; changed files & test results tercatat.
   - FE: AgentConsole timeline, approval inline, state error/cancel.
   - E2E (mock bridge): mulai task → approval muncul → setujui → hasil sukses tampil; tolak → gagal.

## Acceptance Criteria (AC-011)

- Agent menerima Task Contract + context; semua tool call melalui Permission Engine (default deny); L4 minta approval; task state machine, cancel, crash recovery, execution log bekerja dengan data nyata.
- Tidak ada eksekusi shell bebas; injeksi perintah dan path escape ditolak.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- OpenCode adapter & MCP (sesi_17); signing/installer (sesi_19).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
