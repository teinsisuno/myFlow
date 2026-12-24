import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  ProjectCreate,
  ProjectUpdate,
  ProjectsList,
  ProjectsTemplates,
  SetSetting,
} from '../../../wailsjs/go/main/App'
import type { projects } from '../../../wailsjs/go/models'
import ProjectFormModal from './ProjectFormModal.vue'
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
const mockedCreate = vi.mocked(ProjectCreate)
const mockedUpdate = vi.mocked(ProjectUpdate)
const mockedSetSetting = vi.mocked(SetSetting)

function tpl(idKey: string, key: string, name: string, description = ''): projects.Template {
  return {
    id: idKey,
    templateKey: key,
    name,
    description,
    kind: 'builtin',
    stackNote: '',
    createdAt: '',
    updatedAt: '',
  } as unknown as projects.Template
}

function proj(projId: string, name: string): projects.Project {
  return {
    id: projId,
    userId: '',
    name,
    description: '',
    status: 'active',
    templateId: 't-blank',
    templateKey: 'blank',
    templateName: 'Blank Project',
    deletedAt: '',
    createdAt: '',
    updatedAt: '',
  } as unknown as projects.Project
}

function detail(p: projects.Project): projects.ProjectDetail {
  return { project: p, settings: {} } as unknown as projects.ProjectDetail
}

async function mountForm(project?: projects.Project) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const wrapper = mount(ProjectFormModal, {
    props: project ? { project } : {},
    global: { plugins: [pinia] },
  })
  await flushPromises()
  return { wrapper, pinia }
}

