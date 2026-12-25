import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('backend wiring: inspect node → endpoint → binding + skema → lock → edit ditolak → test endpoint & mock', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Backend' }],
    settings: { 'ui.last_project_id': 'p1' },
  })

  // Siapkan halaman + node lewat UI/UX Design.
  await page.goto('/#/ui-ux')
  await page.locator('[data-action="new-page"]').click()
  await page.locator('#page-name').fill('Produk')
  await page.locator('#page-route').fill('/produk')
  await page.locator('[data-action="submit-page"]').click()
  await page.locator('#ui-html-editor').fill(
    '<main data-myflow-id="produk-main-01"><button data-myflow-id="produk-btn-simpan-01">Simpan</button></main>',
  )
  await page.locator('[data-action="apply-html"]').click()
  await expect(page.locator('[data-save-status]')).toContainText('versi 2')

  // Buka Backend Wiring: halaman & daftar node tampil; INSPECT klik node membuka SpecDrawer.
  await page.goto('/#/backend-wiring')
  await expect(page.locator('header h1')).toHaveText('Integrasi Backend')
  await expect(page.locator('[data-node-key="produk-btn-simpan-01"]')).toBeVisible()
  const frame = page.frameLocator('iframe[data-sandbox-frame]')
  await expect(frame.locator('[data-myflow-id="produk-btn-simpan-01"]')).toBeVisible()
  await frame.locator('[data-myflow-id="produk-btn-simpan-01"]').click()
  const drawer = page.locator('[data-spec-drawer]')
  await expect(drawer).toBeVisible()
  await expect(drawer.locator('[data-spec-node-key]')).toHaveText('produk-btn-simpan-01')

  // Buat endpoint baru (POST /api/v1/products).
  await drawer.locator('[data-action="toggle-new-endpoint"]').click()
  await drawer.locator('#new-endpoint-method').selectOption('POST')
  await drawer.locator('#new-endpoint-route').fill('/api/v1/products')
  await drawer.locator('#new-endpoint-summary').fill('Buat produk')
  await drawer.locator('[data-action="create-endpoint"]').click()
  await expect(drawer.locator('[data-endpoint-editor]')).toBeVisible()
  await expect(drawer.locator('#endpoint-route')).toHaveValue('/api/v1/products')
  await expect(drawer.locator('[data-endpoint-status-badge]')).toContainText('Draft')

  // Tambah skema database & pilih tabel + kolom (penanda locked tampil).
  await drawer.locator('[data-action="toggle-schema-form"]').click()
  await drawer.locator('#new-schema-table').fill('products')
  await drawer.locator('#new-schema-columns').fill('id INTEGER notnull locked\nname TEXT notnull\nprice NUMERIC')
  await drawer.locator('[data-action="save-schema"]').click()
  await expect(drawer.locator('[data-schema-status]')).toBeVisible()
  await expect(drawer.locator('#db-table')).toHaveValue('products')
  await expect(drawer.locator('[data-db-column="id"]')).toHaveAttribute('data-locked', '1')
  await expect(drawer.locator('[data-db-column="id"] [data-db-locked-mark]')).toBeVisible()
  await drawer.locator('[data-db-column="id"] input[type="checkbox"]').check()
  await drawer.locator('[data-db-column="name"] input[type="checkbox"]').check()

  // Isi schema request/response + error handling lalu simpan binding.
  await drawer.locator('#binding-request-schema').fill(
    '{"type":"object","required":["name"],"properties":{"name":{"type":"string"},"price":{"type":"number","minimum":0}}}',
  )
  await drawer.locator('#binding-response-schema').fill(
    '{"type":"object","properties":{"id":{"type":"integer"},"name":{"type":"string"}}}',
  )
  await drawer.locator('#binding-error-handling').fill(
    '{"errorStatus":422,"message":"Validasi gagal","body":{"errors":["name wajib"]}}',
  )
  await drawer.locator('[data-action="save-binding"]').click()
  await expect(drawer.locator('[data-binding-status-message]')).toContainText('Binding tersimpan')
  const bindingItem = drawer.locator('[data-binding-id]').first()
  await expect(bindingItem).toHaveAttribute('data-binding-status', 'draft')
  const bindingId = await bindingItem.getAttribute('data-binding-id')
  expect(bindingId).toBeTruthy()

  // Endpoint Tester: method+URL terisi dari endpoint → test menampilkan status.
  await expect(drawer.locator('#tester-method')).toHaveValue('POST')
  await expect(drawer.locator('#tester-url')).toHaveValue('http://127.0.0.1/api/v1/products')
  await drawer.locator('[data-action="test-endpoint"]').click()
  await expect(drawer.locator('[data-tester-status]')).toContainText('200')
  await expect(drawer.locator('[data-tester-body]')).toContainText('"ok": true')

  // Mode Mock Response (berlabel MOCK, tanpa jaringan).
  await drawer.locator('[data-action="mock-success"]').click()
  await expect(drawer.locator('[data-mock-badge]')).toBeVisible()
  await expect(drawer.locator('[data-tester-status]')).toContainText('200')
  await drawer.locator('[data-action="mock-error"]').click()
  await expect(drawer.locator('[data-tester-status]')).toContainText('422')
  await expect(drawer.locator('[data-tester-body]')).toContainText('name wajib')
  await expect(drawer.locator('[data-mock-badge]')).toBeVisible()

  // Kunci binding → state read-only; percobaan edit lewat binding ditolak.
  await drawer.locator('[data-action="lock-binding"]').click()
  await expect(drawer.locator('[data-action="confirm-action"]')).toBeVisible()
  await drawer.locator('[data-action="confirm-action"]').click()
  await expect(drawer.locator('[data-binding-id]').first()).toHaveAttribute('data-binding-status', 'locked')
  await expect(drawer.locator('[data-binding-locked-note]')).toBeVisible()
  await expect(drawer.locator('#binding-request-schema')).toBeDisabled()
  await expect(drawer.locator('[data-action="save-binding"]')).toBeDisabled()
  await expect(drawer.locator('[data-action="lock-binding"]')).toHaveCount(0)

  const directEdit = await page.evaluate(async (id) => {
    try {
      // @ts-expect-error window.go disuntik mock E2E
      await window.go.main.App.BackendBindingsUpdate('p1', id, { nodeId: 'x', status: 'draft' })
      return 'ok'
    } catch (e) {
      return String(e)
    }
  }, bindingId)
  expect(directEdit).toContain('MF-VAL-400')
  expect(directEdit).toContain('terkunci')

  // Buka kunci secara eksplisit → form dapat diedit lagi.
  await drawer.locator('[data-action="unlock-binding"]').click()
  await drawer.locator('[data-action="confirm-action"]').click()
  await expect(drawer.locator('[data-binding-id]').first()).toHaveAttribute('data-binding-status', 'draft')
  await expect(drawer.locator('#binding-request-schema')).toBeEnabled()

  expect(pageErrors).toEqual([])
})
