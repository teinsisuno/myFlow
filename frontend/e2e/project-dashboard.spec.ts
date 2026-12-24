import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('dashboard tanpa proyek → buat proyek → proyek muncul di switcher → progress nyata dari mock', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page)
  await page.goto('/')

  // Terautentikasi lewat mock → App Shell → dashboard tanpa proyek.
  await expect(page.locator('header h1')).toHaveText('Dashboard')
  await expect(page.getByRole('button', { name: 'Buat Proyek Baru' })).toBeVisible()

  // Buat proyek lewat modal.
  await page.getByRole('button', { name: 'Buat Proyek Baru' }).click()
  const dialog = page.getByRole('dialog', { name: 'Proyek Baru' })
  await expect(dialog).toBeVisible()
  await dialog.getByLabel('Nama proyek').fill('Toko Online')
  await dialog.getByLabel('Deskripsi').fill('Aplikasi toko online')
  await dialog.getByLabel('Template').selectOption('web-app')
  await dialog.getByRole('button', { name: 'Buat Proyek' }).click()
  await expect(dialog).toBeHidden()

  // Proyek baru menjadi aktif dan muncul di Project Switcher.
  const switcher = page.getByRole('button', { name: 'Ganti proyek aktif' })
  await expect(switcher).toContainText('Toko Online')
  await switcher.click()
  await expect(page.getByRole('menuitemradio', { name: /Toko Online/ })).toHaveAttribute('aria-checked', 'true')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toHaveCount(0)

  // Proyek baru belum punya data domain → progress 0% (sama seperti backend Go),
  // bukan data palsu; checklist & widget menampilkan empty state jujur.
  await expect(page.getByText('Proyek aktif: Toko Online')).toBeVisible()
  const progressbar = page.getByRole('progressbar', { name: 'Progres Keseluruhan' })
  await expect(progressbar).toHaveAttribute('aria-valuenow', '0')
  const ideaItem = page.locator('li', { hasText: 'Idea lengkap (4 field wajib)' })
  await expect(ideaItem.locator('i.bx-circle')).toBeVisible()
  const requirementItem = page.locator('li', { hasText: 'Requirement resmi minimal 1' })
  await expect(requirementItem.locator('i.bx-circle')).toBeVisible()
  await expect(page.locator('[data-widget="activeProjects"]')).toContainText('1 proyek aktif')
  await expect(page.locator('[data-widget="architecture"]')).toContainText('Belum ada keputusan arsitektur')
  await expect(page.locator('[data-widget="git"]')).toContainText('Repo Git belum terdeteksi')
  await expect(page.getByText('Proyek dibuat')).toBeVisible()

  // Buka kelola proyek: proyek tampil dengan aksi nyata.
  await switcher.click()
  await page.getByRole('menuitem', { name: 'Kelola Proyek' }).click()
  const manage = page.getByRole('dialog', { name: 'Kelola Proyek' })
  await expect(manage).toBeVisible()
  await expect(manage.locator('[data-project-id]').first()).toContainText('Toko Online')
  await manage.getByRole('button', { name: 'Tutup' }).click()
  await expect(manage).toBeHidden()

  expect(pageErrors).toEqual([])
})

test('dashboard menampilkan progress & widget terhitung dari data domain mock', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [
      {
        id: 'p1',
        name: 'Proyek Lengkap',
        description: 'Proyek dengan data domain mock',
        ideaComplete: true,
        approvedRequirements: 1,
        draftRequirements: 1,
        lockedDecisions: 1,
        draftDecisions: 1,
        tokens: 2,
        components: 1,
        pages: 1,
        nodesWithKey: 2,
        endpoints: 1,
        connectedBindings: 1,
        tasksCompleted: 1,
        tasksRunning: 1,
        gitRepos: 1,
        gitCommits: 2,
        openIssues: 1,
        activities: ['project.create', 'project.update'],
      },
    ],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/')

  await expect(page.locator('header h1')).toHaveText('Dashboard')
  await expect(page.getByRole('button', { name: 'Ganti proyek aktif' })).toContainText('Proyek Lengkap')

  // Semua 8 butir checklist tercapai → 10+10+10+10+20+15+15+10 = 100%.
  const progressbar = page.getByRole('progressbar', { name: 'Progres Keseluruhan' })
  await expect(progressbar).toHaveAttribute('aria-valuenow', '100')
  await expect(page.locator('.sr-only', { hasText: 'Tercapai' })).toHaveCount(8)

  await expect(page.locator('[data-widget="activeProjects"]')).toContainText('1 proyek aktif')
  await expect(page.locator('[data-widget="architecture"]')).toContainText('1 terkunci dari 2 keputusan')
  await expect(page.locator('[data-widget="designSystem"]')).toContainText('2 token · 1 komponen')
  await expect(page.locator('[data-widget="uiux"]')).toContainText('1 halaman · 2 node')
  await expect(page.locator('[data-widget="backend"]')).toContainText('1 terhubung · 1 binding · 1 endpoint')
  await expect(page.locator('[data-widget="ai"]')).toContainText('1 selesai · 1 berjalan · 0 menunggu approval')
  await expect(page.locator('[data-widget="git"]')).toContainText('1 repo · 2 commit')
  await expect(page.locator('[data-widget="openIssues"]')).toContainText('1 error terbuka')
  await expect(page.getByText('Proyek diubah')).toBeVisible()
  await expect(page.getByText('Proyek dibuat')).toBeVisible()

  expect(pageErrors).toEqual([])
})
