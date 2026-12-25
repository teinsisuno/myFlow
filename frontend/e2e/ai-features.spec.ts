import { expect, test } from '@playwright/test'
import { installWailsMock, type MockSeed } from './wails-mock'

function aiSeed(overrides: Partial<MockSeed> = {}): MockSeed {
  return {
    projects: [{ id: 'p1', name: 'Proyek AI E2E' }],
    settings: { 'ui.last_project_id': 'p1' },
    aiProviders: [{ id: 'prov-1', name: 'Mock Provider', baseUrl: 'http://127.0.0.1:9' }],
    aiModels: [{ id: 'model-1', providerId: 'prov-1', modelId: 'mock-model-1', displayName: 'Mock Model' }],
    projectDefaults: { p1: 'model-1' },
    ...overrides,
  }
}

test('The Idea: aksi AI menghasilkan draft & usulan, disetujui menjadi requirement approved dan persisten', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, aiSeed())
  await page.goto('/#/idea')

  const actions = page.locator('[data-idea-ai-actions]')
  await expect(actions).toBeVisible()
  await expect(actions.locator('[data-ai-unavailable]')).toHaveCount(0)

  // Tanpa provider, tombol AI menampilkan state belum terkonfigurasi + tautan Settings.
  await actions.locator('[data-ai-action="analyze"]').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await dialog.locator('#idea-ai-instruction').fill('fokus pada alur login')
  await dialog.locator('[data-action="ai-run"]').click()
  await expect(actions.locator('[data-ai-result-done]')).toBeVisible()

  // Tab Usulan AI: draft requirement AI menunggu persetujuan per item + usulan temuan.
  await page.locator('[data-tab="ai"]').click()
  const panel = page.locator('[data-idea-ai-panel]')
  const draftItem = panel.locator('[data-ai-item-kind="requirement"]')
  await expect(draftItem).toHaveCount(1)
  await expect(draftItem).toContainText('Login pengguna')

  // Insight proposal tampil sebagai usulan pending dengan tombol Setujui/Tolak.
  const insight = panel.locator('[data-proposal-type="idea_insight"]')
  await expect(insight).toHaveCount(1)
  await expect(insight).toContainText('Reset password')
  await expect(insight).toContainText('Brute force')

  await draftItem.locator('[data-action="idea-ai-approve"]').click()
  await expect(panel.locator('[data-ai-item-kind="requirement"]')).toHaveCount(0)

  // Requirement resmi kini approved di tab Requirements.
  await page.locator('[data-tab="requirements"]').click()
  await expect(page.locator('#idea-panel-requirements')).toContainText('Login pengguna')
  await expect(page.locator('#idea-panel-requirements')).toContainText('Disetujui')

  // Tolak usulan temuan → hilang tanpa mengubah data resmi.
  await page.locator('[data-tab="ai"]').click()
  await insight.locator('[data-action="ai-proposal-reject"]').click()
  const rejectDialog = page.getByRole('dialog')
  await rejectDialog.locator('#ai-proposal-note').fill('sudah dibahas')
  await rejectDialog.locator('[data-action="ai-proposal-reject-confirm"]').click()
  await expect(page.locator('[data-idea-ai-panel] [data-proposal-type="idea_insight"]')).toHaveCount(0)

  // Reload: keputusan persisten.
  await page.reload()
  await page.locator('[data-tab="requirements"]').click()
  await expect(page.locator('#idea-panel-requirements')).toContainText('Login pengguna')

  expect(pageErrors).toEqual([])
})

test('The Idea tanpa provider: tombol AI nonaktif dan menampilkan tautan Settings', async ({ page }) => {
  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Tanpa Provider' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/idea')
  const actions = page.locator('[data-idea-ai-actions]')
  await expect(actions.locator('[data-ai-unavailable]')).toContainText('Belum ada provider AI terkonfigurasi')
  await expect(actions.locator('[data-ai-settings-link]')).toHaveAttribute('href', /settings\?tab=ai/)
  await expect(actions.locator('[data-ai-action="analyze"]')).toHaveCount(0)
})

