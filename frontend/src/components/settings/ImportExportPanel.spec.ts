import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  ExportProject,
  GetSetting,
  ImportProject,
  ImportProjectPreview,
  ProjectsList,
} from '../../../wailsjs/go/main/App'
import ImportExportPanel from './ImportExportPanel.vue'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  GetSetting: vi.fn(),
  SetSetting: vi.fn(),
  ProjectsList: vi.fn(),
  ProjectArchive: vi.fn(),
  ProjectCreate: vi.fn(),
  ProjectDelete: vi.fn(),
  ProjectDuplicate: vi.fn(),
  ProjectPurge: vi.fn(),
  ProjectRestore: vi.fn(),
  ProjectUpdate: vi.fn(),
  ProjectsTemplates: vi.fn(),
  ExportProject: vi.fn(),
  ImportProject: vi.fn(),
  ImportProjectPreview: vi.fn(),
}))

enableAutoUnmount(afterEach)

const project = {
  id: 'p1',
  name: 'Proyek Satu',
  description: '',
  status: 'active',
}

const preview = {
  sourcePath: 'C:\\in\\export.zip',
  fileName: 'export.zip',
  format: 'zip',
  formatVersion: 1,
  appVersion: '0.1.0-dev',
  exportedAt: '2026-12-25T10:00:00Z',
  project: { name: 'Proyek Impor', description: 'desc' },
  sections: ['requirements', 'uiux'],
  counts: { requirements: 3, uiux: 5 },
  warnings: ['knowledge_index tidak diimpor langsung.'],
  conflicts: [],
  importable: true,
}

async function mountPanel() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const wrapper = mount(ImportExportPanel, { global: { plugins: [pinia] } })
  await flushPromises()
  return { wrapper }
}

