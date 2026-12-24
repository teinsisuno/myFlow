import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import {
  GetSetting,
  ProjectArchive,
  ProjectCreate,
  ProjectDelete,
  ProjectDuplicate,
  ProjectPurge,
  ProjectRestore,
  ProjectUpdate,
  ProjectsList,
  ProjectsTemplates,
  SetSetting,
} from '../../wailsjs/go/main/App'
import type { projects } from '../../wailsjs/go/models'
import { LAST_PROJECT_SETTING_KEY, useProjectStore } from './project'

vi.mock('../../wailsjs/go/main/App', () => ({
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

const mockedList = vi.mocked(ProjectsList)
const mockedGetSetting = vi.mocked(GetSetting)
const mockedSetSetting = vi.mocked(SetSetting)
const mockedCreate = vi.mocked(ProjectCreate)
const mockedUpdate = vi.mocked(ProjectUpdate)
const mockedArchive = vi.mocked(ProjectArchive)
const mockedRestore = vi.mocked(ProjectRestore)
const mockedDuplicate = vi.mocked(ProjectDuplicate)
const mockedDelete = vi.mocked(ProjectDelete)
const mockedPurge = vi.mocked(ProjectPurge)
const mockedTemplates = vi.mocked(ProjectsTemplates)

function proj(id: string, name: string, status = 'active'): projects.Project {
  return {
    id,
    userId: '',
    name,
    description: '',
    status,
    templateId: 'tpl-1',
    templateKey: 'blank',
    templateName: 'Blank Project',
    deletedAt: '',
    createdAt: '2026-12-24T00:00:00Z',
    updatedAt: '2026-12-24T00:00:00Z',
  } as unknown as projects.Project
}

function detail(p: projects.Project): projects.ProjectDetail {
  return { project: p, settings: {} } as unknown as projects.ProjectDetail
}

describe('useProjectStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    for (const fn of [
      mockedList, mockedGetSetting, mockedSetSetting, mockedCreate, mockedUpdate,
      mockedArchive, mockedRestore, mockedDuplicate, mockedDelete, mockedPurge, mockedTemplates,
    ]) {
      fn.mockReset()
    }
    mockedGetSetting.mockResolvedValue('')
    mockedSetSetting.mockResolvedValue(undefined)
    mockedList.mockResolvedValue([])
    mockedArchive.mockResolvedValue(undefined)
    mockedRestore.mockResolvedValue(undefined)
    mockedDelete.mockResolvedValue(undefined)
    mockedPurge.mockResolvedValue(undefined)
    mockedTemplates.mockResolvedValue([])
  })

  it('memulai dalam keadaan kosong', () => {
    const store = useProjectStore()
    expect(store.projects).toEqual([])
    expect(store.activeProjectId).toBeNull()
    expect(store.activeProject).toBeNull()
    expect(store.loaded).toBe(false)
  })

  it('loadProjects memilih proyek aktif pertama dan menyimpan ui.last_project_id', async () => {
    const a = proj('a', 'Alpha')
    const b = proj('b', 'Beta')
    const c = proj('c', 'Gamma', 'archived')
    mockedList.mockResolvedValue([a, b, c])
    const store = useProjectStore()

    await store.loadProjects()

    expect(store.loaded).toBe(true)
    expect(store.loading).toBe(false)
    expect(store.error).toBeNull()
    expect(store.activeProjectId).toBe('a')
    expect(store.activeProject?.name).toBe('Alpha')
    expect(store.activeProjects.map((p) => p.id)).toEqual(['a', 'b'])
    expect(store.archivedProjects.map((p) => p.id)).toEqual(['c'])
    expect(mockedGetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY)
    expect(mockedSetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY, 'a')
  })

  it('menghormati ui.last_project_id tersimpan bila masih aktif', async () => {
    mockedGetSetting.mockResolvedValue('b')
    mockedList.mockResolvedValue([proj('a', 'Alpha'), proj('b', 'Beta')])
    const store = useProjectStore()

    await store.loadProjects()

    expect(store.activeProjectId).toBe('b')
    expect(mockedSetSetting).not.toHaveBeenCalled()
  })

  it('mengabaikan id tersimpan yang tidak ada/arsip dan menyimpan pilihan pengganti', async () => {
    mockedGetSetting.mockResolvedValue('hilang')
    mockedList.mockResolvedValue([proj('a', 'Alpha'), proj('c', 'Gamma', 'archived')])
    const store = useProjectStore()

    await store.loadProjects()

    expect(store.activeProjectId).toBe('a')
    expect(mockedSetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY, 'a')
  })

  it('activeProjectId null bila semua proyek diarsipkan', async () => {
    mockedList.mockResolvedValue([proj('c', 'Gamma', 'archived')])
    const store = useProjectStore()

    await store.loadProjects()

    expect(store.activeProjectId).toBeNull()
    expect(store.activeProject).toBeNull()
  })

  it('loadProjects mencatat error tanpa melempar', async () => {
    mockedList.mockRejectedValue(JSON.stringify({ code: 'MF-DB-500', message: 'database sibuk' }))
    const store = useProjectStore()

    await store.loadProjects()

    expect(store.error).toBe('database sibuk')
    expect(store.loaded).toBe(false)
    expect(store.loading).toBe(false)
  })

  it('setActiveProject menyimpan pilihan dan mengabaikan proyek tidak dikenal', async () => {
    mockedList.mockResolvedValue([proj('a', 'Alpha'), proj('b', 'Beta')])
    const store = useProjectStore()
    await store.loadProjects()
    mockedSetSetting.mockClear()

    await store.setActiveProject('b')
    expect(store.activeProjectId).toBe('b')
    expect(mockedSetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY, 'b')

    mockedSetSetting.mockClear()
    await store.setActiveProject('tidak-ada')
    expect(store.activeProjectId).toBe('b')
    expect(mockedSetSetting).not.toHaveBeenCalled()
  })

  it('create memanggil binding, memilih proyek baru, dan menyimpan pilihan', async () => {
    const a = proj('a', 'Alpha')
    const c = proj('c', 'Toko Online')
    mockedList.mockResolvedValueOnce([a]).mockResolvedValueOnce([a, c])
    mockedCreate.mockResolvedValue(detail(c))
    const store = useProjectStore()
    await store.loadProjects()
    mockedSetSetting.mockClear()

    const input = {
      name: 'Toko Online',
      description: 'Deskripsi',
      templateKey: 'web-app',
      folderMode: 'none',
      folderPath: '',
    } as unknown as projects.ProjectInput
    const result = await store.create(input)

    expect(mockedCreate).toHaveBeenCalledWith(input)
    expect(result.project.id).toBe('c')
    expect(store.activeProjectId).toBe('c')
    expect(store.projects.map((p) => p.id)).toEqual(['a', 'c'])
    expect(mockedSetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY, 'c')
  })

  it('archive proyek aktif berpindah ke proyek aktif lain', async () => {
    const a = proj('a', 'Alpha')
    const b = proj('b', 'Beta')
    const aArchived = proj('a', 'Alpha', 'archived')
    mockedList.mockResolvedValueOnce([a, b]).mockResolvedValueOnce([b, aArchived])
    mockedArchive.mockResolvedValue(undefined)
    const store = useProjectStore()
    await store.loadProjects()
    mockedSetSetting.mockClear()

    await store.archive('a')

    expect(mockedArchive).toHaveBeenCalledWith('a')
    expect(store.activeProjectId).toBe('b')
    expect(mockedSetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY, 'b')
  })

  it('restore memilih proyek yang dipulihkan', async () => {
    const a = proj('a', 'Alpha')
    const b = proj('b', 'Beta', 'archived')
    mockedList.mockResolvedValueOnce([a, b]).mockResolvedValueOnce([a, proj('b', 'Beta')])
    mockedRestore.mockResolvedValue(undefined)
    const store = useProjectStore()
    await store.loadProjects()
    mockedSetSetting.mockClear()

    await store.restore('b')

    expect(mockedRestore).toHaveBeenCalledWith('b')
    expect(store.activeProjectId).toBe('b')
    expect(mockedSetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY, 'b')
  })

  it('duplicate memilih salinan proyek', async () => {
    const a = proj('a', 'Alpha')
    const dup = proj('d', 'Alpha (Salinan)')
    mockedList.mockResolvedValueOnce([a]).mockResolvedValueOnce([a, dup])
    mockedDuplicate.mockResolvedValue(dup)
    const store = useProjectStore()
    await store.loadProjects()
    mockedSetSetting.mockClear()

    const result = await store.duplicate('a')

    expect(mockedDuplicate).toHaveBeenCalledWith('a')
    expect(result.id).toBe('d')
    expect(store.activeProjectId).toBe('d')
    expect(mockedSetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY, 'd')
  })

  it('purge memanggil binding dengan konfirmasi dan memperbarui daftar', async () => {
    const a = proj('a', 'Alpha')
    const b = proj('b', 'Beta')
    mockedList.mockResolvedValueOnce([a, b]).mockResolvedValueOnce([b])
    mockedPurge.mockResolvedValue(undefined)
    const store = useProjectStore()
    await store.loadProjects()
    mockedSetSetting.mockClear()

    await store.purge('a', 'Alpha')

    expect(mockedPurge).toHaveBeenCalledWith('a', 'Alpha')
    expect(store.activeProjectId).toBe('b')
    expect(mockedSetSetting).toHaveBeenCalledWith(LAST_PROJECT_SETTING_KEY, 'b')
  })

  it('softDelete memanggil ProjectDelete dan memperbarui daftar', async () => {
    mockedList.mockResolvedValueOnce([proj('a', 'Alpha'), proj('b', 'Beta')]).mockResolvedValueOnce([proj('b', 'Beta')])
    mockedDelete.mockResolvedValue(undefined)
    const store = useProjectStore()
    await store.loadProjects()

    await store.softDelete('a')

    expect(mockedDelete).toHaveBeenCalledWith('a')
    expect(store.projects.map((p) => p.id)).toEqual(['b'])
  })

  it('update memanggil ProjectUpdate dan memuat ulang daftar', async () => {
    const a = proj('a', 'Alpha')
    mockedList.mockResolvedValueOnce([a]).mockResolvedValueOnce([proj('a', 'Alpha Baru')])
    mockedUpdate.mockResolvedValue(proj('a', 'Alpha Baru'))
    const store = useProjectStore()
    await store.loadProjects()

    await store.update('a', { name: 'Alpha Baru', description: '' } as unknown as projects.ProjectUpdateInput)

    expect(mockedUpdate).toHaveBeenCalledWith('a', { name: 'Alpha Baru', description: '' })
    expect(store.projects[0].name).toBe('Alpha Baru')
  })

  it('loadTemplates memuat sekali dan mendukung muat ulang', async () => {
    const tpl = { id: 't1', templateKey: 'blank', name: 'Blank Project', description: '', kind: 'builtin', stackNote: '' } as unknown as projects.Template
    mockedTemplates.mockResolvedValue([tpl])
    const store = useProjectStore()

    await store.loadTemplates()
    await store.loadTemplates()
    expect(mockedTemplates).toHaveBeenCalledTimes(1)
    expect(store.templates).toHaveLength(1)
    expect(store.templatesLoaded).toBe(true)

    await store.loadTemplates(true)
    expect(mockedTemplates).toHaveBeenCalledTimes(2)
  })

  it('loadTemplates mencatat templatesError tanpa menandai loaded', async () => {
    mockedTemplates.mockRejectedValue(JSON.stringify({ code: 'MF-DB-500', message: 'gagal' }))
    const store = useProjectStore()

    await store.loadTemplates()

    expect(store.templatesError).toBe('gagal')
    expect(store.templatesLoaded).toBe(false)
    expect(store.templatesLoading).toBe(false)
  })

  it('reset membersihkan seluruh state', async () => {
    mockedList.mockResolvedValue([proj('a', 'Alpha')])
    const store = useProjectStore()
    await store.loadProjects()

    store.reset()

    expect(store.projects).toEqual([])
    expect(store.activeProjectId).toBeNull()
    expect(store.loaded).toBe(false)
    expect(store.templates).toEqual([])
    expect(store.templatesLoaded).toBe(false)
    expect(store.error).toBeNull()
  })
})
