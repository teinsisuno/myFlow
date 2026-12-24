import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('buat proyek → isi 4 field The Idea → autosave → reload → data tersimpan tampil', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page)
  await page.goto('/')

  // Buat proyek lewat dashboard (tanpa proyek).
  await page.getByRole('button', { name: 'Buat Proyek Baru' }).click()
  const dialog = page.getByRole('dialog', { name: 'Proyek Baru' })
  await dialog.getByLabel('Nama proyek').fill('Toko Online')
  await dialog.getByRole('button', { name: 'Buat Proyek' }).click()
  await expect(dialog).toBeHidden()

  // Buka menu The Idea dari sidebar.
  await page.getByRole('link', { name: /The Idea/ }).click()
  await expect(page.locator('header h1')).toHaveText('The Idea')

  // Awalnya semua field wajib kosong → peringatan tampil.
  await expect(page.locator('[data-warning="required"]')).toBeVisible()

  // Isi 4 field utama.
  await page.getByLabel('Apa yang ingin dibangun?').fill('Aplikasi toko online untuk UMKM')
  await page.getByLabel('Masalah apa yang dihadapi?').fill('UMKM sulit menjual secara daring')
  await page.getByLabel('Solusi yang diinginkan?').fill('Katalog online dengan checkout sederhana')
  await page.getByLabel('Gambaran hasil yang diharapkan?').fill('Penjualan naik 20% dalam 3 bulan')

  // Autosave debounce 800ms → indikator tersimpan; peringatan hilang karena lengkap.
  await expect(page.locator('[data-autosave-status]')).toContainText('Tersimpan')
  await expect(page.locator('[data-completeness]')).toContainText('Lengkap')
  await expect(page.locator('[data-warning="required"]')).toHaveCount(0)

  // Reload halaman: state mock dipersist di sessionStorage; data tersimpan tampil lagi.
  await page.reload()
  await expect(page.locator('header h1')).toHaveText('The Idea')
  await expect(page.getByLabel('Apa yang ingin dibangun?')).toHaveValue('Aplikasi toko online untuk UMKM')
  await expect(page.getByLabel('Masalah apa yang dihadapi?')).toHaveValue('UMKM sulit menjual secara daring')
  await expect(page.getByLabel('Solusi yang diinginkan?')).toHaveValue('Katalog online dengan checkout sederhana')
  await expect(page.getByLabel('Gambaran hasil yang diharapkan?')).toHaveValue('Penjualan naik 20% dalam 3 bulan')
  await expect(page.locator('[data-completeness]')).toContainText('Lengkap')
  await expect(page.locator('[data-warning="required"]')).toHaveCount(0)

  expect(pageErrors).toEqual([])
})

test('tambah requirement draft → Setujui → status approved tampil', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Idea' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/idea')
  await expect(page.locator('header h1')).toHaveText('The Idea')

  await page.getByRole('tab', { name: /Requirements/ }).click()
  await page.getByRole('button', { name: 'Tambah Requirement' }).click()

  const dialog = page.getByRole('dialog', { name: 'Requirement Baru' })
  await dialog.getByLabel('Judul').fill('Pengguna dapat login dengan email')
  await dialog.getByLabel('Jenis').selectOption('functional')
  await dialog.getByRole('button', { name: 'Simpan' }).click()
  await expect(dialog).toBeHidden()

  const row = page.locator('[data-requirement-id]').first()
  await expect(row).toContainText('Pengguna dapat login dengan email')
  await expect(row.locator('[data-badge="status"]')).toHaveText('Draft')
  await expect(row.locator('[data-badge="source"]')).toHaveText('Pengguna')

  await row.getByRole('button', { name: 'Setujui' }).click()
  await expect(row.locator('[data-badge="status"]')).toHaveText('Disetujui')
  await expect(row.getByRole('button', { name: 'Setujui' })).toHaveCount(0)
  await expect(row.getByRole('button', { name: 'Tandai Digantikan' })).toBeVisible()

  // Draft tidak otomatis resmi: tambah requirement kedua dan tolak.
  await page.getByRole('button', { name: 'Tambah Requirement' }).click()
  const dialog2 = page.getByRole('dialog', { name: 'Requirement Baru' })
  await dialog2.getByLabel('Judul').fill('Laporan penjualan bulanan')
  await dialog2.getByRole('button', { name: 'Simpan' }).click()
  await expect(dialog2).toBeHidden()

  const row2 = page.locator('[data-requirement-id]').nth(1)
  await expect(row2.locator('[data-badge="status"]')).toHaveText('Draft')
  await row2.getByRole('button', { name: 'Tolak' }).click()
  await expect(row2.locator('[data-badge="status"]')).toHaveText('Ditolak')

  expect(pageErrors).toEqual([])
})
