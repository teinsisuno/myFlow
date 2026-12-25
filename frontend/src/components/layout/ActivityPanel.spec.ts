import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ActivityPanel from './ActivityPanel.vue'
import { useUiStore } from '../../stores/ui'
import { useProjectStore } from '../../stores/project'
import {
  ApprovalDecide,
  ApprovalsHistoryList,
  ApprovalsPendingList,
  TaskCancel,
  TasksList,
} from '../../../wailsjs/go/main/App'
import type { permissions, projects, tasks } from '../../../wailsjs/go/models'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  AuthStatus: vi.fn(),
  AuthLogin: vi.fn(),
  AuthSetup: vi.fn(),
  AuthLogout: vi.fn(),
  GetSetting: vi.fn(),
  SetSetting: vi.fn(),
  DashboardSummary: vi.fn(),
  ProjectArchive: vi.fn(),
  ProjectCreate: vi.fn(),
  ProjectDelete: vi.fn(),
  ProjectDuplicate: vi.fn(),
  ProjectFolderConnect: vi.fn(),
  ProjectFolderCreate: vi.fn(),
  ProjectFolderDetach: vi.fn(),
  ProjectFolderScan: vi.fn(),
  ProjectGet: vi.fn(),
  ProjectPurge: vi.fn(),
  ProjectRestore: vi.fn(),
  ProjectTemplateDelete: vi.fn(),
  ProjectTemplateSave: vi.fn(),
  ProjectUpdate: vi.fn(),
  ProjectsList: vi.fn(),
  ProjectsTemplates: vi.fn(),
  AgentPolicyGet: vi.fn(),
  AgentPolicySet: vi.fn(),
  ApprovalDecide: vi.fn(),
  ApprovalsHistoryList: vi.fn(),
  ApprovalsPendingList: vi.fn(),
  TaskCancel: vi.fn(),
  TasksList: vi.fn(),
  TerminalAllowlistGet: vi.fn(),
  TerminalAllowlistSet: vi.fn(),
}))

enableAutoUnmount(afterEach)

async function openPanel() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const ui = useUiStore()
  ui.openActivityPanel()
  const wrapper = mount(ActivityPanel, { global: { plugins: [pinia] }, attachTo: document.body })
  await flushPromises()
  return { wrapper, ui }
}

describe('ActivityPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
  })

  it('dirender sebagai dialog dengan judul dan tab Task/Approval', async () => {
    const { wrapper } = await openPanel()
    const dialog = wrapper.find('[role="dialog"]')

    expect(dialog.exists()).toBe(true)
    expect(dialog.attributes('aria-modal')).toBe('true')
    expect(dialog.attributes('aria-label')).toBe(id.activity.title)

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(2)
    expect(tabs[0].text()).toBe(id.activity.tabTasks)
    expect(tabs[1].text()).toBe(id.activity.tabApprovals)
    expect(tabs[0].attributes('aria-selected')).toBe('true')
    expect(tabs[1].attributes('aria-selected')).toBe('false')
  })

  it('menampilkan empty state jujur untuk Task dan Approval', async () => {
    const { wrapper } = await openPanel()

    expect(wrapper.text()).toContain(id.activity.tasksEmpty)
    expect(wrapper.text()).toContain(id.activity.tasksEmptyHint)
    expect(wrapper.text()).not.toContain(id.activity.approvalsEmpty)

    await wrapper.findAll('[role="tab"]')[1].trigger('click')

    expect(wrapper.text()).toContain(id.activity.approvalsEmpty)
    expect(wrapper.text()).toContain(id.activity.approvalsEmptyHint)
    expect(wrapper.text()).not.toContain(id.activity.tasksEmpty)
    expect(wrapper.findAll('[role="tab"]')[1].attributes('aria-selected')).toBe('true')
  })

  it('tombol tutup menutup panel melalui store', async () => {
    const { wrapper, ui } = await openPanel()
    const closeButton = wrapper.find(`button[aria-label="${id.activity.close}"]`)
    expect(closeButton.exists()).toBe(true)

    await closeButton.trigger('click')

    expect(ui.activityPanelOpen).toBe(false)
  })

  it('klik backdrop menutup panel', async () => {
    const { wrapper, ui } = await openPanel()

    await wrapper.find('.inset-0').trigger('click')

    expect(ui.activityPanelOpen).toBe(false)
  })

  it('tombol Escape menutup panel', async () => {
    const { ui } = await openPanel()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))

    expect(ui.activityPanelOpen).toBe(false)
  })

  it('memindahkan fokus ke tombol tutup saat panel terbuka', async () => {
    const { wrapper } = await openPanel()
    const closeButton = wrapper.find(`button[aria-label="${id.activity.close}"]`)
    expect(document.activeElement).toBe(closeButton.element)
  })

  it('tidak memiliki tombol aksi palsu di empty state', async () => {
    const { wrapper } = await openPanel()
    const buttons = wrapper.findAll('button')
    // hanya tombol tutup + 2 tab
    expect(buttons).toHaveLength(3)
  })
})


