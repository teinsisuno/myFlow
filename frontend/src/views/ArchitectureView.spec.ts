import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  ArchitectureChatSend,
  ArchitectureDocumentApprove,
  ArchitectureDocumentMessagesList,
  ArchitectureDocumentRevise,
  ArchitectureDocumentsGet,
  ArchitectureExport,
  ArchitectureExportSave,
  ArchitectureMessagesList,
  ArchitectureReset,
  DecisionsList,
  DecisionsUnlock,
  ProjectsList,
} from '../../wailsjs/go/main/App'
import type { architecture, projects } from '../../wailsjs/go/models'
import ArchitectureView from './ArchitectureView.vue'
import { useProjectStore } from '../stores/project'
import { t as id } from '../i18n/id'
import { setI18nLocale } from '../i18n'

const routerPush = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRouter: () => ({ push: routerPush }) }))

vi.mock('../../wailsjs/go/main/App', () => ({
  AiFeaturesStatus: vi.fn().mockResolvedValue({ configured: false }),
  AiProposalsList: vi.fn().mockResolvedValue([]),
  ArchitectureChatSend: vi.fn(),
  ArchitectureDocumentApprove: vi.fn(),
  ArchitectureDocumentMessagesList: vi.fn(),
  ArchitectureDocumentRevise: vi.fn(),
  ArchitectureDocumentsGet: vi.fn(),
  ArchitectureExport: vi.fn(),
  ArchitectureExportSave: vi.fn(),
  ArchitectureMessagesList: vi.fn(),
  ArchitectureReset: vi.fn(),
  DecisionsList: vi.fn(),
  DecisionsUnlock: vi.fn(),
  GetSetting: vi.fn(),
  ProjectsList: vi.fn(),
  SetSetting: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedMessages = vi.mocked(ArchitectureMessagesList)
const mockedDocuments = vi.mocked(ArchitectureDocumentsGet)
const mockedDocMessages = vi.mocked(ArchitectureDocumentMessagesList)
const mockedLocked = vi.mocked(DecisionsList)
const mockedReset = vi.mocked(ArchitectureReset)
const mockedProjectsList = vi.mocked(ProjectsList)

function proj(projId: string, name: string): projects.Project {
  return {
    id: projId,
    userId: '',
    name,
    description: '',
    status: 'active',
    templateId: 't1',
    templateKey: 'blank',
    templateName: 'Blank Project',
    deletedAt: '',
    createdAt: '',
    updatedAt: '',
  } as unknown as projects.Project
}

function message(msgId: string, content: string, projectId = 'p1'): architecture.Message {
  return {
    id: msgId,
    projectId,
    sessionId: '',
    role: 'user',
    content,
    meta: {},
    createdAt: '2026-12-24T10:00:00Z',
  } as unknown as architecture.Message
}

function doc(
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

const decContent = {
  decisions: [{ key: 'sqlite', title: 'Pakai SQLite', description: 'Lokal', rationale: 'Ringan', alternatives: [] }],
}
const structContent = {
  summary: 'Struktur',
  entries: [{ path: 'internal/auth', type: 'folder', description: 'Auth' }],
  modules: [{ key: 'auth', name: 'Auth', folder: 'internal/auth', responsibility: 'Verifikasi', description: '', dependsOn: [] }],
}
const dbContent = { title: 'ERD', source: 'erDiagram\n  A ||--o{ B : has', notes: '' }

function docsDraft(): architecture.Document[] {
  return [
    doc('decisions', decContent),
    doc('structure', structContent),
    doc('db_diagram', dbContent),
  ]
}

function docsFinal(): architecture.Document[] {
  return [
    doc('decisions', decContent, { status: 'final', approvedAt: '2026-12-26T02:00:00Z' }),
    doc('structure', structContent, { status: 'final', approvedAt: '2026-12-26T02:00:00Z' }),
    doc('db_diagram', dbContent, { status: 'final', approvedAt: '2026-12-26T02:00:00Z' }),
  ]
}

async function setup(projectList: projects.Project[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedProjectsList.mockResolvedValueOnce(projectList)
  const store = useProjectStore()
  await store.loadProjects()
  const wrapper = mount(ArchitectureView, { global: { plugins: [pinia] } })
  await flushPromises()
  await flushPromises()
  return { wrapper, store }
}

describe('ArchitectureView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    routerPush.mockReset()
    mockedProjectsList.mockReset().mockResolvedValue([])
    mockedMessages.mockReset().mockResolvedValue([])
    mockedDocuments.mockReset().mockResolvedValue(docsDraft())
    mockedDocMessages.mockReset().mockResolvedValue([])
    mockedLocked.mockReset().mockResolvedValue([])
    mockedReset.mockReset().mockResolvedValue(undefined)
    vi.mocked(ArchitectureChatSend).mockReset()
    vi.mocked(ArchitectureDocumentApprove).mockReset()
    vi.mocked(ArchitectureDocumentRevise).mockReset()
    vi.mocked(ArchitectureExport).mockReset()
    vi.mocked(ArchitectureExportSave).mockReset()
    vi.mocked(DecisionsUnlock).mockReset()
  })

  afterEach(() => {
    setI18nLocale('id')
  })

  it('tanpa proyek aktif menampilkan empty state jujur tanpa memanggil binding arsitektur', async () => {
    const { wrapper } = await setup([])

    expect(wrapper.text()).toContain(id.architecture.noProjectTitle)
    expect(wrapper.text()).toContain(id.architecture.noProjectBody)
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(0)
    expect(mockedMessages).not.toHaveBeenCalled()
    expect(mockedDocuments).not.toHaveBeenCalled()
    expect(mockedLocked).not.toHaveBeenCalled()
  })

  it('memuat chat & dokumen proyek aktif lalu berpindah tab kanan', async () => {
    mockedMessages.mockResolvedValue([message('m1', 'Gunakan **PostgreSQL**')])
    mockedLocked.mockResolvedValue([
      {
        id: 'd1',
        projectId: 'p1',
        decisionCode: 'ADR-001',
        title: 'Terkunci',
        description: '',
        rationale: '',
        alternatives: [],
        status: 'locked',
        version: 1,
        createdAt: '',
        updatedAt: '',
        approvedAt: '',
        lockedAt: '',
      } as unknown as architecture.Decision,
    ])
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    expect(mockedMessages).toHaveBeenCalledWith('p1', '')
    expect(mockedDocuments).toHaveBeenCalledWith('p1')
    expect(mockedLocked).toHaveBeenCalledWith('p1', 'locked')
    expect(mockedDocMessages).toHaveBeenCalledWith('p1', 'decisions')

    // Kiri: chat dengan pesan tersanitasi; tombol lama tidak ada.
    expect(wrapper.find('[data-message-id="m1"]').html()).toContain('<strong>PostgreSQL</strong>')
    expect(wrapper.find('#arch-chat-input').exists()).toBe(true)
    expect(wrapper.find('[data-action="decision-from-message"]').exists()).toBe(false)

    // Kanan: 4 tab dokumen + export; default Keputusan.
    const rightTabs = wrapper.findAll('[role="tab"]')
    expect(rightTabs.map((t) => t.attributes('data-right-tab'))).toEqual([
      'decisions',
      'structure',
      'db_diagram',
      'export',
    ])
    expect(wrapper.find('[data-right-tab="ai"]').exists()).toBe(false)
    expect(wrapper.find('[data-right-tab="decisions"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.text()).toContain('Pakai SQLite')
    expect(wrapper.find('[data-locked-banner]').text()).toContain('ADR-001')

    await wrapper.find('[data-right-tab="structure"]').trigger('click')
    await flushPromises()
    expect(mockedDocMessages).toHaveBeenCalledWith('p1', 'structure')
    expect(wrapper.text()).toContain('internal/auth')
    expect(wrapper.text()).toContain('Auth')

    await wrapper.find('[data-right-tab="db_diagram"]').trigger('click')
    await flushPromises()
    expect(mockedDocMessages).toHaveBeenCalledWith('p1', 'db_diagram')
    expect(wrapper.find('[data-doc-mermaid]').text()).toContain('erDiagram')

    await wrapper.find('[data-right-tab="export"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-export="markdown"]').exists()).toBe(true)
    expect(wrapper.find('[data-export="json"]').exists()).toBe(true)
    expect(wrapper.find('[data-export-save="markdown"]').exists()).toBe(true)
  })

  it('tombol Lanjut ke Desain Sistem nonaktif bila belum 3 final', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    const btn = wrapper.find('[data-action="continue-design-system"]')
    expect(btn.attributes('disabled')).toBeDefined()
    expect(btn.text()).toContain('0/3')
    expect(btn.text()).toContain(id.architecture.continue.button)
  })

  it('tombol Lanjut aktif saat 3 final lalu push design-system', async () => {
    mockedDocuments.mockResolvedValue(docsFinal())
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    const btn = wrapper.find('[data-action="continue-design-system"]')
    expect(btn.attributes('disabled')).toBeUndefined()
    expect(btn.text()).toContain('3/3')
    await btn.trigger('click')
    expect(routerPush).toHaveBeenCalledWith({ name: 'design-system' })
  })

  it('reset meminta konfirmasi; batal tidak memanggil backend, konfirmasi memanggil dan memuat ulang', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    await wrapper.find('[data-action="reset-architecture"]').trigger('click')
    expect(wrapper.find('[role="dialog"]').text()).toContain(id.architecture.reset.title)
    await wrapper.find('[data-action="cancel-reset"]').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(mockedReset).not.toHaveBeenCalled()

    const docsCallsBefore = mockedDocuments.mock.calls.length
    await wrapper.find('[data-action="reset-architecture"]').trigger('click')
    await wrapper.find('[data-action="confirm-reset"]').trigger('click')
    await flushPromises()
    expect(mockedReset).toHaveBeenCalledWith('p1')
    expect(mockedDocuments.mock.calls.length).toBeGreaterThan(docsCallsBefore)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('error reset ditampilkan di modal tanpa menutupnya', async () => {
    mockedReset.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Masih ada task AI berjalan.' }),
    )
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    await wrapper.find('[data-action="reset-architecture"]').trigger('click')
    await wrapper.find('[data-action="confirm-reset"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    expect(wrapper.find('[role="dialog"]').text()).toContain('Masih ada task AI berjalan.')
  })

  it('error memuat daftar ditampilkan dan Coba lagi memuat ulang', async () => {
    mockedDocuments
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'database sibuk' }))
      .mockResolvedValueOnce(docsDraft())
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    expect(wrapper.text()).toContain(id.architecture.loadError)
    expect(wrapper.text()).toContain('database sibuk')

    const retry = wrapper.findAll('button').filter((b) => b.text() === id.common.retry)
    expect(retry.length).toBeGreaterThan(0)
    await retry[0].trigger('click')
    await flushPromises()

    expect(mockedDocuments).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Pakai SQLite')
  })

  it('mengganti proyek aktif memuat ulang chat dan dokumen proyek baru', async () => {
    mockedMessages.mockImplementation(async (projectId: string) =>
      projectId === 'p1' ? [message('m1', 'Pesan Alpha', 'p1')] : [message('m2', 'Pesan Beta', 'p2')],
    )
    mockedDocuments.mockImplementation(async (projectId: string) =>
      projectId === 'p1'
        ? docsDraft()
        : [doc('decisions', { decisions: [{ key: 'beta', title: 'Keputusan Beta', description: '', rationale: '', alternatives: [] }] }), doc('structure', structContent), doc('db_diagram', dbContent)],
    )
    const { wrapper, store } = await setup([proj('p1', 'Alpha'), proj('p2', 'Beta')])

    expect(wrapper.text()).toContain('Pesan Alpha')
    expect(wrapper.text()).toContain('Pakai SQLite')

    await store.setActiveProject('p2')
    await flushPromises()
    await flushPromises()

    expect(mockedMessages).toHaveBeenLastCalledWith('p2', '')
    expect(mockedDocuments).toHaveBeenLastCalledWith('p2')
    expect(wrapper.text()).toContain('Pesan Beta')
    expect(wrapper.text()).toContain('Keputusan Beta')
    expect(wrapper.text()).not.toContain('Pesan Alpha')
    expect(wrapper.text()).not.toContain('Pakai SQLite')
  })
})
