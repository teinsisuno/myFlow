import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { ExportProject, ImportProject, ImportProjectPreview } from '../../wailsjs/go/main/App'
import { useImportExportStore } from './exportImport'

vi.mock('../../wailsjs/go/main/App', () => ({
  ExportProject: vi.fn(),
  ImportProject: vi.fn(),
  ImportProjectPreview: vi.fn(),
}))

describe('useImportExportStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(ExportProject).mockReset().mockResolvedValue('C:\\out\\export.json')
    vi.mocked(ImportProjectPreview).mockReset().mockResolvedValue({
      sourcePath: 'C:\\in\\export.zip',
      fileName: 'export.zip',
      format: 'zip',
      formatVersion: 1,
      appVersion: '0.1.0-dev',
      exportedAt: '2026-12-25T10:00:00Z',
      project: { name: 'Proyek Impor', description: '' },
      sections: ['requirements'],
      counts: { requirements: 2 },
      warnings: [],
      conflicts: [],
      importable: true,
    } as never)
    vi.mocked(ImportProject).mockReset().mockResolvedValue({
      projectId: 'new-id',
      projectName: 'Proyek Impor',
      status: 'active',
      sections: ['requirements'],
      counts: { requirements: 2 },
      warnings: [],
      reindexed: true,
    } as never)
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  it('toggleSection menjaga entire eksklusif', () => {
    const store = useImportExportStore()
    expect(store.selectedSections).toEqual(['entire'])
    store.toggleSection('requirements')
    expect(store.selectedSections).toEqual(['requirements'])
    store.toggleSection('backend')
    expect(store.selectedSections).toEqual(['requirements', 'backend'])
    store.toggleSection('entire')
    expect(store.selectedSections).toEqual(['entire'])
    store.toggleSection('entire')
    expect(store.selectedSections).toEqual([])
  })

  it('runExport mengirim bagian terpilih dan format', async () => {
    const store = useImportExportStore()
    store.toggleSection('uiux')
    store.format = 'html'
    expect(await store.runExport('p1')).toBe(true)
    expect(ExportProject).toHaveBeenCalledWith('p1', ['uiux'], 'html')
    expect(store.lastExportPath).toBe('C:\\out\\export.json')
  })

  it('runExport menandai batal dan menolak tanpa bagian', async () => {
    const store = useImportExportStore()
    store.selectedSections = []
    expect(await store.runExport('p1')).toBe(false)
    expect(store.exportError).toBe('NO_SECTIONS')
    expect(ExportProject).not.toHaveBeenCalled()

    store.selectedSections = ['entire']
    vi.mocked(ExportProject).mockResolvedValue('')
    expect(await store.runExport('p1')).toBe(false)
    expect(store.exportCanceled).toBe(true)
    expect(store.lastExportPath).toBeNull()
  })

  it('runExport menangkap error binding', async () => {
    const store = useImportExportStore()
    vi.mocked(ExportProject).mockRejectedValue(
      JSON.stringify({ code: 'MF-EXP-GIT', message: 'belum repo Git' }),
    )
    expect(await store.runExport('p1')).toBe(false)
    expect(store.exportError).toBe('belum repo Git')
  })

  it('pickPreview dan confirmImport mengisi preview lalu hasil', async () => {
    const store = useImportExportStore()
    expect(await store.pickPreview()).toBe(true)
    expect(store.preview?.project.name).toBe('Proyek Impor')
    expect(ImportProjectPreview).toHaveBeenCalledWith('')
    expect(await store.confirmImport()).toBe(true)
    expect(ImportProject).toHaveBeenCalledWith('C:\\in\\export.zip')
    expect(store.importResult?.projectId).toBe('new-id')
  })

  it('pickPreview batal saat dialog ditutup', async () => {
    const store = useImportExportStore()
    vi.mocked(ImportProjectPreview).mockResolvedValue({ sourcePath: '' } as never)
    expect(await store.pickPreview()).toBe(false)
    expect(store.preview).toBeNull()
    expect(store.previewError).toBeNull()
  })

  it('confirmImport tanpa preview tidak memanggil binding', async () => {
    const store = useImportExportStore()
    expect(await store.confirmImport()).toBe(false)
    expect(ImportProject).not.toHaveBeenCalled()
  })
})
