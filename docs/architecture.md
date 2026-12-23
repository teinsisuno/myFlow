# Arsitektur MyFlow

Dokumen ini menjelaskan arsitektur implementasi. Sumber kebenaran kebutuhan tetap `docs/petunjuk3.md`.

## 1. Gambaran Besar

```text
┌─────────────────────────────────────────────────────────────┐
│ Wails WebView2 (Windows)                                    │
│                                                             │
│  Vue 3 + TypeScript + Pinia + Tailwind v4                   │
│  frontend/src                                               │
│      │  memanggil binding Wails (async, Promise)            │
│      ▼                                                      │
│  frontend/wailsjs (generated — jangan diedit manual)        │
└──────┼──────────────────────────────────────────────────────┘
       │ IPC Wails (JSON)
┌──────▼──────────────────────────────────────────────────────┐
│ Go backend (module `myflow`)                                │
│                                                             │
│  main.go            entry point Wails, embed frontend/dist  │
│  app.go             App struct: binding tipis + lifecycle   │
│      │                                                      │
│      ▼                                                      │
│  internal/<domain>  service + repository (business logic)   │
│      │                                                      │
│      ▼                                                      │
│  internal/db        SQLite (modernc.org/sqlite) + migrasi   │
└─────────────────────────────────────────────────────────────┘
```

Aturan lengkap ada di PRD §3.2. Ringkasnya:

1. Vue tidak pernah menyentuh SQLite; semua lewat Go.
2. Binding Wails (`app.go`) tipis: validasi parameter, panggil service, normalkan error. Tidak ada business logic di `app.go` atau di komponen Vue.
3. Business logic di paket `internal/<domain>`; akses data di repository layer di atas `internal/db`.
4. Semua error lintas batas memakai `internal/apperr` (error envelope JSON).
5. Rahasia tidak pernah dikirim ke renderer/tidak pernah masuk log.
6. Semua query terfilter `project_id` (isolasi proyek).

## 2. Alur Request

```text
Vue component → store/lib → binding Wails (App.Method)
  → app.go: validasi + correlation id (+ guard auth mulai sesi_03)
    → service internal/<domain>
      → repository → SQLite (transaksi bila multi-tabel)
    ← hasil / *apperr.Error (JSON envelope)
  ← Promise resolve / reject(string JSON)
Vue lib/api.ts: toApiError() → ApiError { code, message, details, correlationId }
```

## 3. Struktur Paket Go

| Paket | Tanggung jawab | Sesi |
|---|---|---|
| `internal/version` | Versi & info build (bisa dioverride ldflags) | 01 |
| `internal/config` | Lokasi data `%LOCALAPPDATA%\MyFlow`, override `MYFLOW_DATA_DIR` | 01 |
| `internal/apperr` | Error envelope & kode error | 01 |
| `internal/logging` | slog JSON, rotasi file, redaksi rahasia | 01 |
| `internal/db` | Koneksi SQLite + pragma + migration runner + migrasi ter-embed | 01+ |
| `internal/appmeta` | Info aplikasi, health, `app_settings` | 01+ |
| `internal/audit` | Audit log (`audit.Log`, `audit.List`) | 02 |
| `internal/secure` | DPAPI secret store | 03 |
| `internal/auth` | Setup, login, sesi, rate limit | 03 |
| `internal/projects` | Proyek, template, folder workspace | 05 |
| `internal/idea` | The Idea, requirements, stories, AC | 06 |
| `internal/knowledge` | Knowledge index + FTS5, file_index | 07 |
| `internal/architecture` | Chat & decision registry | 07 |
| `internal/design` | Design token & komponen | 08 |
| `internal/uiux` | Pages, nodes, rekonsiliasi ID | 09 |
| `internal/debugx` | Debug logs | 10 |
| `internal/backend` | API endpoint, binding, tester | 11 |
| `internal/ai` | Providers, context compiler, validator, tasks, permissions | 12–14 |
| `internal/agent` | ExecutionEngine, Native Agent, OpenCode adapter | 16–17 |
| `internal/gitx` | Integrasi Git CLI | 15 |
| `internal/versioning` | Snapshot & rollback spesifikasi | 15 |
| `internal/backup` | Backup & restore | 18 |
| `internal/exportx` | Import/export | 18 |
| `internal/mcp` | MCP server | 17 |
| `internal/localapi` | HTTP API lokal (opt-in) | 17 |

## 4. Frontend

```text
frontend/src/
├── main.ts             bootstrap Vue + Pinia
├── App.vue             root (bootstrap sementara; diganti App Shell di sesi_04)
├── style.css           token --mf-* (dark default/light) + Tailwind v4 @theme
├── lib/
│   ├── api.ts          ApiError + toApiError() + call()
│   └── format.ts       formatBytes, truncate
├── router/ stores/ i18n/ components/ views/   (sesi_04+)
└── generated/          tipe TS hasil generate kontrak (sesi_12+)
```

- `frontend/wailsjs/` di-generate Wails saat build; jangan diedit manual.
- State global di Pinia store; komponen memanggil binding lewat `lib/api.ts`.
- Semua teks UI lewat i18n (mulai sesi_04).

## 5. Data & Direktori

Root data: `%LOCALAPPDATA%\MyFlow` (override: `MYFLOW_DATA_DIR`):

```text
MyFlow/
├── data/myflow.db (+ -wal, -shm)
├── backups/
├── logs/myflow.log (+ .1 … .4, rotasi 5 MB × 5)
└── config/session.bin (token sesi terenkripsi DPAPI — sesi_03)
```

Folder workspace proyek dipilih/dibuat pengguna dan terpisah dari lokasi data MyFlow.

## 6. Toolchain & Build

- Wails v2 (`wails.json`: nama `myflow`, output `build/bin/myflow.exe`).
- `main.go` meng-embed `frontend/dist` (`//go:embed all:frontend/dist`).
- Jendela: 1440×900, minimum 1024×640, background `#0F172A`.
- Lifecycle: `App.startup` menginisialisasi config → logging → DB → migrasi; `App.shutdown` menutup DB dan file log.
- Bila inisialisasi gagal, error disimpan di `App.initErr` dan setiap binding mengembalikan error envelope `MF-APP-500` dengan `correlation_id` (tidak panic).
- Build memerlukan Wails CLI + C compiler (MSYS2 `C:\msys64\ucrt64\bin`); lihat `docs/development.md`.
