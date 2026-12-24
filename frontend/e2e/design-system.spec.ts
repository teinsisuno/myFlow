import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('ubah token primary → preview berubah → klik komponen → Inspector → edit komponen → versi baru', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Desain' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/design-system')
  await expect(page.locator('header h1')).toHaveText('Design System')

  // Galeri dirender di iframe sandbox; tombol primary bawaan memakai token color-primary.
  const frame = page.frameLocator('iframe[data-sandbox-frame]')
  const primaryButton = frame.locator('[data-myflow-id="ds-button-primary-builtin"] button')
  await expect(primaryButton).toBeVisible()
  await expect
    .poll(async () => primaryButton.evaluate((el) => getComputedStyle(el).backgroundColor))
    .toBe('rgb(59, 130, 246)')

  // Ubah token color-primary lewat panel kiri → preview dirender ulang mengikuti token.
  const tokenRow = page.locator('[data-token-id]', { has: page.locator('[data-token-value="color-primary"]') })
  await page.locator('[data-token-value="color-primary"]').fill('#10b981')
  await tokenRow.locator('[data-action="save-token"]').click()
  await expect
    .poll(async () => primaryButton.evaluate((el) => getComputedStyle(el).backgroundColor))
    .toBe('rgb(16, 185, 129)')

  // Klik komponen di kanvas → Inspector muncul dengan field dari komponen yang benar.
  await primaryButton.click()
  const inspector = page.locator('[data-inspector]')
  await expect(inspector).toBeVisible()
  await expect(inspector.locator('[data-inspector-field="componentId"]')).toContainText('ds-button-primary-builtin')
  await expect(inspector.locator('[data-inspector-field="tag"]')).toContainText('button')
  await expect(inspector.locator('[data-inspector-field="description"]')).toContainText('Tombol aksi utama')
  await expect(inspector.locator('[data-inspector-field="designToken"]')).toContainText('color-primary')

  // Komponen bawaan read-only → salin ke proyek lalu edit.
  await expect(page.locator('[data-action="clone-builtin"]')).toBeVisible()
  await page.locator('[data-action="clone-builtin"]').click()
  await expect(page.locator('[data-component-key]')).toHaveText('ds-button-primary-001')
  await expect(page.locator('[data-version="1"]')).toBeVisible()

  await page.locator('#component-name').fill('Button Primary Pro')
  await page.locator('#component-note').fill('Ubah nama tombol')
  await page.locator('[data-action="save-component"]').click()

  // Versi baru muncul di riwayat; versi lama tetap ada.
  await expect(page.locator('[data-version="2"]')).toBeVisible()
  await expect(page.locator('[data-version="2"]')).toContainText('Versi 2')
  await expect(page.locator('[data-version="2"]')).toContainText('Ubah nama tombol')
  await expect(page.locator('[data-version="1"]')).toBeVisible()
  await expect(page.locator('#component-name')).toHaveValue('Button Primary Pro')
  await expect(frame.locator('[data-myflow-id="ds-button-primary-001"]')).toBeVisible()

  expect(pageErrors).toEqual([])
})