function makeProject(): projects.Project {
  return {
    id: 'p1',
    userId: '',
    name: 'Proyek Task',
    description: '',
    status: 'active',
    templateId: '',
    templateKey: 'blank',
    templateName: 'Kosong',
    deletedAt: '',
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  } as unknown as projects.Project
}

function makeTask(id: string, status: string, instruction: string, overrides: Record<string, unknown> = {}): tasks.Task {
  return {
    id,
    projectId: 'p1',
    agentId: 'native',
    engine: 'native',
    taskType: 'modify_ui',
    permissionLevel: 1,
    status,
    instruction,
    contextHash: '',
    contextJson: '',
    inputSummary: instruction,
    changedFiles: [],
    commandHistory: [],
    testResults: [],
    finalSummary: '',
    createdAt: '2026-01-01T00:00:00Z',
    startedAt: '',
    finishedAt: '',
    updatedAt: '2026-01-01T00:00:00Z',
    ...overrides,
  } as unknown as tasks.Task
}

function makeApproval(id: string, status: string, overrides: Record<string, unknown> = {}): permissions.Approval {
  return {
    id,
    projectId: 'p1',
    taskId: 't1',
    actionType: 'fs.delete',
    actionHash: 'sha256:abc',
    action: { type: 'fs.delete', projectId: 'p1', target: 'src/old.ts', params: { recursive: true } },
    target: 'src/old.ts',
    level: 'L4_PROTECTED',
    risk: 'high',
    status,
    requestedAt: '2026-01-01T00:00:00Z',
    decidedAt: '',
    decidedNote: '',
    expiresAt: '2026-01-01T00:15:00Z',
    ...overrides,
  } as unknown as permissions.Approval
}

async function openPanelWithProject() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const projectStore = useProjectStore()
  projectStore.projects = [makeProject()]
  projectStore.activeProjectId = 'p1'
  const ui = useUiStore()
  ui.openActivityPanel()
  const wrapper = mount(ActivityPanel, { global: { plugins: [pinia] }, attachTo: document.body })
  await flushPromises()
  return { wrapper, ui, projectStore }
}

