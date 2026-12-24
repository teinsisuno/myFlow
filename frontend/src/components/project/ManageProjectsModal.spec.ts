import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ProjectArchive, ProjectDuplicate, ProjectPurge, ProjectRestore, ProjectsList } from '../../../wailsjs/go/main/App'
import type { projects } from '../../../wailsjs/go/models'
import ManageProjectsModal from './ManageProjectsModal.vue'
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
const mockedArchive = vi.mocked(ProjectArchive)
const mockedRestore = vi.mocked(ProjectRestore)
const mockedDuplicate = vi.mocked(ProjectDuplicate)
const mockedPurge = vi.mocked(ProjectPurge)

function proj(projId: string, name: string, status = 'active', folder?: Partial<projects.Folder>): projects.Project {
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
    folder: folder
      ? ({
          id: `f-${projId}`,
          projectId: projId,
          path: 'C:/ws',
          kind: 'connected',
          isActive: true,
          isNetwork: false,
          createdAt: '',
          updatedAt: '',
          ...folder,
        } as unknown as projects.Folder)
      : undefined,
  } as unknown as projects.Project
}

async function mountModal(list: projects.Project[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedList.mockResolvedValueOnce(list)
  const wrapper = mount(ManageProjectsModal, { global: { plugins: [pinia] } })
  await flushPromises()
  return { wrapper, pinia }
}

describe('ManageProjectsModal', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedList.mockReset().mockResolvedValue([])
    mockedArchive.mockReset().mockResolvedValue(undefined)
    mockedRestore.mockReset().mockResolvedValue(undefined)
    mockedDuplicate.mockReset()
    mockedPurge.mockReset().mockResolvedValue(undefined)
  })

  it('menampilkan proyek aktif & arsip dengan folder dan badge proyek aktif', async () => {
    const a = proj('a', 'Alpha', 'active', { path: 'D:/kerja/alpha', isNetwork: true })
    const b = proj('b', 'Beta', 'archived')
    const { wrapper } = await mountModal([a, b])

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectManage.title)
    const rowA = wrapper.find('[data-project-id="a"]')
    expect(rowA.exists()).toBe(true)
    expect(rowA.text()).toContain('Alpha')
    expect(rowA.text()).toContain('Blank Project')
    expect(rowA.text()).toContain('D:/kerja/alpha')
    expect(rowA.text()).toContain(id.projectManage.current)
    expect(rowA.text()).toContain(id.projectManage.folderNetwork)
    expect(rowA.text()).toContain(id.projectManage.archive)
    expect(rowA.text()).toContain(id.projectManage.duplicate)
    expect(rowA.text()).toContain(id.projectManage.delete)

    const rowB = wrapper.find('[data-project-id="b"]')
    expect(rowB.exists()).toBe(true)
    expect(rowB.text()).toContain(id.projectManage.folderNone)
    expect(rowB.text()).toContain(id.projectManage.restore)
    expect(wrapper.text()).toContain(id.projectManage.archivedSection)
  })

  it('tombol Ubah emit edit dengan proyek terpilih', async () => {
    const a = proj('a', 'Alpha')
    const { wrapper } = await mountModal([a])
    const editButton = wrapper
      .find('[data-project-id="a"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.edit))

    await editButton!.trigger('click')
    expect(wrapper.emitted('edit')).toEqual([[a]])
  })

  it('arsipkan memanggil ProjectArchive dan memperbarui daftar', async () => {
    const a = proj('a', 'Alpha')
    const { wrapper } = await mountModal([a])
    mockedList.mockResolvedValueOnce([proj('a', 'Alpha', 'archived')])
    const archiveBtn = wrapper
      .find('[data-project-id="a"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.archive))

    await archiveBtn!.trigger('click')
    await flushPromises()

    expect(mockedArchive).toHaveBeenCalledWith('a')
    expect(wrapper.text()).toContain(id.projectManage.archivedSection)
    expect(wrapper.find('[data-project-id="a"]').text()).toContain(id.projectManage.restore)
  })

  it('pulihkan dan ganduplikasi memanggil binding dan memperbarui daftar', async () => {
    const archived = proj('b', 'Beta', 'archived')
    const active = proj('a', 'Alpha')
    mockedDuplicate.mockResolvedValue(proj('d', 'Beta (Salinan)'))
    const { wrapper } = await mountModal([active, archived])
    mockedList
      .mockResolvedValueOnce([active, proj('b', 'Beta')])
      .mockResolvedValueOnce([active, proj('b', 'Beta'), proj('d', 'Beta (Salinan)')])
    const restoreBtn = wrapper
      .find('[data-project-id="b"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.restore))
    await restoreBtn!.trigger('click')
    await flushPromises()
    expect(mockedRestore).toHaveBeenCalledWith('b')

    const dupBtn = wrapper
      .find('[data-project-id="a"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.duplicate))
    await dupBtn!.trigger('click')
    await flushPromises()
    expect(mockedDuplicate).toHaveBeenCalledWith('a')
    expect(wrapper.text()).toContain('Beta (Salinan)')
  })

  it('alur hapus permanen: konfirmasi nama harus cocok lalu memanggil ProjectPurge', async () => {
    const a = proj('a', 'Alpha')
    const { wrapper } = await mountModal([a])

    const deleteBtn = wrapper
      .find('[data-project-id="a"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.delete))
    await deleteBtn!.trigger('click')

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectManage.deleteTitle)
    expect(wrapper.text()).toContain(id.projectManage.deleteConfirm.replace('{name}', 'Alpha'))

    const submit = () => wrapper.findAll('button').find((b) => b.text().includes(id.projectManage.deleteSubmit))!
    expect(submit().attributes('disabled')).toBeDefined()

    await wrapper.find('#delete-confirm-name').setValue('Alph')
    expect(wrapper.text()).toContain(id.projectManage.deleteMismatch)
    expect(submit().attributes('disabled')).toBeDefined()

    await wrapper.find('#delete-confirm-name').setValue('Alpha')
    expect(wrapper.text()).not.toContain(id.projectManage.deleteMismatch)
    expect(submit().attributes('disabled')).toBeUndefined()

    await submit().trigger('click')
    await flushPromises()

    expect(mockedPurge).toHaveBeenCalledWith('a', 'Alpha')
    expect(wrapper.emitted('close')).toBeTruthy()
  })

  it('kegagalan hapus menampilkan pesan error tanpa menutup modal', async () => {
    mockedPurge.mockRejectedValue(JSON.stringify({ code: 'MF-DB-500', message: 'gagal menghapus proyek' }))
    const { wrapper } = await mountModal([proj('a', 'Alpha')])
    const deleteBtn = wrapper
      .find('[data-project-id="a"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.delete))
    await deleteBtn!.trigger('click')
    await wrapper.find('#delete-confirm-name').setValue('Alpha')
    const submit = wrapper.findAll('button').find((b) => b.text().includes(id.projectManage.deleteSubmit))!
    await submit.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('gagal menghapus proyek')
    expect(wrapper.emitted('close')).toBeUndefined()
  })

  it('kegagalan aksi arsip menampilkan pesan error', async () => {
    mockedArchive.mockRejectedValue(JSON.stringify({ code: 'MF-DB-500', message: 'gagal mengarsipkan' }))
    const { wrapper } = await mountModal([proj('a', 'Alpha')])
    const archiveBtn = wrapper
      .find('[data-project-id="a"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.archive))
    await archiveBtn!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('gagal mengarsipkan')
  })

  it('menampilkan empty state dan tombol tutup emit close', async () => {
    const { wrapper } = await mountModal([])
    expect(wrapper.text()).toContain(id.projectManage.empty)

    await wrapper.find(`button[aria-label="${id.common.close}"]`).trigger('click')
    expect(wrapper.emitted('close')).toBeTruthy()
  })

  it('batal di konfirmasi hapus kembali ke daftar proyek', async () => {
    const { wrapper } = await mountModal([proj('a', 'Alpha')])
    const deleteBtn = wrapper
      .find('[data-project-id="a"]')
      .findAll('button')
      .find((b) => b.text().includes(id.projectManage.delete))
    await deleteBtn!.trigger('click')
    const cancel = wrapper.findAll('button').find((b) => b.text() === id.projectManage.cancel)
    await cancel!.trigger('click')

    expect(wrapper.find('[role="dialog"]').attributes('aria-label')).toBe(id.projectManage.title)
    expect(wrapper.find('[data-project-id="a"]').exists()).toBe(true)
  })
})