test('Architecture: kirim pesan → balasan AI tersimpan, Jadikan Keputusan, usulan keputusan disetujui', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, aiSeed())
  await page.goto('/#/architecture')

  await expect(page.locator('#arch-provider')).toContainText('Mock Provider')
  await expect(page.locator('#arch-model')).toContainText('Mock Model')
  await expect(page.locator('#arch-agent')).toContainText('Assistant')

  await page.locator('#arch-chat-input').fill('Arsitektur apa yang cocok?')
  await page.locator('[data-action="send"]').click()

  // Pesan pengguna + balasan assistant (markdown tersanitasi) tampil.
  await expect(page.locator('[data-message-id][data-role="user"]')).toContainText('Arsitektur apa yang cocok?')
  const assistant = page.locator('[data-message-id][data-role="assistant"]')
  await expect(assistant).toContainText('Rekomendasi arsitektur')
  await expect(assistant.locator('strong')).toContainText('arsitektur')

  // Tombol "Jadikan Keputusan" membuka form keputusan draft terisi dari pesan.
  await assistant.locator('[data-action="decision-from-message"]').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.locator('#decision-title')).toHaveValue(/Rekomendasi/)
  await dialog.getByRole('button', { name: 'Batal' }).click()
  await expect(dialog).toBeHidden()

  // Tab Usulan AI: usulkan keputusan → pending → setujui → keputusan draft dibuat.
  await page.locator('[data-right-tab="ai"]').click()
  const aiPanel = page.locator('[data-arch-ai-panel]')
  await aiPanel.locator('[data-action="arch-ai-extract"]').click()
  const prop = aiPanel.locator('[data-proposal-type="decision"]')
  await expect(prop).toHaveCount(1)
  await expect(prop).toContainText('Gunakan SQLite')
  await prop.locator('[data-action="ai-proposal-approve"]').click()
  const confirm = page.getByRole('dialog')
  await confirm.locator('#ai-proposal-note').fill('setuju')
  await confirm.locator('[data-action="ai-proposal-approve-confirm"]').click()
  await expect(aiPanel.locator('[data-proposal-type="decision"]')).toHaveCount(0)

  await page.locator('[data-right-tab="decisions"]').click()
  const decision = page.locator('[data-decision-id]')
  await expect(decision).toHaveCount(1)
  await expect(decision).toContainText('Gunakan SQLite')
  await expect(decision).toContainText('Draft')

  expect(pageErrors).toEqual([])
})

test('Design System: instruksi AI → diff sebelum/sesudah → setujui → token berubah & revisi baru', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, aiSeed())
  await page.goto('/#/design-system')

  await expect(page.locator('[data-token-value="color-primary"]')).toHaveValue('#3b82f6')
  await expect(page.locator('[data-design-ai-version]')).toContainText('0')
  const section = page.locator('[data-design-ai-section]')
  await section.locator('#design-ai-instruction').fill('buat warna primary lebih kontras')
  await section.locator('[data-action="design-ai-patch"]').click()

  const prop = section.locator('[data-proposal-type="design_tokens_patch"]')
  await expect(prop).toHaveCount(1)
  const diff = prop.locator('[data-token-diff="color-primary"]')
  await expect(diff.locator('[data-diff-before]')).toContainText('#3b82f6')
  await expect(diff.locator('[data-diff-after]')).toContainText('#111827')

  // Belum berubah sebelum disetujui.
  await expect(page.locator('[data-token-value="color-primary"]')).toHaveValue('#3b82f6')

  await prop.locator('[data-action="ai-proposal-approve"]').click()
  const dialog = page.getByRole('dialog')
  await dialog.locator('[data-action="ai-proposal-approve-confirm"]').click()
  await expect(section.locator('[data-proposal-type="design_tokens_patch"]')).toHaveCount(0)

  await expect(page.locator('[data-token-value="color-primary"]')).toHaveValue('#111827')
  await expect(page.locator('[data-design-ai-version]')).toContainText('1')
  expect(pageErrors).toEqual([])
})

