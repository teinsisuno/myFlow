import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('halaman UI/UX: terapkan HTML 2 ID → INSPECT → hapus ID → NODE_ID_LOST → hapus eksplisit → versi bertambah', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Toko' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/ui-ux')
  await expect(page.locator('header h1')).toHaveText('Desain UI/UX')

  // Buat halaman baru lewat sidebar.
  await page.locator('[data-action="new-page"]').click()
  await page.locator('#page-name').fill('Daftar Produk')
  await page.locator('#page-route').fill('/produk')
  await page.locator('[data-action="submit-page"]').click()
  await expect(page.locator('[data-page-id]')).toHaveCount(1)
  await expect(page.locator('[data-page-id]')).toContainText('Daftar Produk')
  await expect(page.locator('[data-page-version]')).toContainText('Versi 1')
  await expect(page.locator('#ui-html-editor')).toHaveValue(/<!doctype html>/)

  // Terapkan HTML dengan 2 data-myflow-id eksplisit (+ 1 tombol tanpa ID → diberi key sistem).
  const htmlV2 = `<!doctype html>
<html lang="id">
<head><meta charset="utf-8"><title>Daftar Produk</title></head>
<body>
  <main data-myflow-id="produk-main-01">
    <h1>Daftar Produk</h1>
    <button id="toggle" data-myflow-id="produk-btn-simpan-01" class="btn" onclick="this.textContent = this.textContent === 'Simpan' ? 'Tersimpan' : 'Simpan'">Simpan</button>
    <button id="auto" class="btn" onclick="this.textContent = 'Auto OK'">Otomatis</button>
  </main>
</body>
</html>`
  await page.locator('#ui-html-editor').fill(htmlV2)
  await expect(page.locator('[data-editor-dirty]')).toBeVisible()
  await page.locator('#ui-save-note').fill('Konten produk')
  await page.locator('[data-action="apply-html"]').click()
  await expect(page.locator('[data-save-status]')).toContainText('versi 2')
  await expect(page.locator('[data-page-version]')).toContainText('Versi 2')
  // Elemen tanpa ID (h1 & tombol "Otomatis") mendapat key sistem yang disuntikkan ke HTML.
  await expect(page.locator('[data-assigned-keys]')).toContainText('page-h1-01')
  await expect(page.locator('[data-assigned-keys]')).toContainText('page-button-01')
  await expect(page.locator('#ui-html-editor')).toHaveValue(/data-myflow-id="page-button-01"/)

  // PREVIEW: interaksi internal halaman berjalan di dalam iframe sandbox.
  const frame = page.frameLocator('iframe[data-sandbox-frame]')
  await expect(frame.locator('#toggle')).toBeVisible()
  await frame.locator('#toggle').click()
  await expect(frame.locator('#toggle')).toHaveText('Tersimpan')
  await frame.locator('#toggle').click()
  await expect(frame.locator('#toggle')).toHaveText('Simpan')
  await frame.locator('#auto').click()
  await expect(frame.locator('#auto')).toHaveText('Auto OK')

  // INSPECT: klik elemen mengirim node_key dan menampilkan info node yang benar
  // tanpa menjalankan aksi halaman.
  await page.locator('[data-mode="inspect"]').click()
  await expect(page.locator('[data-mode="inspect"]')).toHaveAttribute('aria-pressed', 'true')
  await frame.locator('#toggle').click()
  const inspector = page.locator('[data-node-inspector]')
  await expect(inspector.locator('[data-inspector-field="nodeKey"]')).toContainText('produk-btn-simpan-01')
  await expect(inspector.locator('[data-inspector-field="tag"]')).toContainText('button')
  await expect(inspector.locator('[data-inspector-field="label"]')).toContainText('Simpan')
  await expect(inspector.locator('[data-inspector-field="parent"]')).toContainText('produk-main-01')
  await expect(inspector.locator('[data-inspector-field="relations"]')).toContainText(
    'produk-main-01 → produk-btn-simpan-01',
  )
  await expect(inspector.locator('[data-inspector-field="classes"]')).toContainText('btn')
  await expect(inspector.locator('[data-inspector-field="bindings"]')).toContainText('Belum ada binding backend')
  await expect(frame.locator('#toggle')).toHaveText('Simpan')

  // Edit HTML menghapus salah satu ID → error NODE_ID_LOST tampil dengan daftar key.
  const htmlWithoutId = (await page.locator('#ui-html-editor').inputValue()).replace(
    ' data-myflow-id="produk-btn-simpan-01"',
    '',
  )
  expect(htmlWithoutId).not.toContain('produk-btn-simpan-01')
  await page.locator('#ui-html-editor').fill(htmlWithoutId)
  await page.locator('[data-action="apply-html"]').click()
  await expect(page.locator('[data-save-error]')).toContainText('ID node hilang dari HTML')
  await expect(page.locator('[data-lost-key]')).toHaveText('produk-btn-simpan-01')
  await expect(page.locator('[data-page-version]')).toContainText('Versi 2')

  // Hapus node secara eksplisit → simpan sukses → versi bertambah & node dapat key sistem baru.
  await page.locator('[data-action="allow-remove-keys"]').click()
  await expect(page.locator('[data-save-status]')).toContainText('versi 3')
  await expect(page.locator('[data-page-version]')).toContainText('Versi 3')
  await expect(page.locator('#ui-html-editor')).toHaveValue(/data-myflow-id="page-button-02"/)
  await expect(page.locator('[data-lost-keys]')).toHaveCount(0)

  // Riwayat versi menyimpan seluruh versi (tidak menghapus riwayat).
  await page.locator('[data-action="toggle-history"]').click()
  await expect(page.locator('[data-panel-content="versions"] [data-version="3"]')).toBeVisible()
  await expect(page.locator('[data-panel-content="versions"] [data-version="2"]')).toBeVisible()
  await expect(page.locator('[data-panel-content="versions"] [data-version="1"]')).toBeVisible()

  // State mock persisten setelah reload.
  await page.reload()
  await expect(page.locator('[data-page-id]')).toHaveCount(1)
  await expect(page.locator('[data-page-version]')).toContainText('Versi 3')

  expect(pageErrors).toEqual([])
})
