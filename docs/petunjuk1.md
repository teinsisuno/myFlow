> **SUPERSEDED — DOKUMEN INI TIDAK BERLAKU LAGI.** Digantikan oleh `docs/petunjuk3.md` (PRD v1.1.0). Seed kredensial `tengku/password` di dokumen ini dilarang dipakai; ikuti `petunjuk3.md`.

**MyFlow** dirancang sebagai *Single Source of Truth* (SSOT) berbentuk aplikasi desktop yang menjembatani kesenjangan bahasa antara manusia (khususnya non-English native) dan AI saat membangun aplikasi dengan *flow* kustom. Inti kekuatannya adalah **Visual-to-Context Mapping**: setiap elemen UI yang diklik memiliki ID unik (`data-myflow-id`) yang otomatis diterjemahkan menjadi konteks JSON terstruktur agar model AI kecil (seperti 16B) bisa mengeksekusi tugas tanpa salah persepsi atau *hallucination*.

---

## 1. Dokumen Arsitektur

Untuk performa ringan di desktop sekaligus mendukung render HTML/CSS *real-time* di dalam kanvas, arsitektur yang direkomendasikan adalah **Wails v2 (Go Backend) + Vue 3 + Tailwind CSS v4 + SQLite**[cite: p13n-ltm].

### A. Diagram Alur Sistem & AI Context Engine
1. **User Layer (Frontend):** Mengisi *The Idea*, berdiskusi arsitektur, atau mengklik elemen UI pada Kanvas Interaktif.
2. **Inspector Bridge (DOM Overlay):** Saat mode *Inspect* aktif, setiap klik membaca atribut `data-myflow-id` dan mengirimkannya ke Go Backend melalui IPC (*Inter-Process Communication*).
3. **Context Compiler (Go Service):** Menggabungkan data dari 4 tabel SQLite (Ide, Arsitektur, Design Token, dan UI/Route Spec) menjadi satu blok **Strict JSON Prompt**.
4. **AI Adapter Layer:** Mendukung *local LLM* (Ollama) maupun *cloud API* (OpenRouter/DeepSeek) dengan *system prompt* terkunci agar output selalu mengikuti skema JSON MyFlow.

### B. Struktur Folder Proyek
```text
myflow/
├── app.go                      # Wails binding & IPC handler
├── main.go                     # Entry point desktop app
├── internal/
│   ├── auth/                   # Local auth (tengku / password)
│   ├── db/                     # SQLite init & auto-migration
│   ├── models/                 # Struct Go (Project, Node, Token, Route)
│   ├── ai/                     # Adapter Ollama / OpenRouter + Prompt Compiler
│   └── debugger/               # Console & runtime error capture bridge
└── frontend/
    ├── src/
    │   ├── components/
    │   │   ├── Sidebar.vue
    │   │   ├── CanvasPreview.vue   # Live iframe / sandbox render
    │   │   ├── InspectorPopup.vue  # Balloon/popover (Menu 4)
    │   │   └── SpecDrawer.vue      # Slide-over drawer (Menu 5 & 6)
    │   ├── stores/                 # Pinia state management
    │   └── views/                  # 6 halaman utama sesuai sidebar
    └── index.html
```

### C. Skema Database (SQLite)
| Nama Tabel | Kolom Utama | Fungsi |
| :--- | :--- | :--- |
| `users` | `id`, `username` (unique), `password_hash`, `created_at` | Menyimpan akun lokal (seed: `tengku` / `password`). |
| `projects` | `id`, `user_id`, `name`, `status`, `updated_at` | Master proyek yang dikerjakan. |
| `project_ideas` | `id`, `project_id`, `what_to_build`, `problem`, `solution`, `expected_outcome` | Data 4 textarea dari menu **The Idea**. |
| `architecture_chats` | `id`, `project_id`, `role` (`user`/`assistant`), `content`, `summary_json` | Riwayat diskusi & keputusan arsitektur terstruktur. |
| `design_tokens` | `id`, `project_id`, `category`, `token_key`, `token_value`, `notes` | Token warna, font, radius, spacing, CSS framework. |
| `ui_nodes` | `id`, `project_id`, `node_uid` (`btn_save_01`), `tag`, `label`, `parent_uid`, `ui_spec_json`, `ux_behavior` | Peta komponen UI/UX untuk Menu 4 & 5. |
| `backend_bindings` | `id`, `node_uid`, `http_method`, `route_path`, `db_table`, `payload_json`, `validation_rules`, `error_codes` | Koneksi elemen UI ke backend untuk Menu 6. |
| `debug_logs` | `id`, `project_id`, `node_uid`, `severity`, `message`, `stack_trace`, `resolved` | Log error & riwayat debugging di Menu 5 & 6. |

