import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('DEBUG canvas: error tombol ber-ID tertangkap → overlay & DebugErrorSave → highlight → dedupe → Error History → resolve → Open Issues bersih', async ({
  page,
}) => {
  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Debug' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/ui-ux')
  await expect(page.locator('header h1')).toHaveText('Desain UI/UX')

  // Buat halaman dengan dua tombol ber-ID: satu melempar error, satu console.warn.
  await page.locator('[data-action="new-page"]').click()
  await page.locator('#page-name').fill('Debug Halaman')
  await page.locator('#page-route').fill('/debug')
  await page.locator('[data-action="submit-page"]').click()
  await expect(page.locator('[data-page-id]')).toHaveCount(1)

  const html = `<!doctype html>
<html lang="id">
<head><meta charset="utf-8"><title>Debug Halaman</title></head>
<body>
  <main data-myflow-id="debug-main-01">
    <button id="boom" data-myflow-id="debug-btn-01" onclick="throw new Error('Tombol rusak')">Rusak</button>
    <button id="warn" data-myflow-id="debug-btn-02" onclick="console.warn('Peringatan tombol')">Peringatkan</button>
  </main>
</body>
</html>`
  await page.locator('#ui-html-editor').fill(html)
  await page.locator('[data-action="apply-html"]').click()
  await expect(page.locator('[data-save-status]')).toContainText('versi 2')

  // Aktifkan mode DEBUG: tombol DEBUG aktif dan overlay muncul.
  await page.locator('[data-mode="debug"]').click()
  await expect(page.locator('[data-mode="debug"]')).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('[data-debug-overlay]')).toBeVisible()
  await expect(page.locator('[data-debug-overlay]')).toContainText('Belum ada error runtime')

  const frame = page.frameLocator('iframe[data-sandbox-frame]')
  await expect(frame.locator('#boom')).toBeVisible()

  // Klik tombol yang melempar error → error masuk overlay dengan node_key benar.
  await frame.locator('#boom').click()
  const overlay = page.locator('[data-debug-overlay]')
  const boomItem = overlay.locator('[data-debug-error-id]', { hasText: 'Tombol rusak' })
  await expect(boomItem).toHaveCount(1)
  await expect(boomItem.locator('[data-debug-node]')).toHaveText('debug-btn-01')
  await expect(boomItem.locator('[data-debug-occurrence]')).toContainText('×1')
  await expect(overlay.locator('[data-debug-stack]')).toContainText('Tombol rusak')
  await expect(overlay.locator('[data-debug-detail-field="nodeKey"]')).toContainText('debug-btn-01')
  await expect(overlay.locator('[data-debug-detail-field="source"]')).toContainText('canvas')

  // Node bermasalah disorot outline #EF4444 di kanvas.
  const boomButton = frame.locator('[data-myflow-id="debug-btn-01"]')
  await expect(boomButton).toHaveAttribute('data-mf-error-highlight', '1')
  await expect
    .poll(async () => boomButton.evaluate((el) => getComputedStyle(el).outlineColor))
    .toBe('rgb(239, 68, 68)')

  // Klik lagi → kejadian berulang didedupe (satu item, counter ×2).
  await frame.locator('#boom').click()
  await expect(boomItem).toHaveCount(1)
  await expect(boomItem.locator('[data-debug-occurrence]')).toContainText('×2')

  // console.warn tombol kedua → error warning dengan node_key tombol tersebut.
  await frame.locator('#warn').click()
  const warnItem = overlay.locator('[data-debug-error-id]', { hasText: 'Peringatan tombol' })
  await expect(warnItem).toHaveCount(1)
  await expect(warnItem.locator('[data-debug-node]')).toHaveText('debug-btn-02')
  await expect(warnItem).toHaveAttribute('data-debug-severity', 'warning')
  await expect(
    frame.locator('[data-myflow-id="debug-btn-02"]'),
  ).toHaveAttribute('data-mf-error-highlight', '1')
  await expect(boomButton).not.toHaveAttribute('data-mf-error-highlight', '1')

  // Error History menampilkan kedua error; resolve eksplisit lewat tombol.
  await page.locator('[data-tab="errors"]').click()
  const history = page.locator('[data-panel-content="errors"]')
  await expect(history.locator('[data-debug-error-id]')).toHaveCount(2)

  const warnRow = history.locator('[data-debug-error-id]', { hasText: 'Peringatan tombol' })
  await warnRow.locator('[data-action="resolve-error"]').click()
  await expect(
    history.locator('[data-debug-error-id]', { hasText: 'Peringatan tombol' }),
  ).toHaveAttribute('data-debug-error-status', 'resolved')

  const boomRow = history.locator('[data-debug-error-id]', { hasText: 'Tombol rusak' })
  await boomRow.locator('[data-action="resolve-error"]').click()
  await expect(
    history.locator('[data-debug-error-id]', { hasText: 'Tombol rusak' }),
  ).toHaveAttribute('data-debug-error-status', 'resolved')

  // Filter status open tidak lagi menampilkan error yang sudah selesai.
  await history.locator('#debug-filter-status').selectOption('open')
  await expect(history.locator('[data-debug-empty]')).toBeVisible()
  await expect(history.locator('[data-debug-error-id]')).toHaveCount(0)

  // Dashboard Open Issues bersih setelah semua error di-resolve.
  await page.goto('/#/dashboard')
  await expect(page.locator('[data-widget="openIssues"]')).toContainText('Tidak ada error terbuka')
  await expect(page.locator('[data-widget="openIssues"]')).toContainText('0')
})
