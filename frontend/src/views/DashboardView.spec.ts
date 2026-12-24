import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { DashboardSummary, ProjectsList, ProjectsTemplates, SetSetting } from '../../wailsjs/go/main/App'
import type { projects } from '../../wailsjs/go/models'
import DashboardView from './DashboardView.vue'
import { useProjectStore } from '../stores/project'
import { t as id } from '../i18n/id'
import { i18n, setI18nLocale } from '../i18n'

vi.mock('../../wailsjs/go/main/App', () => ({
  DashboardSummary: vi.fn(),
  ProjectArchive: vi.fn(),
  ProjectCreate: vi.fn(),
  ProjectDelete: vi.fn(),
  ProjectDuplicate: vi.fn(),
  ProjectGet: vi.fn(),
  ProjectPurge: vi.fn(),
  ProjectRestore: vi.fn(),
  ProjectUpdate: vi.fn(),
  ProjectsList: vi.fn(),
  ProjectsTemplates: vi.fn(),
  GetSetting: vi.fn(),
  SetSetting: vi.fn(),
  ProjectFolderConnect: vi.fn(),
  ProjectFolderCreate: vi.fn(),
  ProjectFolderDetach: vi.fn(),
  ProjectFolderScan: vi.fn(),
  ProjectTemplateDelete: vi.fn(),
  ProjectTemplateSave: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedList = vi.mocked(ProjectsList)
const mockedSummary = vi.mocked(DashboardSummary)
const mockedTemplates = vi.mocked(ProjectsTemplates)
const mockedSetSetting = vi.mocked(SetSetting)

function proj(projId: string, name: string, status = 'active'): projects.Project {
  return {
    id: projId,
    userId: '',
    name,
    description: '',
    status,
    templateId: 't1',
    templateKey: 'blank',
    templateName: 'Blank Project',
    deletedAt: '',
    createdAt: '',
    updatedAt: '',
  } as unknown as projects.Project
}

const checklist = [
  { key: 'idea', weight: 10, achieved: true },
  { key: 'requirements', weight: 10, achieved: false },
  { key: 'architecture', weight: 10, achieved: true },
  { key: 'designSystem', weight: 10, achieved: false },
  { key: 'uiux', weight: 20, achieved: false },
  { key: 'backend', weight: 15, achieved: true },
  { key: 'aiTasks', weight: 15, achieved: false },
  { key: 'git', weight: 10, achieved: true },
] as unknown as projects.ProgressItem[]

function summary(over: Partial<projects.DashboardSummary> = {}): projects.DashboardSummary {
  return {
    activeProjects: 2,
    overallProgress: 45,
    checklist,
    architecture: { decisions: 2, locked: 1 },
    designSystem: { tokens: 3, components: 1 },
    uiux: { pages: 2, nodes: 5, missingNodeKeys: 0 },
    backend: { endpoints: 1, bindings: 1, connectedBindings: 1 },
    ai: { tasks: 2, running: 1, waitingApproval: 0, completed: 1 },
    git: { repositories: 1, commits: 2 },
    recentActivities: [
      {
        id: 'act1',
        actor: 'user',
        action: 'project.create',
        entityType: 'project',
        entityId: 'a',
        createdAt: '2026-12-24T10:00:00Z',
      },
      {
        id: 'act2',
        actor: 'user',
        action: 'project.update',
        entityType: 'project',
        entityId: 'a',
        createdAt: '2026-12-24T11:00:00Z',
      },
    ],
    openIssues: 1,
    ...over,
  } as unknown as projects.DashboardSummary
}

async function setup(list: projects.Project[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedList.mockResolvedValueOnce(list)
  const store = useProjectStore()
  await store.loadProjects()
  const wrapper = mount(DashboardView, { global: { plugins: [pinia] } })
  await flushPromises()
  await flushPromises()
  return { wrapper, store, pinia }
}

describe('DashboardView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedList.mockReset().mockResolvedValue([])
    mockedSummary.mockReset()
    mockedTemplates.mockReset().mockResolvedValue([])
    mockedSetSetting.mockReset().mockResolvedValue(undefined)
  })

  it('tanpa proyek menampilkan empty state jujur dan tombol membuat proyek membuka modal', async () => {
    const { wrapper } = await setup([])

    expect(wrapper.text()).toContain(id.dashboard.emptyTitle)
    expect(wrapper.text()).toContain(id.dashboard.emptyBody)
    expect(mockedSummary).not.toHaveBeenCalled()

    const createBtn = wrapper.findAll('button').find((b) => b.text().includes(id.dashboard.createProject))
    expect(createBtn).toBeDefined()
    await createBtn!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectForm.createTitle)
    expect(mockedTemplates).toHaveBeenCalled()
  })

  it('semua proyek diarsipkan menampilkan ajakan memulihkan/membuat proyek', async () => {
    const { wrapper } = await setup([proj('c', 'Gamma', 'archived')])

    expect(wrapper.text()).toContain(id.dashboard.noActiveTitle)
    expect(wrapper.text()).toContain(id.dashboard.noActiveBody)
    expect(mockedSummary).not.toHaveBeenCalled()

    const manageBtn = wrapper.findAll('button').find((b) => b.text().includes(id.dashboard.manageProjects))
    await manageBtn!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectManage.title)
  })

  it('menampilkan progress deterministik, checklist, widget, dan aktivitas nyata', async () => {
    mockedSummary.mockResolvedValue(summary())
    const { wrapper } = await setup([proj('a', 'Toko Online')])

    expect(mockedSummary).toHaveBeenCalledWith('a')
    const text = wrapper.text()
    expect(text).toContain(id.dashboard.activeProject.replace('{name}', 'Toko Online'))
    expect(text).toContain('45%')
    expect(wrapper.find('[role="progressbar"]').attributes('aria-valuenow')).toBe('45')

    for (const item of checklist) {
      expect(wrapper.text()).toContain(i18n.global.t('dashboard.checklist.' + item.key))
    }
    const states = wrapper.findAll('.sr-only').map((el) => el.text())
    expect(states.filter((s) => s === id.dashboard.checklistDone)).toHaveLength(4)
    expect(states.filter((s) => s === id.dashboard.checklistPending)).toHaveLength(4)

    expect(wrapper.find('[data-widget="activeProjects"]').text()).toContain('2')
    expect(wrapper.find('[data-widget="architecture"]').text()).toContain('1')
    expect(wrapper.find('[data-widget="architecture"]').text()).toContain('1 terkunci dari 2 keputusan')
    expect(wrapper.find('[data-widget="designSystem"]').text()).toContain('3 token · 1 komponen')
    expect(wrapper.find('[data-widget="uiux"]').text()).toContain('2 halaman · 5 node')
    expect(wrapper.find('[data-widget="backend"]').text()).toContain('1 terhubung · 1 binding · 1 endpoint')
    expect(wrapper.find('[data-widget="ai"]').text()).toContain('1 selesai · 1 berjalan · 0 menunggu approval')
    expect(wrapper.find('[data-widget="git"]').text()).toContain('1 repo · 2 commit')
    expect(wrapper.find('[data-widget="openIssues"]').text()).toContain('1 error terbuka')

    expect(text).toContain(id.dashboard.actions.projectCreate)
    expect(text).toContain(id.dashboard.actions.projectUpdate)
    expect(text).toContain('user')
  })

  it('summary kosong menampilkan empty state jujur di widget dan aktivitas', async () => {
    mockedSummary.mockResolvedValue(
      summary({
        activeProjects: 1,
        overallProgress: 0,
        checklist: checklist.map((c) => ({ ...c, achieved: false })) as unknown as projects.ProgressItem[],
        architecture: { decisions: 0, locked: 0 },
        designSystem: { tokens: 0, components: 0 },
        uiux: { pages: 0, nodes: 0, missingNodeKeys: 0 },
        backend: { endpoints: 0, bindings: 0, connectedBindings: 0 },
        ai: { tasks: 0, running: 0, waitingApproval: 0, completed: 0 },
        git: { repositories: 0, commits: 0 },
        recentActivities: [],
        openIssues: 0,
      }),
    )
    const { wrapper } = await setup([proj('a', 'Kosong')])
    const text = wrapper.text()

    expect(text).toContain('0%')
    expect(text).toContain(id.dashboard.empty.architecture)
    expect(text).toContain(id.dashboard.empty.designSystem)
    expect(text).toContain(id.dashboard.empty.uiux)
    expect(text).toContain(id.dashboard.empty.backend)
    expect(text).toContain(id.dashboard.empty.ai)
    expect(text).toContain(id.dashboard.empty.git)
    expect(text).toContain(id.dashboard.empty.issues)
    expect(text).toContain(id.dashboard.empty.activities)
  })

  it('error summary menampilkan pesan dan tombol Coba lagi memuat ulang', async () => {
    mockedSummary
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'database sibuk' }))
      .mockResolvedValueOnce(summary())
    const { wrapper } = await setup([proj('a', 'Toko')])

    expect(wrapper.text()).toContain(id.dashboard.loadError)
    expect(wrapper.text()).toContain('database sibuk')

    const retry = wrapper.findAll('button').find((b) => b.text() === id.common.retry)
    await retry!.trigger('click')
    await flushPromises()
    await flushPromises()

    expect(mockedSummary).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('45%')
  })

  it('mengganti proyek aktif memuat ulang summary proyek baru', async () => {
    mockedSummary.mockImplementation(async (projectId: string) =>
      summary({ overallProgress: projectId === 'a' ? 10 : 20 }),
    )
    const { wrapper, store } = await setup([proj('a', 'Alpha'), proj('b', 'Beta')])

    expect(wrapper.text()).toContain('10%')
    await store.setActiveProject('b')
    await flushPromises()
    await flushPromises()

    expect(mockedSummary).toHaveBeenLastCalledWith('b')
    expect(wrapper.text()).toContain(id.dashboard.activeProject.replace('{name}', 'Beta'))
    expect(wrapper.text()).toContain('20%')
  })

  it('error memuat daftar proyek menampilkan pesan dan retry memulihkan', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    mockedList
      .mockReset()
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'gagal memuat daftar' }))
      .mockResolvedValueOnce([proj('a', 'Alpha')])
    mockedSummary.mockResolvedValue(summary())
    const store = useProjectStore()
    await store.loadProjects()
    const wrapper = mount(DashboardView, { global: { plugins: [pinia] } })
    await flushPromises()

    expect(wrapper.text()).toContain('gagal memuat daftar')

    const retry = wrapper.findAll('button').find((b) => b.text() === id.common.retry)
    await retry!.trigger('click')
    await flushPromises()
    await flushPromises()

    expect(wrapper.text()).toContain('45%')
  })

  it('error pada widget aktivitas/widget lain tidak membuat data palsu (missingNodeKeys ditampilkan)', async () => {
    mockedSummary.mockResolvedValue(
      summary({ uiux: { pages: 2, nodes: 5, missingNodeKeys: 2 } }),
    )
    const { wrapper } = await setup([proj('a', 'Toko')])

    expect(wrapper.find('[data-widget="uiux"]').text()).toContain('2 node tanpa ID')
  })
  it('respons summary proyek lama yang terlambat tidak menimpa proyek aktif baru', async () => {
    let resolveA!: (value: projects.DashboardSummary) => void
    let resolveB!: (value: projects.DashboardSummary) => void
    mockedSummary.mockImplementation(
      (projectId: string) =>
        new Promise<projects.DashboardSummary>((resolve) => {
          if (projectId === 'a') resolveA = resolve
          else resolveB = resolve
        }),
    )
    const { wrapper, store } = await setup([proj('a', 'Alpha'), proj('b', 'Beta')])

    await store.setActiveProject('b')
    await flushPromises()
    resolveB(summary({ overallProgress: 20 }))
    await flushPromises()
    expect(wrapper.find('[role="progressbar"]').attributes('aria-valuenow')).toBe('20')

    // Respons proyek A yang terlambat harus diabaikan.
    resolveA(summary({ overallProgress: 10, recentActivities: [] }))
    await flushPromises()

    expect(wrapper.find('[role="progressbar"]').attributes('aria-valuenow')).toBe('20')
    expect(wrapper.text()).toContain(id.dashboard.activeProject.replace('{name}', 'Beta'))
    expect(wrapper.text()).not.toContain(id.dashboard.activeProject.replace('{name}', 'Alpha'))
  })

})