describe('ActivityPanel data nyata (sesi 13)', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.resetAllMocks()
    vi.mocked(TasksList).mockResolvedValue([])
    vi.mocked(ApprovalsPendingList).mockResolvedValue([])
    vi.mocked(ApprovalsHistoryList).mockResolvedValue([])
  })

  it('menampilkan daftar task nyata dengan status dan tombol Cancel untuk queued/running saja', async () => {
    vi.mocked(TasksList)
      .mockResolvedValueOnce([
        makeTask('t1', 'running', 'Kerjakan tombol'),
        makeTask('t2', 'queued', 'Menunggu antri'),
        makeTask('t3', 'completed', 'Sudah selesai', { finalSummary: 'Ringkasan selesai' }),
      ])
      .mockResolvedValue([
        makeTask('t1', 'cancelled', 'Kerjakan tombol'),
        makeTask('t2', 'queued', 'Menunggu antri'),
        makeTask('t3', 'completed', 'Sudah selesai'),
      ])
    vi.mocked(TaskCancel).mockResolvedValue(makeTask('t1', 'cancelled', 'Kerjakan tombol'))
    const { wrapper } = await openPanelWithProject()

    const row1 = wrapper.find('[data-task-id="t1"]')
    expect(row1.text()).toContain(id.activity.statusRunning)
    expect(row1.text()).toContain('Kerjakan tombol')
    expect(row1.find('[data-action="task-cancel"]').exists()).toBe(true)
    const row2 = wrapper.find('[data-task-id="t2"]')
    expect(row2.text()).toContain(id.activity.statusQueued)
    expect(row2.find('[data-action="task-cancel"]').exists()).toBe(true)
    const row3 = wrapper.find('[data-task-id="t3"]')
    expect(row3.text()).toContain(id.activity.statusCompleted)
    expect(row3.text()).toContain('Ringkasan selesai')
    expect(row3.find('[data-action="task-cancel"]').exists()).toBe(false)

    await row1.find('[data-action="task-cancel"]').trigger('click')
    await flushPromises()
    expect(TaskCancel).toHaveBeenCalledWith('p1', 't1')
    expect(wrapper.find('[data-task-id="t1"]').text()).toContain(id.activity.statusCancelled)
  })

  it('menampilkan approval pending + riwayat, Setujui dengan konfirmasi & catatan', async () => {
    vi.mocked(TasksList).mockResolvedValue([makeTask('t1', 'waiting_approval', 'Hapus file')])
    vi.mocked(ApprovalsPendingList)
      .mockResolvedValueOnce([makeApproval('a1', 'pending')])
      .mockResolvedValue([])
    vi.mocked(ApprovalsHistoryList)
      .mockResolvedValueOnce([makeApproval('a0', 'denied', { decidedNote: 'tidak perlu' })])
      .mockResolvedValue([
        makeApproval('a0', 'denied', { decidedNote: 'tidak perlu' }),
        makeApproval('a1', 'approved', { decidedNote: 'hapus boleh' }),
      ])
    vi.mocked(ApprovalDecide).mockResolvedValue(makeApproval('a1', 'approved', { decidedNote: 'hapus boleh' }))
    const { wrapper } = await openPanelWithProject()

    expect(wrapper.find('[data-approval-badge]').text()).toBe('1')
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    await flushPromises()

    const card = wrapper.find('[data-approval-id="a1"]')
    expect(card.exists()).toBe(true)
    expect(card.text()).toContain('fs.delete')
    expect(card.text()).toContain('src/old.ts')
    expect(card.text()).toContain(id.activity.levelL4)
    expect(card.text()).toContain(id.activity.riskLabel.replace('{risk}', 'high'))
    expect(card.find('[data-approval-detail]').text()).toContain('"recursive": true')
    expect(wrapper.find('[data-approval-history-id="a0"]').text()).toContain(id.activity.approvalDenied)
    expect(wrapper.find('[data-approval-history-id="a0"]').text()).toContain('tidak perlu')

    await card.find('[data-action="approval-approve"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"][aria-label="' + id.activity.approveTitle + '"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.text()).toContain('fs.delete')
    expect(dialog.text()).toContain('src/old.ts')
    await dialog.find('#approval-note').setValue('hapus boleh')
    await dialog.find('[data-action="approval-confirm"]').trigger('click')
    await flushPromises()

    expect(ApprovalDecide).toHaveBeenCalledWith('p1', 'a1', true, 'hapus boleh')
    expect(wrapper.find('[data-approval-id="a1"]').exists()).toBe(false)
    expect(wrapper.find('[data-approval-history-id="a1"]').text()).toContain(id.activity.approvalApproved)
  })

  it('menolak approval lewat dialog konfirmasi', async () => {
    vi.mocked(TasksList).mockResolvedValue([makeTask('t1', 'waiting_approval', 'Hapus file')])
    vi.mocked(ApprovalsPendingList)
      .mockResolvedValueOnce([makeApproval('a1', 'pending')])
      .mockResolvedValue([])
    vi.mocked(ApprovalDecide).mockResolvedValue(makeApproval('a1', 'denied'))
    const { wrapper } = await openPanelWithProject()

    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    await flushPromises()
    await wrapper.find('[data-approval-id="a1"] [data-action="approval-deny"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"][aria-label="' + id.activity.denyTitle + '"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.text()).toContain(id.activity.denyConfirm.replace('{action}', 'fs.delete').replace('{target}', 'src/old.ts'))
    await dialog.find('[data-action="approval-confirm"]').trigger('click')
    await flushPromises()

    expect(ApprovalDecide).toHaveBeenCalledWith('p1', 'a1', false, '')
  })

  it('error pemuatan menampilkan pesan jujur dan tombol Coba lagi memuat ulang', async () => {
    vi.mocked(TasksList)
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'database terkunci' }))
      .mockResolvedValue([makeTask('t1', 'completed', 'Pulih')])
    const { wrapper } = await openPanelWithProject()

    expect(wrapper.text()).toContain(id.activity.loadError)
    expect(wrapper.text()).toContain('database terkunci')
    await wrapper.find('[data-action="activity-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-task-id="t1"]').text()).toContain('Pulih')
  })

  it('dialog konfirmasi approval ditutup saat proyek aktif berganti', async () => {
    vi.mocked(TasksList).mockResolvedValue([makeTask('t1', 'waiting_approval', 'Hapus file')])
    vi.mocked(ApprovalsPendingList).mockResolvedValue([makeApproval('a1', 'pending')])
    const { wrapper, projectStore } = await openPanelWithProject()
    await wrapper.findAll('[role="tab"]')[1].trigger('click')
    await flushPromises()
    await wrapper.find('[data-approval-id="a1"] [data-action="approval-approve"]').trigger('click')
    expect(wrapper.find('[data-action="approval-confirm"]').exists()).toBe(true)

    projectStore.projects = [...projectStore.projects, { ...makeProject(), id: 'p2', name: 'Proyek Lain' } as unknown as projects.Project]
    projectStore.activeProjectId = 'p2'
    await flushPromises()
    expect(wrapper.find('[data-action="approval-confirm"]').exists()).toBe(false)
    expect(ApprovalDecide).not.toHaveBeenCalled()
  })
})
