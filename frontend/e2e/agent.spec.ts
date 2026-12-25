import { expect, test } from '@playwright/test'
import { installWailsMock, type MockSeed } from './wails-mock'

function agentSeed(): MockSeed {
  return {
    projects: [
      {
        id: 'p1',
        name: 'Proyek Agent E2E',
        git: {
          initialized: true,
          branch: 'main',
          branches: ['main'],
          commits: [{ subject: 'commit awal', author: 'Mock User' }],
        },
      },
    ],
    settings: { 'ui.last_project_id': 'p1' },
  }
}

test('Agent Console: mulai task → approval inline → setujui → timeline & ringkasan sukses, persisten', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, agentSeed())
  await page.goto('/#/dashboard')

  // Tombol di widget AI Dashboard → halaman Agent Console.
  await page.locator('[data-widget="ai"] [data-action="open-agent-console"]').click()
  await expect(page).toHaveURL(/#\/agent/)
  const consoleEl = page.locator('[data-agent-console]')
  await expect(consoleEl).toBeVisible()
  await expect(page.locator('[data-agent-opencode-note]')).toContainText('OpenCode')
  await expect(page.locator('#agent-engine')).toContainText('Native Agent')
  await expect(page.locator('[data-agent-branch-option]')).toBeVisible()
  await expect(page.locator('#agent-prepare-branch')).toBeChecked()

  // Mulai task.
  await page.locator('#agent-instruction').fill('Perbaiki handler simpan produk')
  await page.locator('#agent-permission-level').selectOption('3')
  await page.locator('[data-action="agent-start"]').click()

  // Timeline menampilkan tool activity & menunggu approval inline.
  await expect(page.locator('[data-agent-status]')).toHaveAttribute('data-status', 'waiting_approval')
  await expect(page.locator('[data-agent-tool]').first()).toContainText('fs.read')
  const approval = page.locator('[data-agent-approval]')
  await expect(approval).toBeVisible()
  await expect(approval).toContainText('terminal.exec')
  await expect(approval).toContainText('npm test')
  await expect(page.locator('[data-agent-approval-request]')).toContainText('npm test')

  // Setujui dengan konfirmasi + catatan.
  await approval.locator('[data-action="agent-approval-approve"]').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await dialog.locator('#agent-approval-note').fill('boleh jalankan test')
  await dialog.locator('[data-action="agent-approval-confirm"]').click()
  await expect(dialog).toBeHidden()

  await expect(page.locator('[data-agent-status]')).toHaveAttribute('data-status', 'completed')
  await expect(page.locator('[data-agent-approval]')).toHaveCount(0)
  const summary = page.locator('[data-agent-summary]')
  await expect(summary).toBeVisible()
  await expect(summary.locator('[data-agent-summary-text]')).toContainText('Agent menyelesaikan 2 langkah')
  await expect(summary.locator('[data-agent-changed-files]')).toContainText('src/app.ts')
  await expect(summary.locator('[data-agent-test-results]')).toContainText('npm test')
  await expect(page.locator('[data-agent-file-change]')).toContainText('src/app.ts')
  await expect(page.locator('[data-agent-file-diff]')).toContainText('+new')
  await expect(page.locator('[data-agent-test-result]')).toContainText('passed')

  // Reload: riwayat & hasil task tetap ada (persisten).
  await page.reload()
  await expect(page.locator('[data-agent-console]')).toBeVisible()
  const historyItem = page.locator('[data-agent-task-id]').first()
  await expect(historyItem).toContainText('Perbaiki handler simpan produk')
  await expect(historyItem).toHaveAttribute('data-task-status', 'completed')
  await expect(page.locator('[data-agent-summary-text]')).toContainText('Agent menyelesaikan 2 langkah')

  expect(pageErrors).toEqual([])
})

test('Agent Console: tolak approval inline → task gagal dengan alasan; badge Activity konsisten', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Agent Tolak' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.goto('/#/agent')
  await expect(page.locator('[data-agent-console]')).toBeVisible()

  // Project tanpa repo Git → opsi branch tidak ditawarkan, dengan keterangan jujur.
  await expect(page.locator('[data-agent-branch-option]')).toHaveCount(0)
  await expect(page.locator('[data-agent-branch-unavailable]')).toBeVisible()

  await page.locator('#agent-instruction').fill('Hapus file lama')
  await page.locator('[data-action="agent-start"]').click()
  await expect(page.locator('[data-agent-status]')).toHaveAttribute('data-status', 'waiting_approval')
  await expect(page.locator('[data-agent-approval]')).toBeVisible()

  // Badge Activity Panel menghitung approval pending yang sama (satu store).
  const activityButton = page.locator('header button[aria-controls="activity-panel"]')
  await expect(activityButton).toContainText('1')

  await page.locator('[data-agent-approval] [data-action="agent-approval-reject"]').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('terminal.exec')
  await dialog.locator('#agent-approval-note').fill('tidak boleh')
  await dialog.locator('[data-action="agent-approval-confirm"]').click()
  await expect(dialog).toBeHidden()

  await expect(page.locator('[data-agent-status]')).toHaveAttribute('data-status', 'failed')
  await expect(page.locator('[data-agent-task-error]')).toContainText('MF-PERM-DENIED')
  await expect(page.locator('[data-agent-summary-text]')).toContainText('ditolak')
  await expect(activityButton).toContainText('0')

  expect(pageErrors).toEqual([])
})
