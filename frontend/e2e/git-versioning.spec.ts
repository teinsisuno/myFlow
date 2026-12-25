import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

function gitProjectSeed() {
  return {
    projects: [
      {
        id: 'p1',
        name: 'Proyek Git E2E',
        git: {
          initialized: true,
          branch: 'main',
          branches: ['main', 'fitur'],
          commits: [{ subject: 'commit awal', author: 'Mock User' }],
          unstaged: ['src/app.ts'],
        },
      },
    ],
    settings: { 'ui.last_project_id': 'p1' },
  }
}

test('Git: status, diff, stage, commit, branch, tag, revert via approval, persisten', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, gitProjectSeed())
  await page.goto('/#/dashboard')

  // Dashboard widget Git menampilkan jumlah commit nyata + tombol buka panel.
  const gitWidget = page.locator('[data-widget="git"]')
  await expect(gitWidget).toContainText('1')
  await gitWidget.locator('[data-action="open-git-dashboard"]').click()
  const dialog = page.getByRole('dialog', { name: 'Git' })
  await expect(dialog).toBeVisible()

  // Status ringkas & daftar perubahan.
  await expect(dialog.locator('[data-git-status]')).toContainText('main')
  await expect(dialog.locator('[data-git-clean]')).toContainText('Ada perubahan')
  const unstagedRow = dialog.locator('[data-git-unstaged] [data-git-file-path="src/app.ts"]')
  await expect(unstagedRow).toBeVisible()

  // Diff viewer berwarna menampilkan baris tambah/hapus.
  await unstagedRow.locator('[data-action="git-diff-file"]').click()
  const diffContent = dialog.locator('[data-git-diff-content]')
  await expect(diffContent).toContainText('-old baris')
  await expect(diffContent).toContainText('+new baris')

  // Stage → staged list → commit.
  await unstagedRow.locator('[data-action="git-stage"]').click()
  await expect(dialog.locator('[data-git-staged] [data-git-file-path="src/app.ts"]')).toBeVisible()
  await dialog.locator('#git-commit-message').fill('fitur baru')
  await dialog.locator('[data-action="git-commit"]').click()
  await expect(dialog.locator('[data-git-notice]')).toContainText('Commit dibuat')
  await expect(dialog.locator('[data-git-clean]')).toContainText('Bersih')
  await expect(dialog.locator('[data-git-commit-item]').first()).toContainText('fitur baru')

  // Branch: buat, pindah, kembali ke main.
  await dialog.locator('#git-branch-name').fill('fitur/uji')
  await dialog.locator('[data-action="git-branch-create"]').click()
  await expect(dialog.locator('[data-git-branch="fitur/uji"]')).toBeVisible()
  await dialog.locator('[data-git-branch="fitur/uji"] [data-action="git-checkout"]').click()
  await expect(dialog.locator('[data-git-branch-current]')).toHaveText('fitur/uji')
  await dialog.locator('[data-git-branch="main"] [data-action="git-checkout"]').click()
  await expect(dialog.locator('[data-git-branch-current]')).toHaveText('main')

  // Tag dengan dialog konfirmasi.
  await dialog.locator('#git-tag-name').fill('v1.0')
  await dialog.locator('#git-tag-message').fill('rilis')
  await dialog.locator('[data-action="git-tag-create"]').click()
  const tagDialog = page.getByRole('dialog', { name: 'Buat Tag' })
  await expect(tagDialog).toContainText('v1.0')
  await tagDialog.locator('[data-action="git-confirm-submit"]').click()
  await expect(dialog.locator('[data-git-notice]')).toContainText('v1.0')

  // Revert dengan konfirmasi → dialog Git ditutup & Activity Panel dibuka (approval).
  await dialog.locator('[data-git-commit-item]').first().locator('[data-action="git-revert"]').click()
  const revertDialog = page.getByRole('dialog', { name: 'Revert Commit' })
  await expect(revertDialog).toContainText('persetujuan')
  await revertDialog.locator('[data-action="git-confirm-submit"]').click()
  await expect(dialog).toBeHidden()
  const activity = page.locator('#activity-panel')
  await expect(activity).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(activity).toBeHidden()

  // Buka lagi dari header: commit revert tercatat.
  await page.locator('header [data-action="open-git"]').click()
  const reopened = page.getByRole('dialog', { name: 'Git' })
  await expect(reopened).toBeVisible()
  await expect(reopened.locator('[data-git-commit-item]').first()).toContainText('Revert')
  await page.keyboard.press('Escape')

  // Reload: status & riwayat persisten.
  await page.reload()
  await page.locator('header [data-action="open-git"]').click()
  const afterReload = page.getByRole('dialog', { name: 'Git' })
  await expect(afterReload.locator('[data-git-branch-current]')).toHaveText('main')
  await expect(afterReload.locator('[data-git-commit-item]').first()).toContainText('Revert')
  await expect(afterReload.locator('[data-git-commit-item]').nth(1)).toContainText('fitur baru')

  expect(pageErrors).toEqual([])
})

