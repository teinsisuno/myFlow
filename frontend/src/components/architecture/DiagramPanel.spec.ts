import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  ArchitectureDiagramCreate,
  ArchitectureDiagramDelete,
  ArchitectureDiagramUpdate,
} from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import DiagramPanel from './DiagramPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  ArchitectureDiagramCreate: vi.fn(),
  ArchitectureDiagramUpdate: vi.fn(),
  ArchitectureDiagramDelete: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedCreate = vi.mocked(ArchitectureDiagramCreate)
const mockedUpdate = vi.mocked(ArchitectureDiagramUpdate)
const mockedDelete = vi.mocked(ArchitectureDiagramDelete)

function diag(diagId: string, over: Partial<Record<string, unknown>> = {}): architecture.Diagram {
  return {
    id: diagId,
    projectId: 'p1',
    title: `Diagram ${diagId}`,
    kind: 'mermaid',
    source: 'graph TD\n  A-->B',
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as architecture.Diagram
}

function mountPanel(items: architecture.Diagram[], extra: Record<string, unknown> = {}) {
  return mount(DiagramPanel, {
    props: { projectId: 'p1', items, loading: false, error: null, ...extra },
  })
}

describe('DiagramPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedCreate.mockReset().mockResolvedValue(diag('baru'))
    mockedUpdate.mockReset().mockResolvedValue(diag('dg1'))
    mockedDelete.mockReset().mockResolvedValue(undefined)
  })

  it('menampilkan daftar diagram dengan pratinjau teks source berlabel', async () => {
    const wrapper = mountPanel([
      diag('dg1', { title: 'Alur login', source: 'graph TD\n  A-->B' }),
      diag('dg2', { title: 'Skema data', kind: 'json', source: '{"nodes":[]}' }),
    ])
    await flushPromises()

    const row1 = wrapper.find('[data-diagram-id="dg1"]')
    expect(row1.text()).toContain('Alur login')
    expect(row1.text()).toContain(id.architecture.diagrams.kindMermaid)
    expect(row1.find('[data-diagram-source]').text()).toContain('graph TD')
    expect(row1.text()).toContain(id.architecture.diagrams.previewLabel)
    expect(row1.text()).toContain(id.architecture.diagrams.previewNote)

    const row2 = wrapper.find('[data-diagram-id="dg2"]')
    expect(row2.text()).toContain('Skema data')
    expect(row2.text()).toContain(id.architecture.diagrams.kindJson)
    expect(row2.find('[data-diagram-source]').text()).toContain('"nodes"')
  })

  it('form tambah memvalidasi judul dan source lalu memanggil ArchitectureDiagramCreate', async () => {
    const wrapper = mountPanel([])
    await flushPromises()
    await wrapper.find('[data-action="add"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.architecture.diagrams.createTitle)
    expect((dialog.find('#diagram-kind').element as HTMLSelectElement).value).toBe('mermaid')

    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.text()).toContain(id.architecture.diagrams.titleRequired)
    expect(mockedCreate).not.toHaveBeenCalled()

    await dialog.find('#diagram-title').setValue('  Skema data  ')
    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.text()).toContain(id.architecture.diagrams.sourceRequired)
    expect(mockedCreate).not.toHaveBeenCalled()

    await dialog.find('#diagram-kind').setValue('json')
    await dialog.find('#diagram-source').setValue('{"nodes":[]}')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      title: 'Skema data',
      kind: 'json',
      source: '{"nodes":[]}',
    })
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form ubah terisi data diagram lalu memanggil ArchitectureDiagramUpdate', async () => {
    const wrapper = mountPanel([diag('dg1', { title: 'Alur login', kind: 'mermaid', source: 'graph TD\n  A-->B' })])
    await flushPromises()
    await wrapper.find('[data-diagram-id="dg1"] [data-action="edit"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.architecture.diagrams.editTitle)
    expect((dialog.find('#diagram-title').element as HTMLInputElement).value).toBe('Alur login')
    expect((dialog.find('#diagram-source').element as HTMLTextAreaElement).value).toBe('graph TD\n  A-->B')

    await dialog.find('#diagram-title').setValue('Alur login v2')
    await dialog.find('#diagram-source').setValue('graph TD\n  A-->C')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 'dg1', {
      title: 'Alur login v2',
      kind: 'mermaid',
      source: 'graph TD\n  A-->C',
    })
    expect(mockedCreate).not.toHaveBeenCalled()
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('hapus dengan konfirmasi, empty state, dan error muat', async () => {
    const wrapper = mountPanel([diag('dg1')])
    await flushPromises()
    const row = wrapper.find('[data-diagram-id="dg1"]')
    await row.find('[data-action="delete"]').trigger('click')
    expect(row.text()).toContain(id.architecture.diagrams.deleteConfirm)
    await row.find('[data-action="confirm-delete"]').trigger('click')
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('p1', 'dg1')
    expect(wrapper.emitted('changed')).toHaveLength(1)

    const empty = mountPanel([])
    await flushPromises()
    expect(empty.text()).toContain(id.architecture.diagrams.empty)
    expect(empty.text()).toContain(id.architecture.diagrams.emptyHint)

    const failed = mountPanel([], { error: 'gagal memuat' })
    await flushPromises()
    expect(failed.text()).toContain('gagal memuat')
    await failed.findAll('button').find((b) => b.text() === id.common.retry)!.trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
