# Sesi 12 — AI Providers, JSON Schema Contracts, Context Compiler & Response Validator

| Field | Nilai |
|---|---|
| Session ID | 12 |
| Phase | Phase 5 — AI Intelligence Layer (1/3) |
| Prasyarat | Sesi 11 `DONE` |
| Lingkup | Provider adapters, API key DPAPI, model config, JSON Schema + generate TS, Context Compiler, Response Validator, tab Settings AI |

## Tujuan

Lapisan AI dasar: provider (OpenAI, Anthropic, DeepSeek, OpenRouter, Ollama) dapat dikonfigurasi dengan key terenkripsi, diuji koneksinya, dipanggil dengan streaming/structured output; Context Compiler menyusun konteks JSON kanonik ber-hash dengan budget & prioritas; Response Validator memvalidasi output AI terhadap JSON Schema dengan retry terbatas. Belum ada task/feature UI yang memanggil AI.

## Baca dulu

- `docs/petunjuk3.md` §5.2, §5.3, §5.4, §3.5, §13.3, §18 AC-008, AC-009
- `internal/secure`, `internal/db`, `app_settings`

## Lingkup Pekerjaan

1. **`internal/ai/schemas/`** (SSOT kontrak AI, JSON Schema 2020-12)
   - `context.schema.json` (§5.2), `requirement_draft.schema.json`, `decision_extraction.schema.json`, `design_tokens_patch.schema.json`, `ui_page_generation.schema.json`, `binding_draft.schema.json`, `error_fix.schema.json`, `agent_plan.schema.json` — minimal field sesuai kebutuhan sesi_14/16, tambah seiring perlu.
   - Script `scripts/gen-contracts.mjs` (devDependency `json-schema-to-typescript`) → `frontend/src/generated/contracts/*.ts`; `npm run gen:contracts`; hasil di-commit; test CI memastikan sinkron (generate ulang → diff kosong).
2. **`internal/ai/providers`**
   - Interface `Provider`: `ID()`, `ChatStream(ctx, ChatRequest, emit func(Chunk) error) (*ChatResult, error)` (menghasilkan delta teks + usage), `TestConnection(ctx) error`; `ModelLister` opsional.
   - Adapter:
     - `openai_compat` (dipakai OpenAI, DeepSeek, OpenRouter dengan base URL default & header masing-masing): `/chat/completions`, SSE `data:` parsing, `response_format` json_schema bila `supports_json_schema`, `stream_options.include_usage`.
     - `anthropic`: `/v1/messages`, SSE events, system prompt terpisah, usage.
     - `ollama`: `/api/chat` NDJSON, `format: <schema>` untuk structured output, `/api/tags` untuk daftar model.
   - Timeout (default 120s, configurable), retry backoff untuk 429/5xx/timeout transient (maks 2), error dinormalisasi `MF-AI-*` (auth 401, rate 429, timeout, upstram, invalid response), batas ukuran respons.
   - **Base URL dapat dikonfigurasi** (wajib untuk test mock server & endpoint compatible).
3. **`internal/ai` service konfigurasi**
   - `ai_providers` CRUD: kind, name, base_url, api_key (input → `secure.Protect` → `api_key_enc`; **tidak pernah dikembalikan**; response hanya `has_key`), extra_json; `ClearKey`.
   - `ai_models` CRUD: provider_id, model_id, display_name, context_budget (default 16000), max_output_tokens, supports_json_schema, cost_json.
   - `TestProvider(ctx, providerID)` → hasil jujur (ok/latency/pesan error); `ListProviderModels` (bila didukung).
   - Usage & health tersimpan (`ai_providers.health_json`, `last_tested_at`).
4. **`internal/ai/context` — Context Compiler**
   - `Compile(ctx, CompileRequest{ProjectID, TaskType, Instruction, NodeKey?, PageID?, Language, MaxTokens?}) (*Context, error)`.
   - Mengumpulkan dari service nyata: project, idea/requirements approved, decisions (locked ditandai), tokens, UI page/node terpilih + relasi, bindings, validation rules, acceptance criteria, source files relevan (via `file_index` + baca file terkait halaman/node, batasi ukuran, hash isi), git status (bila repo ada — lewat helper minimal `git status --porcelain`; integrasi penuh sesi_15), riwayat/riwayat error terkait.
   - Semua query terfilter `project_id`. Section kosong → tidak dikirim; ketiadaan data penting → `unknowns`.
   - Canonical JSON (implementasi JCS: key terurut, tanpa whitespace, string escape kanonik, angka deterministik) → `context_hash = "sha256:"+hex` (tanpa field hash).
   - Estimasi token `ceil(chars/4)`; budget dari `CompileRequest.MaxTokens` → model → default 16000.
   - Prioritas P0..P4 (§5.2 aturan 8): bila P0+P1 melebihi budget → error `MF-AI-CTX_BUDGET`; selain itu isi P2..P4 sampai budget, sisanya dicatat `budget.omitted[]`; bila masih tidak muat → pecah `packs` (pack per relevansi) dengan tiap pack valid & ber-hash.
   - Persist ke `context_packs` (project_id, task_type, hash, json, tokens, packs, created_at).
   - Test golden: fixture proyek lengkap → JSON cocok schema; determinisme (dua compile sama → hash sama); isolasi proyek; locked decision bertanda; omitted tercatat; P0/P1 overflow error.
5. **`internal/ai/validator`**
   - `Validate(schemaName, rawJSON, extraChecks)` memakai `github.com/santhosh-tekuri/jsonschema/v6`; extra check referensial (entity ada di proyek, locked decision tidak dilanggar, node key aturan §6).
   - `GenerateStructured(ctx, provider, model, prompt, schemaName, opts)`: kirim schema (structured output bila didukung; fallback prompt berisi schema) → parse JSON → validasi → bila gagal retry **maks 2×** dengan pesan error validator → hasil `{ok, data, raw, attempts, errors[]}`; **tidak pernah** mengembalikan data invalid sebagai valid.
   - Test dengan mock HTTP server: sukses; invalid → retry → sukses; invalid 3× → gagal; streaming tidak memanggil persist apa pun.
6. **Frontend — Settings → tab AI Providers** + `stores/ai.ts` skeleton
   - Daftar provider + status key (`has_key`), tambah/edit/hapus, input API key (`type=password`, tidak pernah ditampilkan ulang, placeholder "tersimpan — isi untuk mengganti"), tombol Test Connection dengan hasil & latency, daftar model (tambah/edit: model_id, context_budget, supports_json_schema, max_output_tokens), pilih model default per proyek (`project_settings`).
   - i18n penuh; state loading/error/empty.

## Acceptance Criteria (AC-008, AC-009 bagian engine)

- Provider dikonfigurasi dengan key terenkripsi (tidak pernah ke renderer/log/DB plaintext); connection test; streaming; error ditangani; retry transient.
- Context JSON valid terhadap schema, ber-hash, deterministik, terisolasi, locked ditandai, unknowns/omitted eksplisit, budget & multi-pack bekerja.
- Validator menolak output invalid & retry maks 2×; output invalid tidak pernah dianggap valid.
- `scripts/verify.ps1` lulus.

## Verifikasi

```
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Task engine, permission engine, approvals, Activity panel data (sesi_13); pemakaian AI di menu (sesi_14); integrasi Git penuh (sesi_15).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
