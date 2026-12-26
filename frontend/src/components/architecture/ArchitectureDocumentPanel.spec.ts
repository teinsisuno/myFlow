import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  ArchitectureDocumentApprove,
  ArchitectureDocumentRevise,
  DecisionsUnlock,
} from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import ArchitectureDocumentPanel from './ArchitectureDocumentPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  ArchitectureDocumentApprove: vi.fn(),
  ArchitectureDocumentRevise: vi.fn(),
  DecisionsUnlock: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedApprove = vi.mocked(ArchitectureDocumentApprove)
const mockedRevise = vi.mocked(ArchitectureDocumentRevise)
const mockedUnlock = vi.mocked(DecisionsUnlock)

function makeDoc(
  tab: string,
  content: unknown,
  over: Partial<Record<string, unknown>> = {},
): architecture.Document {
  return {
    id: 'doc-' + tab,
    projectId: 'p1',
    tab,
    version: 1,
    status: 'draft',
    content: content as unknown as number[],
    createdAt: '',
    updatedAt: '',
    approvedAt: '',
    ...over,
  } as unknown as architecture.Document
}

function makeDecision(idValue: string, title: string, code = 'ADR-001'): architecture.Decision {
  return {
    id: idValue,
    projectId: 'p1',
    decisionCode: code,
    title,
    description: '',
    rationale: '',
    alternatives: [],
    status: 'locked',
    version: 1,
    createdAt: '',
    updatedAt: '',
    approvedAt: '',
    lockedAt: '',
  } as unknown as architecture.Decision
}

function makeDocMessage(idValue: string, role: string, content: string): architecture.DocumentMessage {
  return {
    id: idValue,
    documentId: 'doc',
    role,
    content,
    meta: {},
    createdAt: '2026-12-26T01:00:00Z',
  } as unknown as architecture.DocumentMessage
}

const decisionsContent = {
  decisions: [
    { key: 'sqlite', title: 'Pakai SQLite', description: 'Database lokal', rationale: 'Ringan', alternatives: ['Postgres'] },
    { key: 'rest', title: 'Pakai REST', description: 'API JSON', rationale: 'Sederhana', alternatives: [] },
  ],
}

const structureContent = {
  summary: 'Struktur proyek',
  entries: [
    { path: 'internal/auth', type: 'folder', description: 'Modul auth' },
    { path: 'main.go', type: 'file', description: 'Entrypoint' },
  ],
  modules: [
    { key: 'auth', name: 'Auth', folder: 'internal/auth', responsibility: 'Verifikasi pengguna', description: '', dependsOn: ['Core'] },
    { key: 'core', name: 'Core', folder: 'internal', responsibility: 'Inti', description: '', dependsOn: [] },
  ],
}

const dbContent = {
  title: 'ERD',
  source: 'erDiagram\n  USER ||--o{ ORDER : places',
  notes: 'Relasi utama',
}

function mountPanel(doc: architecture.Document, extra: Record<string, unknown> = {}) {
  return mount(ArchitectureDocumentPanel, {
    props: {
      projectId: 'p1',
      doc,
      messages: [],
      lockedDecisions: [],
      loading: false,
      error: null,
      ...extra,
    },
  })
}

