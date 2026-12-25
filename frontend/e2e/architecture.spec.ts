import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('tambah decision → lock → edit ditolak → export menghasilkan markdown', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Arsitektur' }],
    settings: { 'ui.last_project_id': 'p1' },
    aiProviders: [{ id: 'prov-1', name: 'Mock Provider', baseUrl: 'http://127.0.0.1:9' }],
    aiModels: [{ id: 'model-1', providerId: 'prov-1', modelId: 'mock-model-1', displayName: 'Mock Model' }],
    projectDefaults: { p1: 'model-1' },
  })
  await page.goto('/#/architecture')
  await expect(page.locator('header h1')).toHaveText('Diskusi Arsitektur')

  // Chat: pesan pengguna tersimpan dan tampil; selector AI nonaktif dengan alasan.
  await page.locator('#arch-chat-input').fill('Gunakan SQLite untuk data lokal')
  await page.locator('[data-action="send"]').click()
  await expect(page.locator('[data-chat-messages]')).toContainText('Gunakan SQLite untuk data lokal')
  await expect(page.locator('#arch-chat-input')).toHaveValue('')
  await expect(page.locator('#arch-provider')).toBeDisabled()
  await expect(page.locator('#arch-provider')).toHaveAttribute(
    'title',
    'Dipilih dari Settings proyek',
  )

  // Tambah keputusan arsitektur.
  await page.getByRole('button', { name: 'Tambah Keputusan' }).click()
  const dialog = page.getByRole('dialog', { name: 'Keputusan Baru' })
  await dialog.getByLabel('Judul').fill('Pakai SQLite')
  await dialog.getByLabel('Deskripsi').fill('Database lokal')
  await dialog.getByLabel('Rasional').fill('Ringan dan andal')
  await dialog.getByLabel('Alternatif').fill('PostgreSQL\nMySQL')
  await dialog.getByRole('button', { name: 'Simpan' }).click()
  await expect(dialog).toBeHidden()

  const row = page.locator('[data-decision-id]').first()
  await expect(row).toContainText('ADR-001')
  await expect(row).toContainText('Pakai SQLite')
  await expect(row).toContainText('Draft')

  // Setujui lalu kunci.
  await row.getByRole('button', { name: 'Setujui' }).click()
  await expect(row).toContainText('Disetujui')
  await expect(row.getByRole('button', { name: 'Setujui' })).toHaveCount(0)

  await row.getByRole('button', { name: 'Kunci', exact: true }).click()
  await expect(row.locator('[data-locked="true"]')).toContainText('LOCKED')
  await expect(row).toContainText('Terkunci')
  await expect(row.getByRole('button', { name: 'Ubah' })).toHaveCount(0)
  await expect(row.getByRole('button', { name: 'Hapus' })).toHaveCount(0)
  await expect(row.getByRole('button', { name: 'Buka Kunci' })).toBeVisible()

  // Coba update langsung ke binding: keputusan locked ditolak backend (mock setia aturan).
  const editError = await page.evaluate(async () => {
    const app = (
      window as unknown as {
        go: {
          main: {
            App: {
              DecisionsList: (projectId: string, status: string) => Promise<Array<{ id: string }>>
              DecisionsUpdate: (
                projectId: string,
                id: string,
                input: Record<string, unknown>,
              ) => Promise<unknown>
            }
          }
        }
      }
    ).go.main.App
    try {
      const rows = await app.DecisionsList('p1', '')
      await app.DecisionsUpdate('p1', rows[0].id, {
        title: 'Diubah paksa',
        description: '',
        rationale: '',
        alternatives: [],
      })
      return 'NO_ERROR'
    } catch (e) {
      return String(e)
    }
  })
  expect(editError).toContain('MF-VAL-400')
  expect(editError).toContain('terkunci')

  // Dialog buka kunci memerlukan konfirmasi; batal mempertahankan status terkirim.
  await row.getByRole('button', { name: 'Buka Kunci' }).click()
  const unlockDialog = page.getByRole('dialog', { name: 'Buka Kunci Keputusan' })
  await expect(unlockDialog).toBeVisible()
  await expect(unlockDialog).toContainText('ADR-001')
  await unlockDialog.getByRole('button', { name: 'Batal' }).click()
  await expect(unlockDialog).toBeHidden()
  await expect(row.locator('[data-locked="true"]')).toBeVisible()

  // Export Markdown memuat keputusan locked.
  await page.locator('[data-right-tab="export"]').click()
  await page.locator('[data-export="markdown"]').click()
  const output = page.locator('[data-export-output]')
  await expect(output).toBeVisible()
  await expect(output).toContainText('# Arsitektur Proyek — Proyek Arsitektur')
  await expect(output).toContainText('### ADR-001 — Pakai SQLite')
  await expect(output).toContainText('**LOCKED**')
  await expect(output).toContainText('- PostgreSQL')
  await expect(page.locator('[data-export-filename]')).toHaveText('arsitektur-proyek-arsitektur.md')

  // Reload: diskusi & keputusan terkunci tetap tampil; edit paksa tidak pernah tersimpan.
  await page.reload()
  await expect(page.locator('header h1')).toHaveText('Diskusi Arsitektur')
  await expect(page.locator('[data-chat-messages]')).toContainText('Gunakan SQLite untuk data lokal')
  const reloadedRow = page.locator('[data-decision-id]').first()
  await expect(reloadedRow.locator('[data-locked="true"]')).toContainText('LOCKED')
  await expect(reloadedRow).toContainText('Pakai SQLite')
  await expect(reloadedRow).not.toContainText('Diubah paksa')

  expect(pageErrors).toEqual([])
})
