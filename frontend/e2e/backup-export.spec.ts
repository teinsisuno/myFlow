import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('Backup & Restore: buat backup, simpan pengaturan, restore tervalidasi + konfirmasi, login ulang', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Backup' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/settings?tab=backup')
  await expect(page.getByRole('tab', { name: 'Backup & Restore' })).toHaveAttribute('aria-selected', 'true')

  // Folder backup + empty state awal.
  await expect(page.locator('[data-backup-folder]')).toHaveText('C:\\mock\\backups')
  await expect(page.locator('[data-backup-empty]')).toBeVisible()

  // Backup manual sekarang.
  await page.locator('[data-action="backup-create"]').click()
  await expect(page.locator('[data-backup-created]')).toContainText('myflow-')
  await expect(page.locator('[data-backup-item]')).toHaveCount(1)
  await expect(page.locator('[data-backup-file]')).toHaveAttribute('data-backup-kind', 'manual')
  await expect(page.locator('[data-backup-item]')).toContainText('Manual')
  await expect(page.locator('[data-backup-item]')).toContainText('1 proyek')

  // Pengaturan auto backup tersimpan dan bertahan setelah reload.
  await page.locator('[data-backup-auto-toggle]').uncheck()
  await page.locator('[data-backup-interval]').fill('12')
  await page.locator('[data-backup-retention]').fill('5')
  await page.locator('[data-action="backup-settings-save"]').click()
  await expect(page.locator('[data-backup-settings-saved]')).toBeVisible()
  await page.reload()
  await expect(page.locator('[data-backup-item]')).toHaveCount(1)
  await expect(page.locator('[data-backup-interval]')).toHaveValue('12')
  await expect(page.locator('[data-backup-retention]')).toHaveValue('5')
  await expect(page.locator('[data-backup-auto-toggle]')).not.toBeChecked()

  // Restore: validasi dulu → preview ringkasan.
  await page.locator('[data-action="backup-item-restore"]').click()
  const card = page.locator('[data-restore-validation]')
  await expect(card).toBeVisible()
  await expect(card).toContainText('Valid')
  await expect(card).toContainText('Manifest backup')
  await expect(card.locator('[data-restore-project-count]')).toHaveText('1')

  // Dialog konfirmasi: ketik jumlah proyek.
  await card.locator('[data-action="backup-restore-open"]').click()
  const dialog = page.getByRole('dialog', { name: 'Konfirmasi Restore' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('pre_restore')
  const submit = dialog.locator('[data-action="restore-confirm-submit"]')
  await expect(submit).toBeDisabled()

  await dialog.locator('[data-restore-confirm-input]').fill('2')
  await expect(dialog.locator('[data-restore-confirm-mismatch]')).toBeVisible()
  await expect(submit).toBeDisabled()

  await dialog.locator('[data-restore-confirm-input]').fill('1')
  await expect(dialog.locator('[data-restore-confirm-mismatch]')).toHaveCount(0)
  await expect(submit).toBeEnabled()
  await submit.click()

  // Hasil restore: pre_restore dibuat + wajib login ulang.
  const result = page.getByRole('dialog', { name: 'Restore Berhasil' })
  await expect(result).toBeVisible()
  await expect(result).toContainText('Database berhasil dipulihkan')
  await expect(result.locator('[data-restore-pre-backup]')).toContainText('myflow-')
  await expect(result).toContainText('Login ulang')
  await result.locator('[data-action="restore-relogin"]').click()
  await expect(page).toHaveURL(/#\/login/)
  await expect(page.getByRole('heading', { name: 'Masuk ke MyFlow' })).toBeVisible()
  expect(pageErrors).toEqual([])
})

test('Backup & Restore: hapus backup berkonfirmasi dan validasi file eksternal', async ({ page }) => {
  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Dua' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/settings?tab=backup')
  await page.locator('[data-action="backup-create"]').click()
  await expect(page.locator('[data-backup-item]')).toHaveCount(1)

  // Hapus wajib dialog konfirmasi.
  await page.locator('[data-action="backup-item-delete"]').click()
  const deleteDialog = page.getByRole('dialog', { name: 'Hapus Backup' })
  await expect(deleteDialog).toContainText('myflow-')
  await deleteDialog.locator('[data-action="confirm-dialog-submit"]').click()
  await expect(page.locator('[data-backup-item]')).toHaveCount(0)
  await expect(page.locator('[data-backup-empty]')).toBeVisible()

  // Pilih file eksternal → validasi read-only → preview valid (bukan dari manifest).
  await page.locator('[data-action="backup-pick-file"]').click()
  const card = page.locator('[data-restore-validation]')
  await expect(card).toBeVisible()
  await expect(card).toContainText('File eksternal')
  await expect(card.locator('[data-restore-project-count]')).toHaveText('1')
})

