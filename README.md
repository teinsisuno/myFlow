# MyFlow

Aplikasi desktop Windows (Wails v2 + Go + Vue 3 + TypeScript + SQLite) untuk merancang, membangun, menguji, dan memelihara aplikasi dengan bantuan AI — sebagai *Single Source of Truth* pengembangan.

- PRD (SSOT): [`docs/petunjuk3.md`](docs/petunjuk3.md)
- Peta pengerjaan per sesi: [`docs/sesi/README.md`](docs/sesi/README.md)
- Status sesi: [`docs/sesi/STATUS.md`](docs/sesi/STATUS.md)
- Panduan pengembangan: [`docs/development.md`](docs/development.md)

## Status saat ini

Tahap **Phase 0 — Engineering Foundation** (sesi 01). Fitur aplikasi ditambahkan per sesi sesuai `docs/sesi/`.

## Perintah cepat

```powershell
# Verifikasi lengkap (gofmt, vet, test, vitest, build frontend, wails build)
pwsh -File scripts/verify.ps1

# Pengembangan dengan hot reload
wails dev

# Build release Windows
wails build
```