---

## 2. Design System (MyFlow UI Spec)

Desain mengedepankan gaya *desktop-native enterprise* yang bersih, tajam, dan nyaman dipakai berjam-jam dengan font **Inter**, ikon **Boxicons v2**, dan *scrollbar* kustom 5px.

### A. Color Palette Tokens
| Token Name | Hex Value | Penggunaan |
| :--- | :--- | :--- |
| `--mf-bg-app` | `#0F172A` | Background utama area kerja gelap (atau `#F8FAFC` untuk mode terang). |
| `--mf-bg-surface` | `#1E293B` | Sidebar, panel atas, drawer, dan card kontainer. |
| `--mf-bg-canvas` | `#FFFFFF` | Latar kanvas render UI/UX agar warna komponen target akurat. |
| `--mf-border` | `#334155` | Garis pemisah panel, border tabel, dan input. |
| `--mf-primary` | `#3B82F6` | Tombol aksi utama, menu sidebar aktif, border fokus. |
| `--mf-inspect` | `#F59E0B` | Highlight elemen saat di-hover/klik di mode *Inspect*. |
| `--mf-danger` | `#EF4444` | Indikator bug/error pada mode debugging Menu 5 & 6. |
| `--mf-success` | `#10B981` | Status tersambung backend / debug *resolved*. |

### B. Typography & Spacing
* **Font Family:** `Inter`, sans-serif (`ui-monospace` untuk route, SQL, dan JSON di drawer).
* **Skala:** Page Title `20px/600`, Section Heading `15px/600`, Body/Table `13px/400`, Micro/Badge `11px/500`.
* **Scrollbar:** Lebar `5px`, track transparan, thumb `#475569` dengan radius `999px`.
* **Radius:** Panel/Drawer `0px` (flush desktop), Card/Input `6px`, Badge/Popup `8px`.

---

## 3. Frontend / UI Design Blueprint

Tata letak menggunakan **App Shell** tetap: **Sidebar kiri (240px)** + **Header bar (48px)** + **Workspace utama**.

### A. Sidebar Menu (6 Halaman)
1. **Dashboard:** Ringkasan progres proyek (Ide -> Arsitektur -> Design System -> UI/UX -> Backend Wiring), status koneksi AI, dan daftar error aktif.
2. **The Idea:** Layout 2x2 grid bersih berisi tepat 4 textarea besar:
   * *Apa ide kamu / Mau buat apa?*
   * *Masalah yang dihadapi*
   * *Solusi yang diinginkan*
   * *Gambaran hasilnya seperti apa?*
   * Tombol `Simpan & Lanjutkan ke Diskusi Arsitektur`.
3. **Diskusi Arsitektur:** Split view 70/30. Kiri: area *chat* dengan AI (mendukung markdown & diagram alur). Kanan: panel **Keputusan Terkunci** (Tech Stack, Struktur Folder, Skema DB) yang otomatis diekstrak dari obrolan.
4. **Pembuatan Desain Sistem:**
   * **Area Utama (Atas):** Kanvas interaktif berisi pratinjau komponen (Button, Input, Table, Card, Modal, Navbar).
   * **Interaksi Klik:** Mengklik elemen memunculkan **Inspector Popup / Balloon** tepat di sebelah elemen (menampilkan Nama Tag, Class CSS/Tailwind, Token yang dipakai, & Fungsi).
   * **Panel Bawah (Fixed):** Textarea instruksi perubahan (contoh: *"Ubah tombol primer jadi lebih tegas dan radius 4px"*).
5. **Desain UI / UX Aplikasi:**
   * **Area Utama:** Render halaman aplikasi (misal: Halaman Produk) di dalam kanvas.
   * **Interaksi Klik:** Memunculkan **Detail Spec Popup/Drawer** yang lebih dalam: *User flow* jika diklik, kondisi *loading/empty/error*, dan aturan UX.
   * **Mode Debug (Toggle):** Tombol switch `Preview / Inspect / Debug`. Saat *Debug* aktif, elemen yang bermasalah diberi *outline* merah dan menampilkan *error log* terkait.
6. **Backend Wiring (UI <-> Backend):**
   * Tampilan kanvas identik dengan Menu 5.
   * **Interaksi Klik:** Membuka **Right Slide-Over Drawer (380px)** berisi:
     * **Route & Method:** contoh `POST /api/products`
     * **Tabel Database:** contoh `products` (`id`, `name`, `price`, `stock`)
     * **Validasi & Payload:** JSON contoh
     * **Debug Tester:** Tombol `Test Endpoint` & panel respons error/sukses langsung di dalam drawer.

---

## 4. PRD Super Detail (Panduan Eksekusi AI Model 16B)