describe('ImportExportPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.mocked(ProjectsList).mockReset().mockResolvedValue([project] as never)
    vi.mocked(GetSetting).mockReset().mockResolvedValue('p1')
    vi.mocked(ExportProject).mockReset().mockResolvedValue('C:\\out\\myflow-proyek.json')
    vi.mocked(ImportProjectPreview).mockReset().mockResolvedValue(preview as never)
    vi.mocked(ImportProject).mockReset().mockResolvedValue({
      projectId: 'p-new',
      projectName: 'Proyek Impor',
      status: 'active',
      sections: ['requirements', 'uiux'],
      counts: { requirements: 3, uiux: 5 },
      warnings: preview.warnings,
      reindexed: true,
    } as never)
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  it('menampilkan proyek aktif, pilihan bagian, dan format', async () => {
    const { wrapper } = await mountPanel()
    expect(wrapper.get('[data-export-project-name]').text()).toBe('Proyek Satu')
    const boxes = wrapper.findAll('[data-export-section]')
    expect(boxes).toHaveLength(8)
    expect((wrapper.find('[data-export-section="entire"]').element as HTMLInputElement).checked).toBe(true)
    const select = wrapper.find('[data-export-format]')
    expect(select.findAll('option')).toHaveLength(7)
  })

  it('menampilkan pesan tanpa proyek aktif', async () => {
    vi.mocked(ProjectsList).mockResolvedValue([])
    vi.mocked(GetSetting).mockResolvedValue('')
    const { wrapper } = await mountPanel()
    expect(wrapper.find('[data-io-no-project]').exists()).toBe(true)
    expect(wrapper.text()).toContain(id.settings.io.noProjectTitle)
    expect(wrapper.find('[data-action="export-run"]').exists()).toBe(false)
  })

  it('export mengirim bagian terpilih + format dan menampilkan path hasil', async () => {
    const { wrapper } = await mountPanel()
    await wrapper.find('[data-export-section="requirements"]').setValue(true)
    expect((wrapper.find('[data-export-section="entire"]').element as HTMLInputElement).checked).toBe(false)
    await wrapper.find('[data-export-section="backend"]').setValue(true)
    await wrapper.find('[data-export-format]').setValue('html')
    await wrapper.find('[data-action="export-run"]').trigger('click')
    await flushPromises()
    expect(ExportProject).toHaveBeenCalledWith('p1', ['requirements', 'backend'], 'html')
    expect(wrapper.get('[data-export-success]').text()).toContain('C:\\out\\myflow-proyek.json')
  })

  it('export tanpa bagian menampilkan error tanpa memanggil binding', async () => {
    const { wrapper } = await mountPanel()
    await wrapper.find('[data-export-section="entire"]').setValue(false)
    await wrapper.find('[data-action="export-run"]').trigger('click')
    await flushPromises()
    expect(ExportProject).not.toHaveBeenCalled()
    expect(wrapper.get('[data-export-error]').text()).toBe(id.settings.io.exportNoSections)
  })

  it('export dibatalkan saat dialog ditutup', async () => {
    const { wrapper } = await mountPanel()
    vi.mocked(ExportProject).mockResolvedValue('')
    await wrapper.find('[data-action="export-run"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-export-canceled]').exists()).toBe(true)
    expect(wrapper.find('[data-export-success]').exists()).toBe(false)
  })

  it('import: preview, konfirmasi, hasil, dan refresh daftar proyek', async () => {
    const { wrapper } = await mountPanel()
    await wrapper.find('[data-action="import-pick"]').trigger('click')
    await flushPromises()
    expect(ImportProjectPreview).toHaveBeenCalledWith('')
    const card = wrapper.get('[data-import-preview]')
    expect(card.get('[data-import-project-name]').text()).toBe('Proyek Impor')
    expect(card.get('[data-import-file]').text()).toBe('export.zip')
    expect(card.text()).toContain('requirements (3)')
    expect(card.find('[data-import-warnings]').text()).toContain('knowledge_index')

    const openBtn = card.get('[data-action="import-open"]')
    expect(openBtn.attributes('disabled')).toBeUndefined()
    await openBtn.trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain(id.settings.io.importConfirmTitle)
    expect(dialog.text()).toContain('Proyek Impor')

    vi.mocked(ProjectsList).mockResolvedValue([project, { id: 'p-new', name: 'Proyek Impor', status: 'active' }] as never)
    await dialog.find('[data-action="import-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(ImportProject).toHaveBeenCalledWith('C:\\in\\export.zip')
    const resultDialog = wrapper.get('[role="dialog"]')
    expect(resultDialog.text()).toContain(id.settings.io.importSuccessTitle)
    const result = resultDialog.get('[data-import-result]')
    expect(result.text()).toContain(id.settings.io.importReindexed)
    expect(result.text()).toContain('requirements (3)')
    expect(vi.mocked(ProjectsList).mock.calls.length).toBeGreaterThanOrEqual(2)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
  })

  it('konflik memblokir tombol import dan ditampilkan', async () => {
    vi.mocked(ImportProjectPreview).mockResolvedValue({
      ...preview,
      importable: false,
      conflicts: [
        { entity: 'node_key', value: 'btn-save', reason: 'nilai ganda dalam file import' },
        { entity: 'route', value: '/sama', reason: 'nilai ganda dalam file import' },
      ],
    } as never)
    const { wrapper } = await mountPanel()
    await wrapper.find('[data-action="import-pick"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-import-conflicts]').exists()).toBe(true)
    expect(wrapper.findAll('[data-import-conflict-row]')).toHaveLength(2)
    expect(wrapper.get('[data-import-conflicts]').text()).toContain('btn-save')
    expect(wrapper.get('[data-action="import-open"]').attributes('disabled')).toBeDefined()
  })

  it('menampilkan error preview dan error import', async () => {
    const { wrapper } = await mountPanel()
    vi.mocked(ImportProjectPreview).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-EXP-VERSION', message: 'format_version 99 tidak didukung' }),
    )
    await wrapper.find('[data-action="import-pick"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-import-preview-error]').text()).toContain('format_version 99')

    vi.mocked(ImportProjectPreview).mockResolvedValue(preview as never)
    await wrapper.find('[data-action="import-pick"]').trigger('click')
    await flushPromises()
    vi.mocked(ImportProject).mockRejectedValue(
      JSON.stringify({ code: 'MF-EXP-CONFLICT', message: 'konflik keunikan' }),
    )
    await wrapper.find('[data-action="import-open"]').trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    await dialog.find('[data-action="import-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(dialog.get('[data-import-error]').text()).toContain('konflik keunikan')
    expect(wrapper.find('[data-import-result]').exists()).toBe(false)
  })
})
