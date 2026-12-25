import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('AI providers: tambah provider → test koneksi → model → default proyek → reload', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek AI' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/settings?tab=ai')
  await expect(page.getByRole('tab', { name: 'AI Providers' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByText('Belum ada provider AI')).toBeVisible()

  // Tambah provider OpenAI dengan API key (password, tidak tampil ulang).
  await page.locator('[data-action="ai-add-provider"]').click()
  const providerDialog = page.getByRole('dialog', { name: 'Tambah Provider' })
  await providerDialog.locator('#ai-provider-kind').selectOption('openai')
  await providerDialog.locator('#ai-provider-name').fill('OpenAI Utama')
  await expect(providerDialog.locator('#ai-provider-api-key')).toHaveAttribute('type', 'password')
  const secret = 'sk-e2e-rahasia-123'
  await providerDialog.locator('#ai-provider-api-key').fill(secret)
  await providerDialog.locator('[data-action="ai-submit-provider"]').click()
  await expect(providerDialog).toBeHidden()

  const openaiRow = page.locator('[data-provider-id]', { hasText: 'OpenAI Utama' })
  await expect(openaiRow).toContainText('API key tersimpan')
  await expect(openaiRow).toContainText('Belum diuji')
  expect(await page.content()).not.toContain(secret)
  const bindingJson = await page.evaluate(async () => {
    const app = (
      window as unknown as {
        go: { main: { App: { AIProvidersList: () => Promise<unknown> } } }
      }
    ).go.main.App
    return JSON.stringify(await app.AIProvidersList())
  })
  expect(bindingJson).not.toContain(secret)
  expect(bindingJson).not.toContain('apiKey')
  const storage = await page.evaluate(() => sessionStorage.getItem('myflow-e2e-mock-state') ?? '')
  expect(storage).not.toContain(secret)

  // Test Connection menampilkan hasil & latency.
  await openaiRow.locator('[data-action="ai-test-provider"]').click()
  await expect(openaiRow).toContainText('Koneksi berhasil')
  await expect(openaiRow).toContainText('24 ms')

  // Edit provider: key tidak pernah ditampilkan ulang, placeholder tersimpan.
  await openaiRow.locator('[data-action="ai-edit-provider"]').click()
  const editDialog = page.getByRole('dialog', { name: 'Ubah Provider' })
  const keyInput = editDialog.locator('#ai-provider-api-key')
  await expect(keyInput).toHaveValue('')
  await expect(keyInput).toHaveAttribute('type', 'password')
  await expect(keyInput).toHaveAttribute('placeholder', 'Tersimpan — isi untuk mengganti')
  await editDialog.locator('#ai-provider-name').fill('OpenAI Baru')
  await editDialog.locator('[data-action="ai-submit-provider"]').click()
  await expect(editDialog).toBeHidden()
  const renamedRow = page.locator('[data-provider-id]', { hasText: 'OpenAI Baru' })
  await expect(renamedRow).toContainText('API key tersimpan')

  // Tambah model.
  await page.locator('[data-action="ai-add-model"]').click()
  const modelDialog = page.getByRole('dialog', { name: 'Tambah Model' })
  await modelDialog.locator('#ai-model-provider').selectOption({ label: 'OpenAI Baru (OpenAI)' })
  await modelDialog.locator('#ai-model-id').fill('gpt-4o-mini')
  await modelDialog.locator('#ai-model-display-name').fill('GPT 4o Mini')
  await modelDialog.locator('#ai-model-context-budget').fill('32000')
  await modelDialog.locator('#ai-model-max-output').fill('2048')
  await modelDialog.locator('#ai-model-supports-schema').check()
  await modelDialog.locator('[data-action="ai-submit-model"]').click()
  await expect(modelDialog).toBeHidden()
  const modelRow = page.locator('[data-model-row-id]', { hasText: 'GPT 4o Mini' })
  await expect(modelRow).toContainText('gpt-4o-mini')
  await expect(modelRow).toContainText('32000')
  await expect(modelRow).toContainText('2048')
  await expect(modelRow).toContainText('JSON Schema')

  // Pilih model default proyek (project_settings).
  await expect(page.locator('#ai-default-model')).toBeEnabled()
  await page.locator('#ai-default-model').selectOption({ label: 'GPT 4o Mini — OpenAI Baru (gpt-4o-mini)' })
  await expect(page.getByText('Model default tersimpan.')).toBeVisible()

  // Provider Ollama + daftar model remote.
  await page.locator('[data-action="ai-add-provider"]').click()
  await providerDialog.locator('#ai-provider-kind').selectOption('ollama')
  await providerDialog.locator('#ai-provider-name').fill('Ollama Lokal')
  await providerDialog.locator('[data-action="ai-submit-provider"]').click()
  await expect(providerDialog).toBeHidden()
  const ollamaRow = page.locator('[data-provider-id]', { hasText: 'Ollama Lokal' })
  await expect(ollamaRow).toContainText('Tanpa API key')
  await ollamaRow.locator('[data-action="ai-remote-models"]').click()
  await expect(ollamaRow).toContainText('llama3:8b')
  await ollamaRow.locator('[data-action="ai-use-remote-model"][data-model-id="qwen2.5:7b"]').click()
  const prefillDialog = page.getByRole('dialog', { name: 'Tambah Model' })
  await expect(prefillDialog.locator('#ai-model-id')).toHaveValue('qwen2.5:7b')
  await prefillDialog.locator('[data-action="ai-submit-model"]').click()
  await expect(prefillDialog).toBeHidden()
  await expect(page.locator('[data-model-row-id]', { hasText: 'qwen2.5:7b' })).toBeVisible()

  // Hapus API key lewat konfirmasi.
  await renamedRow.locator('[data-action="ai-clear-key"]').click()
  const clearDialog = page.getByRole('dialog', { name: 'Hapus API Key' })
  await expect(clearDialog).toContainText('OpenAI Baru')
  await clearDialog.locator('[data-action="ai-confirm-action"]').click()
  await expect(clearDialog).toBeHidden()
  await expect(renamedRow).toContainText('Tanpa API key')
  await expect(renamedRow).toContainText('Belum diuji')
  await expect(renamedRow).not.toContainText('Koneksi berhasil')

  // Reload: konfigurasi & default model bertahan.
  await page.reload()
  await expect(page.locator('[data-provider-id]', { hasText: 'OpenAI Baru' })).toContainText('Tanpa API key')
  await expect(page.locator('[data-model-row-id]', { hasText: 'GPT 4o Mini' })).toBeVisible()
  await expect(page.locator('[data-model-row-id]', { hasText: 'qwen2.5:7b' })).toBeVisible()
  await expect
    .poll(async () => (await page.locator('#ai-default-model option:checked').textContent()) ?? '')
    .toContain('GPT 4o Mini')
  expect(await page.content()).not.toContain(secret)

  // Hapus model lalu provider (dengan konfirmasi).
  const qwenRow = page.locator('[data-model-row-id]', { hasText: 'qwen2.5:7b' })
  await qwenRow.locator('[data-action="ai-delete-model"]').click()
  const deleteModelDialog = page.getByRole('dialog', { name: 'Hapus Model' })
  await deleteModelDialog.locator('[data-action="ai-confirm-action"]').click()
  await expect(deleteModelDialog).toBeHidden()
  await expect(qwenRow).toHaveCount(0)

  const ollamaReloaded = page.locator('[data-provider-id]', { hasText: 'Ollama Lokal' })
  await ollamaReloaded.locator('[data-action="ai-delete-provider"]').click()
  const deleteProviderDialog = page.getByRole('dialog', { name: 'Hapus Provider' })
  await deleteProviderDialog.locator('[data-action="ai-confirm-action"]').click()
  await expect(deleteProviderDialog).toBeHidden()
  await expect(ollamaReloaded).toHaveCount(0)

  expect(pageErrors).toEqual([])
})
