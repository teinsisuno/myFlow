# Sesi 03 — Local Authentication & Session

| Field | Nilai |
|---|---|
| Session ID | 03 |
| Phase | Phase 1 — Core Application |
| Prasyarat | Sesi 02 `DONE` |
| Lingkup | First-run setup, argon2id, login, sesi backend, rate limit, DPAPI, auth guard |

## Tujuan

Menegakkan autentikasi lokal single-user yang aman: setup akun pertama, login, session yang dikelola backend, rate limit, penyimpanan rahasia DPAPI, dan guard untuk binding sensitif.

## Baca dulu

- `docs/petunjuk3.md` §3.5, §13.1, §13.2, §18 AC-001, §19
- `internal/db`, `app.go`

## Lingkup Pekerjaan

1. **`internal/secure` (DPAPI)**
   - `Protect(plain []byte) ([]byte, error)` dan `Unprotect(blob []byte) ([]byte, error)` via `crypt32.dll` (`CryptProtectData`/`CryptUnprotectData`, current-user scope, `windows.NewLazySystemDLL`).
   - Test round-trip, tamper → error, blob tidak mengandung plaintext.
2. **`internal/auth`**
   - `Status(ctx) (StatusResult{NeedsSetup bool, Authenticated bool, Username string}, error)`.
   - `Setup(ctx, username, password)`: validasi username 3–32 `[a-zA-Z0-9_.-]`, password ≥ 8; tolak bila user sudah ada; hash **argon2id** (time=3, memory=64 MiB, threads=4, keyLen=32, salt 16 byte, encoding PHC `$argon2id$v=19$m=65536,t=3,p=4$...`); simpan ke `users`; langsung buat sesi (login otomatis).
   - `Login(ctx, username, password)`: rate limit (`rate_limit_events`): 5 gagal dalam 15 menit → kunci 60 detik; ≥10 gagal → kunci 15 menit; pesan error seragam `MF-AUTH-401` ("Username atau password salah") untuk kredensial salah; pesan khusus saat terkunci (`MF-AUTH-429`, sertakan sisa waktu); verifikasi constant-time; sukses → buat sesi.
   - Sesi: token acak 32 byte; DB hanya menyimpan SHA-256 (`user_sessions`); token aktif dienkripsi DPAPI ke `config\session.bin` oleh backend. **Token tidak pernah dikirim ke renderer.** Backend memegang state sesi aktif in-memory; `RestoreSession()` saat startup membaca file, memvalidasi hash + expiry, menghapus bila invalid. Masa berlaku default idle 8 jam / absolut 7 hari; dapat dibaca dari `app_settings` (`auth.idle_minutes`, `auth.absolute_days`). `Logout` revoke DB + hapus file + clear state. `RequireAuth(ctx) error` → `MF-AUTH-401` bila tidak ada sesi valid; sliding `last_seen_at`/expiry.
   - Inject jam (`Clock` interface) agar expiry & rate limit dapat diuji.
3. **Bindings & guard (`app.go`)**
   - Publik: `AuthStatus`, `AuthSetup(username, password)`, `AuthLogin(username, password)`, `AuthLogout`.
   - `Health`/`GetAppInfo`/`GetSetting`/`SetSetting` (dari sesi 01) dilindungi `RequireAuth`; publik hanya `Auth*` (dan `Health` publik versi minimal `Ping` bila perlu).
   - Panic recovery di boundary binding (helper `app.safe(fn)`) → log + error envelope `MF-APP-500` + correlation id.
   - Audit log: setup, login sukses/gagal (tanpa password), logout.
4. **UI sementara (diganti sesi_04)**
   - `views/SetupView.vue`: form username + password + konfirmasi; validasi inline; error dari envelope.
   - `views/LoginView.vue`: form login, pesan error inline (username tidak di-reset saat gagal), pesan terkunci dengan sisa waktu.
   - `App.vue` memilih tampilan berdasarkan `AuthStatus` (setup → login → placeholder terautentikasi dengan tombol Logout + info app).
   - Semua teks UI lewat file string terpusat (akan dipindah ke vue-i18n di sesi_04).
5. **Test**
   - argon2id hash/verify (termasuk format PHC & password salah).
   - Setup → login → logout → login gagal → rate limit lock → unlock setelah waktu (clock palsu).
   - Sesi: idle expiry, absolute expiry, restore dari `session.bin`, file rusak/tampered → dihapus.
   - Guard: binding sensitif menolak tanpa sesi (`MF-AUTH-401`).
   - Tidak ada password/token plaintext di DB atau file log (uji grep).
   - FE unit test: SetupView/LoginView validasi & pesan error.

## Acceptance Criteria (AC-001)

- Aplikasi menampilkan layar setup bila belum ada akun; setelah setup, login tersimpan sampai logout/expiry.
- Login gagal menampilkan pesan tepat; rate limit bekerja.
- Logout mengakhiri sesi (DB revoked + file dihapus).
- Password tidak pernah disimpan/di-log plaintext; token tidak pernah dikirim ke renderer.
- `scripts/verify.ps1` lulus.

## Verifikasi

```
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Router, shell, i18n penuh (sesi_04); DPAPI untuk API key provider (sesi_12) dan token MCP (sesi_17) memakai `internal/secure` ini.

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
