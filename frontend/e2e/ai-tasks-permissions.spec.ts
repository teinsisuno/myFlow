import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

test('AI tasks & permissions: badge, cancel task, approval approve, settings agent, persist', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (err) => pageErrors.push(err.message))

  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Task E2E' }],
    settings: { 'ui.last_project_id': 'p1' },
    tasks: [
      { id: 't-run', projectId: 'p1', taskType: 'modify_ui', instruction: 'Kerjakan tombol', status: 'running' },
      { id: 't-queue', projectId: 'p1', taskType: 'generate_test', instruction: 'Menunggu antrian', status: 'queued' },
      {
        id: 't-done',
        projectId: 'p1',
        taskType: 'refine_requirement',
        instruction: 'Selesai',
        status: 'completed',
        finalSummary: 'Ringkasan selesai',
      },
    ],
    approvals: [
      {
        id: 'a-pending',
        projectId: 'p1',
        taskId: 't-run',
        actionType: 'fs.delete',
        target: 'src/old.ts',
        level: 'L4_PROTECTED',
        risk: 'high',
        status: 'pending',
        params: { recursive: true },
      },
      {
        id: 'a-approved',
        projectId: 'p1',
        taskId: 't-done',
        actionType: 'backup.restore',
        target: 'backup.db',
        level: 'L4_PROTECTED',
        risk: 'high',
        status: 'approved',
        decidedNote: 'pulihkan',
      },
    ],
  })

  await page.goto('/#/dashboard')
  const activityButton = page.locator('header button[aria-controls="activity-panel"]')
  await expect(activityButton).toContainText('2')

  await activityButton.click()
  const panel = page.locator('#activity-panel')
  await expect(panel).toBeVisible()
  await expect(panel.locator('[data-task-id="t-run"]')).toContainText('Berjalan')
  await expect(panel.locator('[data-task-id="t-run"] [data-action="task-cancel"]')).toBeVisible()
  await expect(panel.locator('[data-task-id="t-queue"] [data-action="task-cancel"]')).toBeVisible()
  await expect(panel.locator('[data-task-id="t-done"] [data-action="task-cancel"]')).toHaveCount(0)
  await expect(panel.locator('[data-task-id="t-done"]')).toContainText('Ringkasan selesai')

  // Cancel task running.
  await panel.locator('[data-task-id="t-run"] [data-action="task-cancel"]').click()
  await expect(panel.locator('[data-task-id="t-run"] [data-task-status="cancelled"]')).toBeVisible()
  await expect(panel.locator('[data-task-id="t-run"] [data-action="task-cancel"]')).toHaveCount(0)
  await expect(activityButton).toContainText('1')

  // Tab approval: pending + riwayat, Setujui dengan konfirmasi & catatan.
  await panel.locator('#activity-tab-approvals').click()
  await expect(panel.locator('[data-approval-badge]')).toContainText('1')
  const pendingCard = panel.locator('[data-approval-id="a-pending"]')
  await expect(pendingCard).toContainText('fs.delete')
  await expect(pendingCard).toContainText('src/old.ts')
  await expect(pendingCard).toContainText('L4 — Terlindungi')
  await expect(pendingCard.locator('[data-approval-detail]')).toContainText('"recursive": true')
  await expect(panel.locator('[data-approval-history-id="a-approved"]')).toContainText('Disetujui')
  await expect(panel.locator('[data-approval-history-id="a-approved"]')).toContainText('pulihkan')

  await pendingCard.locator('[data-action="approval-approve"]').click()
  const confirm = page.getByRole('dialog', { name: 'Setujui Aksi' })
  await expect(confirm).toBeVisible()
  await confirm.locator('#approval-note').fill('hapus boleh')
  await confirm.locator('[data-action="approval-confirm"]').click()
  await expect(confirm).toBeHidden()
  await expect(panel.locator('[data-approval-id="a-pending"]')).toHaveCount(0)
  await expect(panel.locator('[data-approval-history-id="a-pending"]')).toContainText('Disetujui')
  await expect(panel.locator('[data-approval-history-id="a-pending"]')).toContainText('hapus boleh')
  await expect(activityButton).toContainText('0')

  // Reload: status task & approval tersimpan.
  await page.reload()
  await expect(activityButton).toContainText('0')
  await activityButton.click()
  await panel.locator('#activity-tab-approvals').click()
  await expect(panel.locator('[data-approval-id="a-pending"]')).toHaveCount(0)
  await expect(panel.locator('[data-approval-history-id="a-pending"]')).toContainText('Disetujui')
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()

  // Settings → Agent & Permission.
  await page.goto('/#/settings?tab=agent')
  const levelSelect = page.locator('#agent-max-auto-level')
  await expect(levelSelect).toHaveValue('2')
  await levelSelect.selectOption('3')
  await expect(page.getByText('Pengaturan tersimpan.')).toBeVisible()

  const input = page.locator('#agent-allowlist-input')
  await input.fill('npm test:*')
  await page.locator('[data-action="agent-allowlist-add"]').click()
  await expect(page.locator('[data-allowlist-entry="npm test:*"]')).toBeVisible()

  await input.fill('go test ./...')
  await page.locator('[data-action="agent-allowlist-add"]').click()
  await expect(page.locator('[data-allowlist-entry="go test ./..."]')).toBeVisible()
  await page.locator('[data-allowlist-entry="go test ./..."] [data-action="agent-allowlist-remove"]').click()
  await expect(page.locator('[data-allowlist-entry="go test ./..."]')).toHaveCount(0)

  await input.fill('npm test && rm -rf /')
  await page.locator('[data-action="agent-allowlist-add"]').click()
  await expect(page.locator('[role="alert"]').filter({ hasText: 'karakter shell' })).toBeVisible()
  await expect(page.locator('[data-allowlist-entry="npm test && rm -rf /"]')).toHaveCount(0)

  await page.reload()
  await expect(page.locator('#agent-max-auto-level')).toHaveValue('3')
  await expect(page.locator('[data-allowlist-entry="npm test:*"]')).toBeVisible()

  expect(pageErrors).toEqual([])
})
