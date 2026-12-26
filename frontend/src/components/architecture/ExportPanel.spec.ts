import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { ArchitectureExport, ArchitectureExportSave } from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import ExportPanel from './ExportPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  ArchitectureExport: vi.fn(),
  ArchitectureExportSave: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedExport = vi.mocked(ArchitectureExport)
const mockedExportSave = vi.mocked(ArchitectureExportSave)

function result(format: string): architecture.ExportResult {
  return {
    format,
    filename: format === 'json' ? 'arsitektur-toko.json' : 'arsitektur-toko.md',
    content: format === 'json' ? '{"project":{"name":"Toko"}}' : '# Arsitektur Proyek — Toko\n\n**LOCKED**',
  } as unknown as architecture.ExportResult
}

function mountPanel(extra: Record<string, unknown> = {}) {
  return mount(ExportPanel, { props: { projectId: 'p1', ...extra } })
}

describe('ExportPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedExport.mockReset().mockImplementation(async (_projectId: string, format: string) => result(format))
    mockedExportSave.mockReset().mockResolvedValue('C:/Users/tengku/arsitektur-toko.md')
  })

  it('Export Markdown memanggil ArchitectureExport dan menampilkan nama file + konten', async () => {
    const wrapper = mountPanel()
    await expect(wrapper.find('[data-export-output]').exists()).toBe(false)

    await wrapper.find('[data-export="markdown"]').trigger('click')
    await flushPromises()

    expect(mockedExport).toHaveBeenCalledWith('p1', 'markdown')
    expect(wrapper.text()).toContain('arsitektur-toko.md')
    const output = wrapper.find('[data-export-output]')
    expect(output.text()).toContain('# Arsitektur Proyek — Toko')
    expect(output.text()).toContain('LOCKED')
  })

  it('Export JSON mengganti hasil sebelumnya dan menampilkan JSON', async () => {
    const wrapper = mountPanel()
    await wrapper.find('[data-export="markdown"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-export="json"]').trigger('click')
    await flushPromises()

    expect(mockedExport).toHaveBeenLastCalledWith('p1', 'json')
    expect(wrapper.text()).toContain('arsitektur-toko.json')
    expect(wrapper.find('[data-export-output]').text()).toContain('"project"')
  })

  it('error export ditampilkan tanpa hasil palsu', async () => {
    mockedExport.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Format export harus markdown atau json.' }),
    )
    const wrapper = mountPanel()
    await wrapper.find('[data-export="markdown"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Format export harus markdown atau json.')
    expect(wrapper.find('[data-export-output]').exists()).toBe(false)
  })

  it('tombol Simpan Markdown memanggil ArchitectureExportSave dan menampilkan path', async () => {
    const wrapper = mountPanel()
    await wrapper.find('[data-export-save="markdown"]').trigger('click')
    await flushPromises()
    expect(mockedExportSave).toHaveBeenCalledWith('p1', 'markdown')
    expect(wrapper.find('[data-export-saved]').text()).toContain('C:/Users/tengku/arsitektur-toko.md')
  })

  it('batal menyimpan (path kosong) tidak menampilkan error', async () => {
    mockedExportSave.mockResolvedValueOnce('')
    const wrapper = mountPanel()
    await wrapper.find('[data-export-save="json"]').trigger('click')
    await flushPromises()
    expect(mockedExportSave).toHaveBeenCalledWith('p1', 'json')
    expect(wrapper.find('[data-export-saved]').exists()).toBe(false)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('tombol export nonaktif selama proses berjalan', async () => {
    let resolveExport!: (value: architecture.ExportResult) => void
    mockedExport.mockImplementationOnce(
      () =>
        new Promise<architecture.ExportResult>((resolve) => {
          resolveExport = resolve
        }),
    )
    const wrapper = mountPanel()
    await wrapper.find('[data-export="markdown"]').trigger('click')

    expect(wrapper.find('[data-export="markdown"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-export="json"]').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain(id.architecture.export.generating)

    resolveExport(result('markdown'))
    await flushPromises()
    expect(wrapper.find('[data-export="markdown"]').attributes('disabled')).toBeUndefined()
  })
})