Bagian ini ditulis dengan aturan deterministik agar model AI 16B dapat langsung mengimplementasikan kode tanpa menebak-nebak atau memicu bug.

### A. Autentikasi (Local Guard)
* **Requirement:** Sebelum masuk ke Dashboard, aplikasi wajib menampilkan layar Login.
* **Kredensial Default (Seed Otomatis):**
  * Username: `tengku`
  * Password: `password`
* **Acceptance Criteria:**
  1. Jika input salah: tampilkan pesan inline merah `"Username atau password salah"`, jangan reset field username.
  2. Jika input benar: simpan session lokal (`isAuthenticated = true`), redirect ke `/dashboard`.
  3. Tombol Logout di bagian bawah sidebar menghapus session dan kembali ke `/login`.

### B. Spesifikasi Fungsional per Modul

#### Modul 1: The Idea (`/idea`)
* **Input Field Wajib:**
  * `what_to_build` (TEXT)
  * `problem` (TEXT)
  * `solution` (TEXT)
  * `expected_outcome` (TEXT)
* **Aturan Penyimpanan:** Auto-save dengan *debounce* `800ms` ke tabel `project_ideas` dan tombol eksplisit `Simpan`.

#### Modul 2: Diskusi Arsitektur (`/architecture`)
* **Kontrak Prompt ke AI:** Setiap pesan user wajib diawali dengan penyuntikan konteks dari tabel `project_ideas` dalam format JSON.
* **Aturan Output AI:** AI membalas dalam 2 bagian: penjelasan bahasa Indonesia yang mudah dipahami manusia, serta blok `json` terstruktur berisi `decisions` (stack, db, modules) untuk disimpan ke panel kanan.

#### Modul 3: Pembuatan Desain Sistem (`/design-system`)
* **Mekanisme Klik Kanvas:**
  * Semua elemen preview wajib memiliki atribut HTML `data-myflow-id` (contoh: `data-myflow-id="ds-btn-primary"`).
  * Gunakan *event delegation* (`onClick` di container kanvas) dengan `e.preventDefault()` agar tombol asli tidak menavigasi keluar halaman.
  * Tampilkan `<InspectorPopup>` pada koordinat `(e.clientX, e.clientY)` dengan batas agar tidak keluar layar (*viewport clamping*).
* **Alur Revisi:** Ketika user menulis instruksi di textarea bawah dan menekan `Terapkan`, backend mengirim `{ selected_node_id, current_tokens, instruction }` ke AI, memperbarui `design_tokens`, dan me-render ulang kanvas.

#### Modul 4: Desain UI/UX Aplikasi (`/ui-ux`)
* **State Switcher:** Sediakan 3 mode di toolbar kanvas:
  * `PREVIEW`: Klik bekerja normal seperti aplikasi asli.
  * `INSPECT`: Klik memunculkan info UX (apa yang terjadi jika diklik, state sukses, state gagal).
  * `DEBUG`: Menangkap `window.onerror` & log console dari dalam render kanvas, lalu menyorot `node_uid` terkait dengan border merah `#EF4444`.

#### Modul 5: Backend Wiring (`/backend-wiring`)
* **Mekanisme Drawer:**
  * Mengklik halaman, tabel, dropdown, atau tombol dalam mode `INSPECT` wajib membuka `<SpecDrawer>` dari sisi kanan (lebar `380px`).
  * Field wajib di dalam Drawer:
    * `Node ID` (read-only)
    * `HTTP Method` (`GET`/`POST`/`PUT`/`DELETE`)
    * `Route Path` (contoh: `/api/v1/products`)
    * `DB Table` (contoh: `products`)
    * `Payload / Columns` (textarea JSON valid)
    * `Status Debug` (`OK` / `ERROR` + tombol `Simulasi Error` / `Fix with AI`).
* **Anti-Bug Rule untuk AI 16B:** Saat meng-generate kode atau memperbaiki bug dari halaman ini, AI **dilarang** mengubah `node_uid`, `route_path`, atau nama kolom `db_table` yang sudah dikunci di drawer tanpa instruksi eksplisit user.

### C. Kriteria Selesai (Definition of Done)
1. Aplikasi berhasil dibuka di desktop dan mengunci akses sebelum login `tengku` / `password`.
2. Keenam menu sidebar dapat diakses tanpa error di console.
3. Data dari *The Idea* tersimpan di SQLite dan bertahan saat aplikasi ditutup lalu dibuka kembali.
4. Klik elemen pada Menu 4 memunculkan popup/baloon; klik elemen pada Menu 5 & 6 memunculkan drawer detail yang dapat diedit dan disimpan.
5. Toggle mode `DEBUG` pada Menu 5 & 6 mampu menangkap dan menampilkan error yang terikat pada elemen UI spesifik.