describe('ProjectFormModal', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedList.mockReset().mockResolvedValue([])
    mockedTemplates
      .mockReset()
      .mockResolvedValue([
        tpl('t-blank', 'blank', 'Blank Project'),
        tpl('t-web', 'web-app', 'Web Application', 'Catatan web'),
      ])
    mockedCreate.mockReset()
    mockedUpdate.mockReset()
    mockedSetSetting.mockReset().mockResolvedValue(undefined)
  })

  it('mode buat: memuat template, default blank, dan folder default Nanti Saja', async () => {
    const { wrapper } = await mountForm()

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectForm.createTitle)
    expect(mockedTemplates).toHaveBeenCalled()
    const select = wrapper.find('#project-template')
    expect((select.element as HTMLSelectElement).value).toBe('blank')
    expect(select.text()).toContain('Blank Project')
    expect(select.text()).toContain('Web Application')
    expect(wrapper.text()).toContain(id.templates.blank)
    expect(wrapper.find('#project-folder-path').exists()).toBe(false)
    expect(wrapper.text()).toContain(id.projectForm.folderLaterHint)
  })

  it('memilih mode folder Buat Baru / Hubungkan menampilkan input path yang sesuai', async () => {
    const { wrapper } = await mountForm()

    await wrapper.find('input[name="folder-mode"][value="create"]').setValue(true)
    expect(wrapper.find('#project-folder-path').exists()).toBe(true)
    expect(wrapper.text()).toContain(id.projectForm.folderPathCreate)
    expect(wrapper.text()).toContain(id.projectForm.folderCreateHint)

    await wrapper.find('input[name="folder-mode"][value="connect"]').setValue(true)
    expect(wrapper.text()).toContain(id.projectForm.folderPathConnect)
    expect(wrapper.text()).toContain(id.projectForm.folderConnectHint)
  })

  it('memvalidasi nama dan path folder tanpa memanggil backend', async () => {
    const { wrapper } = await mountForm()

    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toBe(id.projectForm.nameRequired)
    expect(mockedCreate).not.toHaveBeenCalled()

    await wrapper.find('#project-name').setValue('Toko')
    await wrapper.find('input[name="folder-mode"][value="create"]').setValue(true)
    await wrapper.find('form').trigger('submit')
    expect(wrapper.find('[role="alert"]').text()).toBe(id.projectForm.folderRequired)
    expect(mockedCreate).not.toHaveBeenCalled()
  })

  it('mengirim ProjectCreate dengan payload benar lalu emit saved & close', async () => {
    const created = proj('new-1', 'Toko')
    mockedCreate.mockResolvedValue(detail(created))
    mockedList.mockResolvedValue([created])
    const { wrapper } = await mountForm()

    await wrapper.find('#project-name').setValue('  Toko  ')
    await wrapper.find('#project-description').setValue('  Desc  ')
    await wrapper.find('#project-template').setValue('web-app')
    expect(wrapper.text()).toContain(id.templates.webApp)
    await wrapper.find('input[name="folder-mode"][value="connect"]').setValue(true)
    await wrapper.find('#project-folder-path').setValue('  C:/ws  ')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith({
      name: 'Toko',
      description: 'Desc',
      templateKey: 'web-app',
      folderMode: 'connect',
      folderPath: 'C:/ws',
    })
    expect(mockedSetSetting).toHaveBeenCalledWith('ui.last_project_id', 'new-1')
    expect(wrapper.emitted('saved')).toBeTruthy()
    expect(wrapper.emitted('close')).toBeTruthy()
  })

  it('menampilkan error backend dan tidak emit saved', async () => {
    mockedCreate.mockRejectedValue(
      JSON.stringify({ code: 'MF-FS-400', message: 'Folder sudah ada di path tersebut.' }),
    )
    const { wrapper } = await mountForm()

    await wrapper.find('#project-name').setValue('Toko')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toBe('Folder sudah ada di path tersebut.')
    expect(wrapper.emitted('saved')).toBeUndefined()
  })

  it('menampilkan error template dan tombol muat ulang memuat template', async () => {
    mockedTemplates
      .mockReset()
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'db sibuk' }))
      .mockResolvedValueOnce([tpl('t-blank', 'blank', 'Blank Project')])
    const { wrapper } = await mountForm()

    expect(wrapper.text()).toContain(id.projectForm.templateError)
    expect(wrapper.text()).toContain('db sibuk')
    expect(wrapper.find('#project-template').exists()).toBe(false)

    const retry = wrapper.findAll('button').find((b) => b.text() === id.projectForm.templateRetry)
    expect(retry).toBeDefined()
    await retry!.trigger('click')
    await flushPromises()

    expect(mockedTemplates).toHaveBeenCalledTimes(2)
    expect(wrapper.find('#project-template').exists()).toBe(true)
  })

  it('mode ubah: field template/folder tersembunyi dan memanggil ProjectUpdate', async () => {
    const existing = proj('a', 'Lama')
    mockedUpdate.mockResolvedValue({ ...existing, name: 'Baru' } as unknown as projects.Project)
    mockedList.mockResolvedValue([{ ...existing, name: 'Baru' } as unknown as projects.Project])
    const { wrapper } = await mountForm(existing)

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectForm.editTitle)
    expect(mockedTemplates).not.toHaveBeenCalled()
    expect((wrapper.find('#project-name').element as HTMLInputElement).value).toBe('Lama')
    expect(wrapper.find('#project-template').exists()).toBe(false)
    expect(wrapper.find('input[name="folder-mode"]').exists()).toBe(false)

    await wrapper.find('#project-name').setValue('Baru')
    await wrapper.find('#project-description').setValue('Deskripsi baru')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('a', { name: 'Baru', description: 'Deskripsi baru' })
    expect(wrapper.emitted('saved')).toBeTruthy()
    expect(wrapper.emitted('close')).toBeTruthy()
  })

  it('tombol Batal dan tombol tutup emit close', async () => {
    const { wrapper } = await mountForm()

    const cancel = wrapper.findAll('button').find((b) => b.text() === id.common.cancel)
    await cancel!.trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)

    await wrapper.find(`button[aria-label="${id.common.close}"]`).trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(2)
  })

  it('memakai store project dengan state bersih', async () => {
    const { pinia } = await mountForm()
    expect(useProjectStore(pinia).templatesLoaded).toBe(true)
  })
})
