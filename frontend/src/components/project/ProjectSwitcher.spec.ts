import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { ProjectRestore, ProjectsList, ProjectsTemplates, SetSetting } from '../../../wailsjs/go/main/App'
import type { projects } from '../../../wailsjs/go/models'
import ProjectSwitcher from './ProjectSwitcher.vue'
import { useProjectStore } from '../../stores/project'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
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
  DashboardSummary: vi.fn(),
  ProjectFolderConnect: vi.fn(),
  ProjectFolderCreate: vi.fn(),
  ProjectFolderDetach: vi.fn(),
  ProjectFolderScan: vi.fn(),
  ProjectTemplateDelete: vi.fn(),
  ProjectTemplateSave: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedList = vi.mocked(ProjectsList)
const mockedTemplates = vi.mocked(ProjectsTemplates)
const mockedRestore = vi.mocked(ProjectRestore)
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

async function setup(list: projects.Project[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedList.mockResolvedValueOnce(list)
  const store = useProjectStore()
  await store.loadProjects()
  const wrapper = mount(ProjectSwitcher, { global: { plugins: [pinia] } })
  await flushPromises()
  return { wrapper, store, pinia }
}

async function openMenu(wrapper: Awaited<ReturnType<typeof setup>>['wrapper']) {
  await wrapper.find(`button[aria-label="${id.projectSwitcher.toggleAria}"]`).trigger('click')
  await nextTick()
}

describe('ProjectSwitcher', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedList.mockReset().mockResolvedValue([])
    mockedTemplates.mockReset().mockResolvedValue([])
    mockedRestore.mockReset().mockResolvedValue(undefined)
    mockedSetSetting.mockReset().mockResolvedValue(undefined)
  })

  it('menampilkan nama proyek aktif dan dropdown berisi proyek aktif, arsip, dan aksi', async () => {
    const { wrapper } = await setup([proj('a', 'Alpha'), proj('b', 'Beta'), proj('c', 'Gamma', 'archived')])

    const toggle = wrapper.find(`button[aria-label="${id.projectSwitcher.toggleAria}"]`)
    expect(toggle.text()).toContain('Alpha')
    expect(toggle.attributes('aria-expanded')).toBe('false')

    await openMenu(wrapper)
    expect(wrapper.find('[role="menu"]').exists()).toBe(true)
    expect(toggle.attributes('aria-expanded')).toBe('true')
    const items = wrapper.findAll('[role="menuitemradio"]')
    expect(items).toHaveLength(2)
    expect(items[0].text()).toContain('Alpha')
    expect(items[0].attributes('aria-checked')).toBe('true')
    expect(items[1].text()).toContain('Beta')
    expect(items[1].attributes('aria-checked')).toBe('false')
    expect(wrapper.text()).toContain(id.projectSwitcher.archivedSection)
    expect(wrapper.text()).toContain('Gamma')
    expect(wrapper.text()).toContain(id.projectSwitcher.newProject)
    expect(wrapper.text()).toContain(id.projectSwitcher.manageProjects)
  })

  it('menampilkan status kosong saat belum ada proyek', async () => {
    const { wrapper } = await setup([])

    expect(wrapper.find(`button[aria-label="${id.projectSwitcher.toggleAria}"]`).text()).toContain(
      id.projectSwitcher.noProject,
    )
    await openMenu(wrapper)
    expect(wrapper.text()).toContain(id.projectSwitcher.noProjectHint)
  })

  it('memilih proyek mengganti proyek aktif dan menyimpan ui.last_project_id', async () => {
    const { wrapper, store } = await setup([proj('a', 'Alpha'), proj('b', 'Beta')])
    mockedSetSetting.mockClear()
    await openMenu(wrapper)

    await wrapper.findAll('[role="menuitemradio"]')[1].trigger('click')
    await flushPromises()

    expect(store.activeProjectId).toBe('b')
    expect(mockedSetSetting).toHaveBeenCalledWith('ui.last_project_id', 'b')
    expect(wrapper.find(`button[aria-label="${id.projectSwitcher.toggleAria}"]`).text()).toContain('Beta')
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('memulihkan proyek arsip dari dropdown', async () => {
    const archived = proj('c', 'Gamma', 'archived')
    const { wrapper, store } = await setup([proj('a', 'Alpha'), archived])
    mockedList.mockResolvedValueOnce([proj('a', 'Alpha'), proj('c', 'Gamma')])
    await openMenu(wrapper)

    const restoreBtn = wrapper.findAll('button').find((b) => b.text() === id.projectManage.restore)
    await restoreBtn!.trigger('click')
    await flushPromises()

    expect(mockedRestore).toHaveBeenCalledWith('c')
    expect(store.activeProjectId).toBe('c')
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('tombol Proyek Baru membuka modal pembuatan proyek', async () => {
    const { wrapper } = await setup([proj('a', 'Alpha')])
    await openMenu(wrapper)

    const newBtn = wrapper.findAll('[role="menuitem"]').find((b) => b.text().includes(id.projectSwitcher.newProject))
    await newBtn!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectForm.createTitle)
    expect(mockedTemplates).toHaveBeenCalled()
  })

  it('Kelola Proyek membuka modal kelola; Ubah berpindah ke form edit', async () => {
    const { wrapper } = await setup([proj('a', 'Alpha')])
    await openMenu(wrapper)

    const manageBtn = wrapper
      .findAll('[role="menuitem"]')
      .find((b) => b.text().includes(id.projectSwitcher.manageProjects))
    await manageBtn!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectManage.title)
    const editBtn = wrapper
      .find('[data-project-id="a"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.edit))
    await editBtn!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectForm.editTitle)
    expect((wrapper.find('#project-name').element as HTMLInputElement).value).toBe('Alpha')
  })

  it('dropdown tertutup dengan Escape dan klik di luar', async () => {
    const { wrapper } = await setup([proj('a', 'Alpha')])
    await openMenu(wrapper)
    expect(wrapper.find('[role="menu"]').exists()).toBe(true)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)

    await openMenu(wrapper)
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await nextTick()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('menampilkan error pemuatan dan tombol Coba lagi memuat ulang daftar', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    mockedList.mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'gagal memuat proyek' }))
    const store = useProjectStore()
    await store.loadProjects()
    const wrapper = mount(ProjectSwitcher, { global: { plugins: [pinia] } })
    await flushPromises()
    await openMenu(wrapper)

    expect(wrapper.text()).toContain('gagal memuat proyek')
    mockedList.mockResolvedValueOnce([proj('a', 'Alpha')])
    const retry = wrapper.findAll('button').find((b) => b.text() === id.common.retry)
    await retry!.trigger('click')
    await flushPromises()

    expect(wrapper.findAll('[role="menuitemradio"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('Alpha')
  })
})
