import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('Diskusi Arsitektur: 3 dokumen berversi → revisi → final → gate Design System → export → reset', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Arsitektur', ideaComplete: true }],
    settings: { 'ui.last_project_id': 'p1' },
    aiProviders: [{ id: 'prov-1', name: 'Mock Provider', baseUrl: 'http://127.0.0.1:9' }],
    aiModels: [{ id: 'model-1', providerId: 'prov-1', modelId: 'mock-model-1', displayName: 'Mock Model' }],
    projectDefaults: { p1: 'model-1' },
  })
  await page.goto('/#/architecture')
  await expect(page.locator('header h1')).toHaveText('Diskusi Arsitektur')

  // Tab dokumen + export baru; tab AI lama tidak ada.
  const rightTabs = page.locator('[role="tab"]')
  await expect(rightTabs).toHaveCount(4)
  const tabIds = await rightTabs.evaluateAll((els) => els.map((el) => el.getAttribute('data-right-tab')))
  expect(tabIds).toEqual(['decisions', 'structure', 'db_diagram', 'export'])
  await expect(page.locator('[data-right-tab="ai"]')).toHaveCount(0)
  await expect(page.locator('[data-right-tab="decisions"]')).toHaveAttribute('aria-selected', 'true')

  // Chat diskusi → balasan tersimpan + 3 dokumen draft v1 terisi.
  await page.locator('#arch-chat-input').fill('Rancang arsitektur aplikasi kasir')
  await page.locator('[data-action="send"]').click()
  await expect(page.locator('[data-message-id][data-role="user"]')).toContainText('Rancang arsitektur aplikasi kasir')
  await expect(page.locator('[data-message-id][data-role="assistant"]')).toContainText('Rekomendasi arsitektur')
  await expect(page.locator('[data-chat-sync-warning]')).toHaveCount(0)
  await expect(page.locator('[data-doc-panel]')).toContainText('Pakai SQLite')
  await expect(page.locator('[data-doc-status]')).toContainText('Draft v1')

  // Revisi chat di tab Keputusan → konten berubah, tetap Draft v1.
  await page.locator('[data-doc-revise-input]').fill('Tambah keputusan REST')
  await page.locator('[data-action="revise-doc"]').click()
  await expect(page.locator('[data-doc-panel]')).toContainText('Tambah keputusan REST')
  await expect(page.locator('[data-doc-status]')).toContainText('Draft v1')

  // Setuju → Final v1.
  await page.locator('[data-action="approve-doc"]').click()
  await expect(page.locator('[data-doc-status]')).toContainText('Final v1')
  await expect(page.locator('[data-action="approve-doc"]')).toBeDisabled()

  // Struktur & Modul → setuju.
  await page.locator('[data-right-tab="structure"]').click()
  await expect(page.locator('[data-doc-panel]')).toContainText('Core')
  await page.locator('[data-action="approve-doc"]').click()
  await expect(page.locator('[data-doc-status]')).toContainText('Final v1')

  // Diagram DB → setuju.
  await page.locator('[data-right-tab="db_diagram"]').click()
  await expect(page.locator('[data-doc-mermaid]')).toContainText('erDiagram')
  await page.locator('[data-action="approve-doc"]').click()
  await expect(page.locator('[data-doc-status]')).toContainText('Final v1')

  // Gate: 3 dokumen final → Lanjut ke Design System aktif.
  const continueBtn = page.locator('[data-action="continue-design-system"]')
  await expect(continueBtn).toBeEnabled()
  await expect(continueBtn).toContainText('3/3 final')
  await continueBtn.click()
  await expect(page).toHaveURL(/#\/design-system/)
  await expect(page.locator('header h1')).toHaveText('Design System')

  // Kembali ke arsitektur → export memuat dokumen arsitektur.
  await page.goto('/#/architecture')
  await page.locator('[data-right-tab="export"]').click()
  await page.locator('[data-export="markdown"]').click()
  await expect(page.locator('[data-export-output]')).toContainText('## Dokumen Arsitektur')

  // Reset: batal tidak mengubah, konfirmasi mengosongkan diskusi + dokumen.
  await page.locator('[data-action="reset-architecture"]').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await page.locator('[data-action="cancel-reset"]').click()
  await expect(dialog).toBeHidden()
  await page.locator('[data-right-tab="decisions"]').click()
  await expect(page.locator('[data-doc-status]')).toContainText('Final v1')

  await page.locator('[data-action="reset-architecture"]').click()
  await page.locator('[data-action="confirm-reset"]').click()
  await expect(dialog).toBeHidden()
  await expect(page.locator('[data-doc-status]')).toContainText('Draft v1')
  await expect(page.locator('[data-doc-panel]')).toContainText('Belum ada keputusan dalam dokumen ini.')
  await expect(page.locator('[data-chat-messages]')).toContainText('Belum ada diskusi')
  await expect(page.locator('[data-action="continue-design-system"]')).toBeDisabled()

  // Reload: state reset dipersist.
  await page.reload()
  await expect(page.locator('[data-doc-status]')).toContainText('Draft v1')
  await expect(page.locator('[data-doc-panel]')).toContainText('Belum ada keputusan dalam dokumen ini.')

  // The Idea tidak ikut terhapus oleh reset.
  await page.goto('/#/idea')
  await expect(page.getByLabel('Apa yang ingin dibangun?')).toHaveValue('A')
  await expect(page.getByLabel('Masalah apa yang dihadapi?')).toHaveValue('B')
  await expect(page.getByLabel('Solusi yang diinginkan?')).toHaveValue('C')
  await expect(page.getByLabel('Gambaran hasil yang diharapkan?')).toHaveValue('D')

  expect(pageErrors).toEqual([])
})
