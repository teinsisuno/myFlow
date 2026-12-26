import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('dashboard → Convert Proyek → pakai folder existing → hasil dan pointer tampil', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page)
  await page.goto('/')

  await expect(page.locator('header h1')).toHaveText('Dashboard')
  await page.getByRole('link', { name: 'Convert Proyek' }).click()
  await expect(page.locator('header h1')).toHaveText('Convert Proyek')

  await page.getByRole('radio', { name: 'Pakai Folder Ada' }).click()
  await page.locator('#convert-sourcePath').fill('D:\\Projects\\lama')
  await page.locator('#convert-name').fill('Proyek Lama')
  await page.getByRole('button', { name: 'Convert', exact: true }).click()

  await expect(page.getByRole('heading', { name: 'Proyek Lama' })).toBeVisible()
  await expect(
    page.getByText('Belum ada provider/model AI yang dikonfigurasi. Atur di Settings lalu jalankan analisis.'),
  ).toBeVisible()
  await expect(page.locator('[data-step]')).toHaveCount(9)
  await expect(page.getByText('Stack terdeteksi')).toBeVisible()

  await page.getByRole('button', { name: /Sumber kode \(1\)/ }).first().click()
  await expect(page.getByText(/README\.md:1/)).toBeVisible()

  await page.getByRole('link', { name: 'Buka The Idea' }).click()
  await expect(page.locator('header h1')).toHaveText('The Idea')
  expect(pageErrors).toEqual([])
})

test('dashboard menampilkan kartu konversi terakhir untuk proyek aktif', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Lama' }],
    conversions: [
      {
        projectId: 'p1',
        status: 'completed',
        steps: [
          { step: 'workspace', status: 'done', summary: { files: 2 } },
          { step: 'stack', status: 'done', summary: { languages: [{ name: 'TypeScript', files: 2 }] } },
          { step: 'idea', status: 'done', summary: { filled: 8, kept: 0 } },
          { step: 'arch_decisions', status: 'done', summary: { updated: true, items: 1 } },
          { step: 'arch_structure', status: 'done', summary: { updated: true, items: 1 } },
          { step: 'arch_db', status: 'done', summary: { updated: true } },
          { step: 'design', status: 'done', summary: { created: 1, updated: 0, skipped: 0, warnings: [] } },
          { step: 'uiux', status: 'done', summary: { created: 1, updated: 0, skipped: 0, warnings: [] } },
          { step: 'backend', status: 'done', summary: { created: 1, updated: 0, skipped: 0, warnings: [] } },
        ],
        pointers: { idea: [{ relPath: 'README.md', lineStart: 1 }] },
      },
    ],
  })
  await page.goto('/')

  const card = page.locator('[data-widget="lastConversion"]')
  await expect(card).toBeVisible()
  await expect(card).toContainText('Konversi terakhir')
  await expect(card).toContainText('Selesai')
  await card.getByRole('link', { name: 'Lihat hasil' }).click()

  await expect(page.locator('header h1')).toHaveText('Convert Proyek')
  await expect(page.getByText('Hasil Convert')).toBeVisible()
  expect(pageErrors).toEqual([])
})
