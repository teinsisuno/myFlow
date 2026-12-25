import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('MCP & Local API: opt-in berkonfirmasi, token sekali tampil lalu tersamar, revoke', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Integrasi' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/settings?tab=mcp')
  await expect(page.getByRole('tab', { name: 'MCP & Local API' })).toHaveAttribute('aria-selected', 'true')

  // Nonaktif by default, URL loopback & contoh konfigurasi klien.
  await expect(page.locator('[data-mcp-status]')).toHaveText('Nonaktif')
  await expect(page.locator('[data-mcp-url]')).toHaveText('http://127.0.0.1:34115/mcp')
  await expect(page.locator('[data-mcp-config-example]')).toContainText('"mcpServers"')
  await expect(page.locator('[data-mcp-config-example]')).toContainText('Bearer <token-anda>')
  await expect(page.locator('[data-local-status]')).toHaveText('Nonaktif')

  // Enable MCP = protected action: wajib konfirmasi.
  await page.locator('[data-action="mcp-enable"]').click()
  const enableDialog = page.getByRole('dialog', { name: 'Aktifkan MCP Server' })
  await expect(enableDialog).toContainText('protected action')
  await enableDialog.locator('[data-action="confirm-dialog-submit"]').click()
  await expect(enableDialog).toBeHidden()
  await expect(page.locator('[data-mcp-status]')).toHaveText('Aktif — berjalan')
  await expect(page.locator('[data-mcp-port]')).toBeDisabled()

  // Generate token: tampil sekali.
  await page.locator('#mcp-token-label').fill('OpenCode lokal')
  await page.locator('[data-mcp-token-scope]').selectOption('read_write')
  await page.locator('[data-mcp-token-project]').selectOption('p1')
  await page.locator('[data-action="mcp-token-generate"]').click()
  await expect(page.locator('[data-mcp-new-token]')).toBeVisible()
  const rawToken = ((await page.locator('[data-mcp-token-value]').textContent()) ?? '').trim()
  expect(rawToken).toMatch(/^mfmcp_mock_/)

  // Daftar token hanya tersamar; token asli tidak ada di daftar maupun mock storage.
  await expect(page.locator('[data-token-id]')).toHaveCount(1)
  await expect(page.locator('[data-token-id]')).toContainText('OpenCode lokal')
  await expect(page.locator('[data-token-id]')).toContainText('mfmcp_••••••••')
  await expect(page.locator('[data-token-id]')).toContainText('Proyek Integrasi')
  expect((await page.locator('[data-token-id]').textContent()) ?? '').not.toContain(rawToken)
  const storage = await page.evaluate(() => sessionStorage.getItem('myflow-e2e-mock-state') ?? '')
  expect(storage).not.toContain(rawToken)

  // Tutup panel sekali-tampil → token hilang dari DOM dan tetap tersamar.
  await page.locator('[data-action="mcp-dismiss-token"]').click()
  await expect(page.locator('[data-mcp-new-token]')).toHaveCount(0)
  expect(await page.content()).not.toContain(rawToken)
  await expect(page.locator('[data-token-id]')).toContainText('mfmcp_••••••••')

  // Ubah scope token lewat daftar (McpPermissionsSet).
  await page.locator('[data-perm-scope]').selectOption('read')

  // Revoke dengan konfirmasi.
  await page.locator('[data-action="mcp-token-revoke"]').click()
  const revokeDialog = page.getByRole('dialog', { name: 'Cabut Token' })
  await expect(revokeDialog).toContainText('OpenCode lokal')
  await revokeDialog.locator('[data-action="confirm-dialog-submit"]').click()
  await expect(page.locator('[data-token-id]')).toContainText('Dicabut')
  await expect(page.locator('[data-action="mcp-token-revoke"]')).toHaveCount(0)

  // Disable MCP.
  await page.locator('[data-action="mcp-disable"]').click()
  await page
    .getByRole('dialog', { name: 'Nonaktifkan MCP Server' })
    .locator('[data-action="confirm-dialog-submit"]')
    .click()
  await expect(page.locator('[data-mcp-status]')).toHaveText('Nonaktif')

  // Local API opt-in dengan konfirmasi + token sekali tampil.
  await page.locator('[data-action="local-enable"]').click()
  const localDialog = page.getByRole('dialog', { name: 'Aktifkan Local API' })
  await expect(localDialog).toContainText('protected action')
  await localDialog.locator('[data-action="confirm-dialog-submit"]').click()
  await expect(page.locator('[data-local-status]')).toHaveText('Aktif — berjalan')
  await page.locator('#local-token-label').fill('CLI Lokal')
  await page.locator('[data-action="local-token-generate"]').click()
  await expect(page.locator('[data-local-new-token]')).toBeVisible()
  const rawLocal = ((await page.locator('[data-local-token-value]').textContent()) ?? '').trim()
  expect(rawLocal).toMatch(/^mflapi_mock_/)
  await page.locator('[data-action="local-dismiss-token"]').click()
  await expect(page.locator('[data-local-new-token]')).toHaveCount(0)
  expect(await page.content()).not.toContain(rawLocal)
  await expect(page.locator('[data-local-token-id]')).toContainText('mflapi_••••••••')

  // Reload: status & token tersamar bertahan, token asli tidak pernah muncul lagi.
  await page.reload()
  await expect(page.locator('[data-local-status]')).toHaveText('Aktif — berjalan')
  await expect(page.locator('[data-local-token-id]')).toContainText('mflapi_••••••••')
  await expect(page.locator('[data-mcp-status]')).toHaveText('Nonaktif')
  await expect(page.locator('[data-token-id]')).toContainText('Dicabut')
  expect(await page.content()).not.toContain(rawToken)
  expect(await page.content()).not.toContain(rawLocal)
  expect(pageErrors).toEqual([])
})

test('Agent tab: OpenCode Adapter feature flag off → on → off dengan status jujur', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek OpenCode' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/settings?tab=agent')
  await expect(page.getByRole('tab', { name: 'Agent & Permission' })).toHaveAttribute('aria-selected', 'true')

  await expect(page.locator('[data-opencode-section]')).toBeVisible()
  await expect(page.locator('[data-opencode-status]')).toHaveText('Nonaktif (default)')
  await expect(page.locator('[data-opencode-reason]')).toContainText('dinonaktifkan')
  await expect(page.locator('[data-opencode-version]')).toHaveText('—')

  await page.locator('[data-action="opencode-toggle"]').click()
  const dialog = page.getByRole('dialog', { name: 'Aktifkan OpenCode Adapter' })
  await expect(dialog).toContainText('eksperimental')
  await dialog.locator('[data-action="opencode-confirm"]').click()
  await expect(dialog).toBeHidden()
  await expect(page.locator('[data-opencode-status]')).toHaveText('Tersedia')
  await expect(page.locator('[data-opencode-version]')).toHaveText('v2.0.16')
  await expect(page.locator('[data-opencode-enabled]')).toContainText('experimental.opencode.enabled = true')
  await expect(page.locator('[data-action="opencode-toggle"]')).toContainText('Nonaktifkan OpenCode Adapter')

  // Reload mempertahankan feature flag.
  await page.reload()
  await expect(page.locator('[data-opencode-status]')).toHaveText('Tersedia')

  await page.locator('[data-action="opencode-toggle"]').click()
  await page
    .getByRole('dialog', { name: 'Nonaktifkan OpenCode Adapter' })
    .locator('[data-action="opencode-confirm"]')
    .click()
  await expect(page.locator('[data-opencode-status]')).toHaveText('Nonaktif (default)')
  expect(pageErrors).toEqual([])
})
