/**
 * String UI terpusat (Bahasa Indonesia) untuk fase autentikasi.
 * Akan dipindahkan ke vue-i18n pada sesi_04.
 */
export const t = {
  appName: 'MyFlow',
  loading: 'Memuat…',
  common: {
    username: 'Username',
    password: 'Password',
    processing: 'Memproses…',
  },
  setup: {
    title: 'Buat akun lokal',
    subtitle: 'Akun ini disimpan di komputer ini dan melindungi data proyek Anda.',
    confirmLabel: 'Konfirmasi password',
    hint: 'Username 3–32 karakter (huruf, angka, titik, garis bawah, strip). Password minimal 8 karakter.',
    submit: 'Buat Akun',
    submitting: 'Membuat akun…',
    usernameInvalid:
      'Username harus 3–32 karakter dan hanya boleh berisi huruf, angka, titik, garis bawah, atau strip.',
    passwordTooShort: 'Password minimal 8 karakter.',
    passwordMismatch: 'Konfirmasi password tidak cocok.',
  },
  login: {
    title: 'Masuk ke MyFlow',
    subtitle: 'Masukkan username dan password akun lokal Anda.',
    submit: 'Masuk',
    submitting: 'Memeriksa…',
    required: 'Username dan password wajib diisi.',
  },
  home: {
    title: 'Selamat datang',
    signedInAs: 'Masuk sebagai',
    logout: 'Keluar',
    loggingOut: 'Keluar…',
    checkIpc: 'Uji IPC',
    checking: 'Memeriksa…',
    systemHealthy: 'Sistem sehat',
    systemChecking: 'Memeriksa…',
    platform: 'Platform',
    database: 'Database',
    schemaVersion: 'Versi schema',
    dataDir: 'Lokasi data',
    dbPath: 'File database',
    connected: 'terhubung',
    disconnected: 'tidak terhubung',
    lastCheck: 'Pemeriksaan terakhir',
    version: 'Versi',
    shellNote: 'Tampilan sementara — App Shell lengkap hadir pada sesi_04.',
  },
  errors: {
    fatalTitle: 'Terjadi kesalahan',
    retry: 'Coba lagi',
  },
} as const