test('Git: belum repo → inisialisasi; merge konflik terdeteksi dan ditampilkan', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Belum Repo' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/dashboard')
  await page.locator('header [data-action="open-git"]').click()
  const dialog = page.getByRole('dialog', { name: 'Git' })
  await expect(dialog.locator('[data-git-not-repo]')).toBeVisible()
  await dialog.locator('[data-action="git-init"]').click()
  await expect(dialog.locator('[data-git-status]')).toContainText('main')
  await expect(dialog.locator('[data-git-clean]')).toContainText('Bersih')
  await expect(dialog.locator('[data-git-history-empty]')).toBeVisible()

  // Branch bernama konflik → merge mengembalikan konflik yang ditampilkan jelas.
  await dialog.locator('#git-branch-name').fill('konflik')
  await dialog.locator('[data-action="git-branch-create"]').click()
  await expect(dialog.locator('[data-git-branch="konflik"]')).toBeVisible()
  await dialog.locator('#git-merge-branch').selectOption('konflik')
  await dialog.locator('[data-action="git-merge"]').click()
  await expect(dialog.locator('[data-git-merge-result]')).toContainText('base.txt')
  const conflicts = dialog.locator('[data-git-conflicts]')
  await expect(conflicts).toBeVisible()
  await expect(conflicts).toContainText('base.txt')
  await expect(conflicts).toContainText('tidak pernah me-resolve konflik otomatis')

  expect(pageErrors).toEqual([])
})

test('Versi Proyek: buat snapshot → diff → restore dengan konfirmasi & snapshot pre-restore', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Snapshot', draftRequirements: 1 }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/dashboard')
  await page.locator('header [data-action="open-snapshots"]').click()
  const dialog = page.getByRole('dialog', { name: 'Versi Proyek (Snapshot)' })
  await expect(dialog).toBeVisible()
  await expect(dialog.locator('[data-snapshot-empty]')).toBeVisible()

  // Buat dua snapshot.
  await dialog.locator('#snapshot-note').fill('awal')
  await dialog.locator('[data-action="snapshot-create"]').click()
  await expect(dialog.locator('[data-snapshot-notice]')).toContainText('sha256:')
  await expect(dialog.locator('[data-snapshot-id]')).toHaveCount(1)
  await dialog.locator('#snapshot-note').fill('setelah')
  await dialog.locator('[data-action="snapshot-create"]').click()
  await expect(dialog.locator('[data-snapshot-id]')).toHaveCount(2)

  // Diff antar snapshot (default: lama → terbaru).
  await dialog.locator('[data-action="snapshot-diff"]').click()
  const diff = dialog.locator('[data-snapshot-diff]')
  await expect(diff).toBeVisible()
  await expect(diff.locator('[data-snapshot-diff-summary]')).toContainText('1 ditambahkan')
  await expect(diff.locator('[data-snapshot-diff-summary]')).toContainText('1 berubah')
  await expect(diff.locator('[data-change-type="changed"]')).toContainText('Berubah: title, version')
  await expect(diff.locator('[data-change-type="added"]')).toContainText('Ditambahkan: Produk')

  // Restore dengan dialog konfirmasi; dialog ditutup & Activity Panel dibuka.
  const awalRow = dialog.locator('[data-snapshot-id]', { hasText: 'awal' }).last()
  await awalRow.locator('[data-action="snapshot-restore"]').click()
  const confirm = page.getByRole('dialog', { name: 'Pulihkan Snapshot' })
  await expect(confirm).toBeVisible()
  await expect(confirm).toContainText('Snapshot pre-restore dibuat otomatis')
  await expect(confirm).toContainText('persetujuan')
  await confirm.locator('[data-action="snapshot-restore-confirm"]').click()
  await expect(confirm).toBeHidden()
  const activity = page.locator('#activity-panel')
  await expect(activity).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(activity).toBeHidden()

  // Buka lagi: hasil restore tampil + snapshot pre-restore masuk daftar.
  await page.locator('header [data-action="open-snapshots"]').click()
  const reopened = page.getByRole('dialog', { name: 'Versi Proyek (Snapshot)' })
  await expect(reopened.locator('[data-snapshot-restore-done]')).toBeVisible()
  await expect(reopened.locator('[data-snapshot-id]')).toHaveCount(3)
  await expect(reopened.locator('[data-snapshot-id]').first()).toContainText('Pre-restore')

  expect(pageErrors).toEqual([])
})