test('UI/UX generate halaman → pratinjau → setujui → halaman & key valid tersimpan; Backend usulan binding', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, aiSeed())
  await page.goto('/#/ui-ux')
  await page.locator('[data-tab="ai"]').click()

  const aiPanel = page.locator('[data-ux-ai-panel]')
  await aiPanel.locator('#ux-ai-new-name').fill('Katalog Produk')
  await aiPanel.locator('#ux-ai-new-route').fill('/katalog')
  await aiPanel.locator('#ux-ai-new-description').fill('Halaman katalog produk dengan tombol aksi')
  await aiPanel.locator('[data-action="ux-ai-generate-page"]').click()
  await expect(aiPanel.locator('[data-ai-result-done]')).toBeVisible()

  const prop = aiPanel.locator('[data-proposal-type="ui_page_generation"]')
  await expect(prop).toHaveCount(1)
  await expect(prop).toContainText('Halaman baru')
  await expect(prop).toContainText('Katalog Produk')

  // Pratinjau sandbox memuat HTML usulan.
  await prop.locator('[data-action="ai-proposal-preview"]').click()
  const previewFrame = prop.locator('[data-proposal-preview] iframe')
  await expect(previewFrame).toBeVisible()
  await expect(previewFrame).toHaveAttribute('sandbox', 'allow-scripts')
  await expect(previewFrame).toHaveAttribute('srcdoc', /ai-page-main-01/)

  await prop.locator('[data-action="ai-proposal-approve"]').click()
  const dialog = page.getByRole('dialog')
  await dialog.locator('#ai-proposal-note').fill('halaman ok')
  await dialog.locator('[data-action="ai-proposal-approve-confirm"]').click()
  await expect(aiPanel.locator('[data-proposal-type="ui_page_generation"]')).toHaveCount(0)

  // Halaman baru tersimpan di sidebar & editor HTML berisi key valid + key sistem baru.
  const pageItem = page.locator('[data-page-id]', { hasText: 'Katalog Produk' })
  await expect(pageItem).toHaveCount(1)
  await expect(page.locator('#ui-html-editor')).toHaveValue(/ai-page-main-01/)
  await expect(page.locator('#ui-html-editor')).toHaveValue(/ai-page-btn-01/)
  await expect(page.locator('#ui-html-editor')).toHaveValue(/page-input-\d+/)

  // Backend Wiring: usulan binding untuk node hasil generate → setujui → binding draft.
  await page.goto('/#/backend-wiring')
  await page.locator('[data-node-key="ai-page-btn-01"]').click()
  const drawer = page.locator('[data-spec-drawer]')
  const aiSection = drawer.locator('[data-ai-binding-section]')
  await expect(aiSection).toBeVisible()
  await aiSection.locator('#backend-ai-instruction').fill('binding simpan produk')
  await expect(aiSection.locator('[data-action="backend-ai-binding-draft"]')).toBeVisible()
  await aiSection.locator('[data-action="backend-ai-binding-draft"]').click()

  const bindingProp = aiSection.locator('[data-proposal-type="binding_draft"]')
  await expect(bindingProp).toHaveCount(1)
  await expect(bindingProp).toContainText('ai-page-btn-01')
  await expect(bindingProp).toContainText('POST /api/ai-e-btn-01')

  await bindingProp.locator('[data-action="ai-proposal-approve"]').click()
  const confirm = page.getByRole('dialog')
  await confirm.locator('[data-action="ai-proposal-approve-confirm"]').click()
  await expect(aiSection.locator('[data-proposal-type="binding_draft"]')).toHaveCount(0)

  const bindingItem = drawer.locator('[data-binding-id][data-binding-status="draft"]')
  await expect(bindingItem).toHaveCount(1)
  await expect(bindingItem).toContainText('POST /api/ai-e-btn-01')

  expect(pageErrors).toEqual([])
})