test('Backup & Restore: file backup rusak ditolak validasi', async ({ page }) => {
  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Tiga' }],
    settings: { 'ui.last_project_id': 'p1' },
    backupPickPath: 'C:\\mock\\external\\rusak.db',
  })
  await page.goto('/#/settings?tab=backup')
  await page.locator('[data-action="backup-pick-file"]').click()
  const err = page.locator('[data-backup-validate-error]')
  await expect(err).toBeVisible()
  await expect(err).toContainText('integrity_check gagal')
  await expect(page.locator('[data-restore-validation]')).toHaveCount(0)
})

test('Import/Export: pilih bagian + format, export tersimpan, import dengan preview & konfirmasi', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Ekspor', draftRequirements: 2, endpoints: 3 }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/settings?tab=io')
  await expect(page.getByRole('tab', { name: 'Import/Export' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.locator('[data-export-project-name]')).toHaveText('Proyek Ekspor')

  // Pilihan format lengkap (7 format).
  const format = page.locator('[data-export-format]')
  await expect(format.locator('option')).toHaveCount(7)

  // Pilih bagian tertentu + format HTML.
  await page.locator('[data-export-section="entire"]').uncheck()
  await page.locator('[data-export-section="requirements"]').check()
  await page.locator('[data-export-section="backend"]').check()
  await format.selectOption('html')
  await page.locator('[data-action="export-run"]').click()
  await expect(page.locator('[data-export-success]')).toContainText('myflow-proyek-ekspor-multiple-')
  await expect(page.locator('[data-export-success]')).toContainText('.html')

  // Entire Project + format ZIP.
  await page.locator('[data-export-section="entire"]').check()
  await expect(page.locator('[data-export-section="requirements"]')).not.toBeChecked()
  await format.selectOption('zip')
  await page.locator('[data-action="export-run"]').click()
  await expect(page.locator('[data-export-success]')).toContainText('myflow-proyek-ekspor-entire-')
  await expect(page.locator('[data-export-success]')).toContainText('.zip')

  // Import: dialog buka → preview isi → konfirmasi → hasil.
  await page.locator('[data-action="import-pick"]').click()
  const preview = page.locator('[data-import-preview]')
  await expect(preview).toBeVisible()
  await expect(preview.locator('[data-import-project-name]')).toHaveText('Proyek Ekspor (Impor)')
  await expect(preview.locator('[data-import-file]')).toHaveText('import-proyek.zip')
  await expect(preview).toContainText('requirements (2)')
  await expect(preview).toContainText('backend (0)')
  await expect(preview.locator('[data-import-warnings]')).toContainText('knowledge_index')

  await preview.locator('[data-action="import-open"]').click()
  const dialog = page.getByRole('dialog', { name: 'Konfirmasi Import' })
  await expect(dialog).toContainText('Proyek Ekspor (Impor)')
  await dialog.locator('[data-action="import-confirm-submit"]').click()
  const result = page.getByRole('dialog', { name: 'Import Berhasil' })
  await expect(result).toBeVisible()
  await expect(result).toContainText('Proyek Ekspor (Impor)')
  await expect(result).toContainText('Dibangun ulang')
  await result.locator('[data-action="import-result-close"]').click()
  await expect(result).toBeHidden()

  // Proyek hasil impor muncul di Project Switcher.
  await page.getByRole('button', { name: 'Ganti proyek aktif' }).click()
  await expect(page.getByText('Proyek Ekspor (Impor)').first()).toBeVisible()
  expect(pageErrors).toEqual([])
})
