# Sesi 13 — AI Task Engine, Permission Engine & Approvals

| Field | Nilai |
|---|---|
| Session ID | 13 |
| Phase | Phase 5 — AI Intelligence Layer (2/3) |
| Prasyarat | Sesi 12 `DONE` |
| Lingkup | Task engine + state machine, antrian per proyek, cancel, crash recovery, Permission Engine, approvals, usage tracking, Activity/Approval panel |

## Tujuan

Infrastruktur eksekusi AI: setiap pekerjaan AI adalah task dengan state machine, event, usage, dan pembatalan; setiap aksi berisiko melewati Permission Engine di Go dan approval pengguna. Activity & Approval Panel di header terhubung ke data nyata.

## Baca dulu

- `docs/petunjuk3.md` §5.5 (Task Contract), §6, §7.1, §7.2, §7.4, §14.4, §18 AC-011
- `internal/ai` (sesi_12), `internal/debugx`

## Lingkup Pekerjaan

1. **`internal/ai/tasks` (Task Engine)**
   - Model `ai_tasks` (kolom §11.3: id, project_id, agent_id, engine: `native|opencode|assistant`, permission_level, status, instruction, context_hash, context_json, input_summary, changed_files_json, command_history_json, test_results_json, final_summary, timestamps, error_json).
   - State machine: `queued → running → (waiting_approval → running)* → completed | failed | cancelled`; `interrupted` untuk task aktif saat crash; transisi ilegal ditolak. Event setiap transisi & aktivitas → `ai_task_events` (seq, type, payload_json, created_at).
   - Manager: antrian per proyek; **maks 1 task `running` per proyek**; task lain `queued` FIFO; goroutine worker dengan panic recovery → task `failed` + `debug_logs`; `context.Context` cancel; `CancelTask`; subscribe event untuk UI (Wails Events emit `task:update` + list binding).
   - **Crash recovery**: `RecoverInterrupted(ctx)` saat startup menandai `running`/`waiting_approval` → `interrupted`; approval `pending` milik task tsb → `expired`.
   - Retensi: `ListTasks(projectID, filter)`, `GetTask(id)` (events, changed files, approvals), `CleanupOld`.
   - Sub-task runner: `RunAssistantTask(ctx, TaskSpec{ProjectID, Type, Instruction, NodeKey?, PageID?, ProviderID, ModelID})`: compile context → `GenerateStructured` → hasil dikembalikan ke pemanggil (dipakai sesi_14); usage dicatat (`ai_usage_records`: provider, model, prompt_tokens, completion_tokens, cost, task_id).
2. **`internal/ai/permissions` (Permission Engine — single choke point)**
   - `Level` enum: `L1_READ, L2_WRITE, L3_EXECUTE, L4_PROTECTED`. `Action{Type, ProjectID, TaskID, Target, Params}`; klasifikasi per action type: `fs.read`→L1, `fs.write`→L2, `terminal.exec`→L3 (bila cocok allowlist) / L4 (bila tidak), `fs.delete`, `db.schema_change`, `decision.unlock`, `git.history`, `backup.restore`, `integration.enable`→L4, dst.
   - `Authorize(ctx, Action) (Decision{Allowed bool, NeedsApproval bool, ApprovalID string, Reason string, Error *apperr.Error})`:
     - allowlist terminal (`project_settings.terminal_allowlist` / global `app_settings.agent.allowlist`, format: perintah exact atau prefix `npm test:*`; match aman tanpa shell expansion);
     - policy per proyek (`project_settings.agent_policy`: max auto level default L2, L3 hanya allowlist, L4 selalu approval);
     - L4 / non-allowlist → buat baris `approvals` (status pending, action_hash = SHA-256 canonical action, expires_at default +15 menit), emit event `approval:new` ke UI, tunggu keputusan (context cancel aware) → approved/denied/expired.
   - `Decide(ctx, approvalID, approve bool, note)` — hanya untuk approval pending & belum kedaluwarsa; audit log; `CheckApproved(action)` memverifikasi hash identik + belum expired + sudah approved; approval sekali pakai.
   - `ExpireStale(ctx)`.
   - Semua method mencatat `audit_logs` untuk keputusan penting. Unit test lengkap policy, allowlist (termasuk upaya injeksi `&&`, `;`, pipe), expiry, reuse.
3. **Bindings**: `TasksList`, `TaskGet`, `TaskCancel`, `ApprovalsPendingList`, `ApprovalDecide`, `ApprovalsHistoryList`, `AgentPolicyGet/Set`, `TerminalAllowlistGet/Set` (protected/settings), `AiUsageSummary(projectID)`.
4. **Frontend**
   - `stores/tasks.ts`: subscribe event `task:update` & `approval:new`, state reaktif; `ActivityPanel.vue` terhubung nyata: daftar task (status badge, waktu, ringkasan, tombol Cancel untuk queued/running), daftar approval menunggu (aksi, target, level, detail JSON, tombol Setujui/Tolak dengan konfirmasi), riwayat approval & task.
   - Settings → **Agent & Permission**: max auto level, daftar allowlist terminal (tambah/hapus dengan validasi format), catatan bahwa L4 selalu approval.
   - Badge di Header: jumlah task berjalan + approval menunggu.
   - i18n; state loading/empty/error.
5. **Test**
   - State machine (semua transisi legal/ilegal), antrian 1 running per proyek, cancel, panic recovery, recovery `interrupted` + approval expire.
   - Permission: matriks action→level, allowlist exact/prefix & injeksi ditolak, approval approve/deny/expire/reuse/different-hash, audit log.
   - Usage record tersimpan.
   - FE: ActivityPanel dengan mock store (task cancel, approve/tolak).

## Acceptance Criteria (AC-011 bagian infrastruktur)

- Task punya state machine & event konsisten; antrian, cancel, crash recovery bekerja.
- Semua keputusan permission berasal dari Permission Engine; L4 selalu minta approval; approval sekali pakai, berbasis hash, kedaluwarsa.
- Activity & Approval Panel menampilkan data nyata; keputusan pengguna tercatat di audit log.
- `scripts/verify.ps1` lulus.

## Verifikasi

```
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Pemanggilan task dari fitur menu (sesi_14); tool agent filesystem/terminal nyata (sesi_16).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