describe('ArchitectureDocumentPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedApprove.mockReset().mockImplementation(async () => makeDoc('decisions', decisionsContent, { status: 'final', version: 1 }))
    mockedRevise.mockReset().mockResolvedValue({
      document: makeDoc('decisions', decisionsContent),
      userMessage: makeDocMessage('u1', 'user', 'Tambah REST'),
      assistantMessage: makeDocMessage('a1', 'assistant', 'Ditambahkan'),
      taskId: 't1',
    } as unknown as architecture.RevisionResult)
    mockedUnlock.mockReset().mockResolvedValue(makeDecision('d1', 'Terkunci'))
  })

  afterEach(() => {
    setI18nLocale('id')
  })

  it('menampilkan dokumen keputusan draft dan tombol Setuju aktif', async () => {
    const wrapper = mountPanel(makeDoc('decisions', decisionsContent))
    await flushPromises()

    expect(wrapper.find('[data-doc-panel]').exists()).toBe(true)
    expect(wrapper.find('[data-doc-status]').attributes('data-doc-status')).toBe('draft')
    expect(wrapper.find('[data-doc-status]').text()).toContain('Draft v1')
    expect(wrapper.find('[data-doc-version]').text()).toBe('1')
    expect(wrapper.text()).toContain('Pakai SQLite')
    expect(wrapper.text()).toContain('Database lokal')
    expect(wrapper.text()).toContain('Postgres')

    const approve = wrapper.find('[data-action="approve-doc"]')
    expect(approve.attributes('disabled')).toBeUndefined()
    expect(approve.text()).toContain(id.architecture.doc.approve)
    await approve.trigger('click')
    await flushPromises()
    expect(mockedApprove).toHaveBeenCalledWith('p1', 'decisions')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('tombol Setuju nonaktif untuk dokumen kosong', async () => {
    const wrapper = mountPanel(makeDoc('decisions', { decisions: [] }))
    await flushPromises()
    expect(wrapper.find('[data-action="approve-doc"]').attributes('disabled')).toBeDefined()
  })

  it('dokumen final menampilkan Final v2 dan Setuju nonaktif', async () => {
    const wrapper = mountPanel(
      makeDoc('decisions', decisionsContent, { status: 'final', version: 2, approvedAt: '2026-12-26T02:00:00Z' }),
    )
    await flushPromises()
    expect(wrapper.find('[data-doc-status]').attributes('data-doc-status')).toBe('final')
    expect(wrapper.find('[data-doc-status]').text()).toContain('Final v2')
    expect(wrapper.find('[data-action="approve-doc"]').attributes('disabled')).toBeDefined()
  })

  it('mengirim chat revisi lewat ArchitectureDocumentRevise lalu emit changed', async () => {
    const wrapper = mountPanel(makeDoc('decisions', decisionsContent), {
      messages: [
        makeDocMessage('m1', 'user', 'Tambah REST'),
        makeDocMessage('m2', 'assistant', 'Ditambahkan REST'),
      ],
    })
    await flushPromises()
    expect(wrapper.findAll('[data-doc-message]')).toHaveLength(2)
    expect(wrapper.text()).toContain('Ditambahkan REST')

    await wrapper.find('[data-doc-revise-input]').setValue('  Tambah REST  ')
    await wrapper.find('[data-action="revise-doc"]').trigger('click')
    await flushPromises()
    expect(mockedRevise).toHaveBeenCalledWith('p1', 'decisions', 'Tambah REST')
    expect(wrapper.emitted('changed')).toHaveLength(1)
    expect((wrapper.find('[data-doc-revise-input]').element as HTMLTextAreaElement).value).toBe('')
  })

  it('menonaktifkan Setuju dan input revisi selama revisi AI berjalan', async () => {
    let resolveRevise!: (value: architecture.RevisionResult) => void
    mockedRevise.mockImplementationOnce(
      () =>
        new Promise<architecture.RevisionResult>((resolve) => {
          resolveRevise = resolve
        }),
    )
    const wrapper = mountPanel(makeDoc('decisions', decisionsContent))
    await flushPromises()
    await wrapper.find('[data-doc-revise-input]').setValue('Ubah')
    await wrapper.find('[data-action="revise-doc"]').trigger('click')
    expect(wrapper.find('[data-action="approve-doc"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-doc-revise-input]').attributes('disabled')).toBeDefined()
    resolveRevise({
      document: makeDoc('decisions', decisionsContent),
      userMessage: makeDocMessage('u1', 'user', 'Ubah'),
      assistantMessage: makeDocMessage('a1', 'assistant', 'Diubah'),
      taskId: 't1',
    } as unknown as architecture.RevisionResult)
    await flushPromises()
    expect(wrapper.find('[data-action="approve-doc"]').attributes('disabled')).toBeUndefined()
  })

  it('menampilkan error approve di role=alert', async () => {
    mockedApprove.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Keputusan ADR-001 terkunci.' }),
    )
    const wrapper = mountPanel(makeDoc('decisions', decisionsContent))
    await flushPromises()
    await wrapper.find('[data-action="approve-doc"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain('Keputusan ADR-001 terkunci.')
    expect(wrapper.emitted('changed')).toBeUndefined()
  })

  it('merender struktur folder dan modul beserta dependensi', async () => {
    const wrapper = mountPanel(makeDoc('structure', structureContent))
    await flushPromises()
    expect(wrapper.text()).toContain('internal/auth')
    expect(wrapper.text()).toContain('main.go')
    expect(wrapper.text()).toContain('Auth')
    expect(wrapper.text()).toContain('Verifikasi pengguna')
    expect(wrapper.text()).toContain('Core')
    expect(wrapper.find('[data-action="approve-doc"]').attributes('disabled')).toBeUndefined()
  })

  it('merender Diagram DB mermaid', async () => {
    const wrapper = mountPanel(makeDoc('db_diagram', dbContent))
    await flushPromises()
    expect(wrapper.find('[data-doc-mermaid]').text()).toContain('erDiagram')
    expect(wrapper.text()).toContain('Relasi utama')
  })

  it('menampilkan banner keputusan terkunci dan memanggil DecisionsUnlock', async () => {
    const wrapper = mountPanel(makeDoc('decisions', decisionsContent), {
      lockedDecisions: [makeDecision('d1', 'Terkunci', 'ADR-001')],
    })
    await flushPromises()
    const banner = wrapper.find('[data-locked-banner]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('ADR-001')
    const btn = banner.find('[data-action="unlock-decision"]')
    expect(btn.exists()).toBe(true)
    await btn.trigger('click')
    await flushPromises()
    expect(mockedUnlock).toHaveBeenCalledWith('p1', 'd1')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('menampilkan loading dan error muat dengan Coba lagi', async () => {
    const loading = mountPanel(makeDoc('decisions', decisionsContent), { loading: true })
    expect(loading.text()).toContain(id.architecture.loading)
    const failed = mountPanel(makeDoc('decisions', decisionsContent), { error: 'dokumen rusak' })
    expect(failed.find('[role="alert"]').text()).toContain('dokumen rusak')
    await failed.find('[data-action="retry-doc"]').trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
