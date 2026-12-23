# Sesi 04 — App Shell, Navigation, Theme & i18n

| Field | Nilai |
|---|---|
| Session ID | 04 |
| Phase | Phase 1 — Core Application |
| Prasyarat | Sesi 03 `DONE` |
| Lingkup | Router + route guard, Sidebar/Header, tema, i18n, Settings & Activity frames |

## Tujuan

Membangun kerangka aplikasi nyata: routing dengan guard autentikasi, App Shell (Sidebar 240px + Header 48px), sistem tema dark/light, i18n Indonesia/Inggris, serta kerangka Settings dan Panel Activity/Approval.

## Baca dulu

- `docs/petunjuk3.md` §4.1, §4.8, §12, §3.1, §18 AC-001
- `frontend/src/`, `docs/coding-standards.md`

## Lingkup Pekerjaan

1. **Router & guard**
   - Route: `/setup`, `/login`, `/dashboard`, `/idea`, `/architecture`, `/design-system`, `/ui-ux`, `/backend-wiring`, `/settings` (redirect `/` → `/dashboard`).
   - Guard global berdasarkan `useAuthStore` (`needsSetup`, `authenticated`): belum setup → `/setup`; belum login → `/login`; sudah login tidak boleh ke `/setup`/`/login` → `/dashboard`.
   - Route `/settings` menerima query tab (`?tab=umum|ai|agent|mcp|backup|io|tentang`).
2. **Stores**
   - `stores/auth.ts` (status, user, setup/login/logout, refresh), `stores/ui.ts` (theme `dark|light`, sidebar collapsed?, activity panel open state, settings tab), `stores/i18n` atau locale di `ui` store.
3. **i18n (`vue-i18n`)**
   - `src/i18n/index.ts`, `src/i18n/id.ts`, `src/i18n/en.ts`; locale default `id`; persist ke `app_settings` (`ui.locale`, `ui.theme`). `document.documentElement.lang` diperbarui.
   - Semua string shell, nav, settings, judul halaman, tombol lewat i18n (nol string UI hardcode di template).
4. **Layout**
   - `components/layout/AppShell.vue`: Sidebar + Header + `<RouterView/>`.
   - `Sidebar.vue` (240px): brand MyFlow, slot Project Switcher (sementara status "Belum ada proyek" — diisi sesi_05), 6 menu bernomor (01 Dashboard … 06 Backend Wiring) dengan ikon Boxicons, active state, footer user + tombol Logout.
   - `Header.vue` (48px): judul halaman konteks, tombol Activity (ikon + badge), tombol Settings (gear → `/settings`), toggle tema, menu pengguna (username + Logout).
   - `ActivityPanel.vue`: slide-over 380px dari kanan; tab/daftar Task & Approval dengan empty state jujur ("Belum ada task AI" / "Tidak ada approval menunggu"); siap diisi data sesi_13.
   - Hover/focus/active/disabled state sesuai §12.5; `:focus-visible`; `aria-label` pada ikon; min window 1024×640.
5. **Views (placeholder berlabel jelas)**
   - `DashboardView`, `IdeaView`, `ArchitectureView`, `DesignSystemView`, `UiUxView`, `BackendWiringView`: komponen `PageHeader` (judul + deskripsi singkat) dan empty state yang jujur; **tidak ada tombol mati/tanpa fungsi**.
   - `SettingsView.vue`: tab Umum, AI Providers, Agent & Permission, MCP & Local API, Backup & Restore, Import/Export, Tentang.
     - **Umum** (berfungsi): bahasa ID/EN, tema dark/light.
     - **Tentang** (berfungsi): info aplikasi/versi/platform/path data/status DB dari binding.
     - Tab lain: panel info yang menyatakan fitur tersedia di sesi terkait; tanpa kontrol palsu.
6. **Test**
   - Router guard (setup → login → dashboard) untuk tiap kondisi auth.
   - Sidebar merender 6 menu + label i18n; switch locale mengubah teks; toggle tema mengubah `data-theme` dan persist `app_settings`.
   - ActivityPanel buka/tutup; empty state tampil.
   - Semua test lama tetap lulus.

## Acceptance Criteria

- Login berhasil membawa pengguna ke `/dashboard` dalam App Shell penuh; logout kembali ke `/login`.
- Keenam menu dapat diklik tanpa error console; toggle bahasa & tema bekerja dan bertahan setelah reload.
- Tidak ada string UI hardcode di komponen shell/views (cek manual/test).
- `scripts/verify.ps1` lulus.

## Verifikasi

```
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Data proyek/dashboard nyata (sesi_05), fitur tab Settings lainnya.

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
