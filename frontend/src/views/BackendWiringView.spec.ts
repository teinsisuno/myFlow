import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  ApiEndpointsList,
  BackendBindingGet,
  BackendBindingsList,
  DatabaseSchemaList,
  DebugErrorResolve,
  DebugErrorSave,
  DebugErrorsList,
  EndpointMockOutcome,
  EndpointTest,
  ProjectAllowlistGet,
  ProjectAllowlistUpdate,
  ProjectsList,
  UiPageGet,
  UiPagePreviewHtml,
  UiPagesList,
  ValidationRulesList,
} from '../../wailsjs/go/main/App'
import type { debugx, projects, uiux } from '../../wailsjs/go/models'
import BackendWiringView from './BackendWiringView.vue'
import { useProjectStore } from '../stores/project'
import { setI18nLocale } from '../i18n'
import { t as id } from '../i18n/id'

vi.mock('../../wailsjs/go/main/App', () => ({
  ApiEndpointsCreate: vi.fn(),
  ApiEndpointsList: vi.fn(),
  ApiEndpointsUnlock: vi.fn(),
  ApiEndpointsUpdate: vi.fn(),
  BackendBindingGet: vi.fn(),
  BackendBindingsCreate: vi.fn(),
  BackendBindingsDelete: vi.fn(),
  BackendBindingsList: vi.fn(),
  BackendBindingsUnlock: vi.fn(),
  BackendBindingsUpdate: vi.fn(),
  DatabaseSchemaList: vi.fn(),
  DatabaseSchemaSave: vi.fn(),
  DebugErrorResolve: vi.fn(),
  DebugErrorSave: vi.fn(),
  DebugErrorsList: vi.fn(),
  EndpointMockOutcome: vi.fn(),
  EndpointTest: vi.fn(),
  GetSetting: vi.fn(),
  ProjectAllowlistGet: vi.fn(),
  ProjectAllowlistUpdate: vi.fn(),
  ProjectArchive: vi.fn(),
  ProjectCreate: vi.fn(),
  ProjectDelete: vi.fn(),
  ProjectDuplicate: vi.fn(),
  ProjectPurge: vi.fn(),
  ProjectRestore: vi.fn(),
  ProjectTemplateDelete: vi.fn(),
  ProjectTemplateSave: vi.fn(),
  ProjectUpdate: vi.fn(),
  ProjectsList: vi.fn(),
  ProjectsTemplates: vi.fn(),
  SetSetting: vi.fn(),
  UiPageGet: vi.fn(),
  UiPagePreviewHtml: vi.fn(),
  UiPagesList: vi.fn(),
  ValidationRulesDelete: vi.fn(),
  ValidationRulesList: vi.fn(),
  ValidationRulesSave: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedProjectsList = vi.mocked(ProjectsList)
const mockedPagesList = vi.mocked(UiPagesList)
const mockedPageGet = vi.mocked(UiPageGet)
const mockedPreview = vi.mocked(UiPagePreviewHtml)
const mockedDebugList = vi.mocked(DebugErrorsList)
const mockedDebugSave = vi.mocked(DebugErrorSave)
const mockedAllowGet = vi.mocked(ProjectAllowlistGet)
const mockedAllowUpdate = vi.mocked(ProjectAllowlistUpdate)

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

function makePage(over: Partial<Record<string, unknown>> = {}): uiux.Page {
  return {
    id: 'pg1',
    projectId: 'p1',
    name: 'Produk',
    route: '/produk',
    description: '',
    layoutJson: '{}',
    responsiveRulesJson: '{}',
    uxFlow: [],
    html: '<main data-myflow-id="produk-main-01"><button data-myflow-id="produk-btn-simpan-01">Simpan</button></main>',
    version: 1,
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as uiux.Page
}

function makeNode(over: Partial<Record<string, unknown>> = {}): uiux.Node {
  return {
    id: 'n1',
    projectId: 'p1',
    pageId: 'pg1',
    nodeKey: 'produk-main-01',
    tag: 'main',
    label: '',
    parentId: '',
    parentKey: '',
    classes: '',
    tailwindClasses: '',
    positionJson: '{}',
    specJson: '{}',
    createdAt: '',
    updatedAt: '',
    lastChangedVersion: 1,
    ...over,
  } as unknown as uiux.Node
}

function makeDetail(page: uiux.Page): uiux.PageDetail {
  const nodes =
    page.id === 'pg1'
      ? [
          makeNode(),
          makeNode({ id: 'n2', nodeKey: 'produk-btn-simpan-01', tag: 'button', label: 'Simpan', parentId: 'n1', parentKey: 'produk-main-01' }),
        ]
      : [makeNode({ id: 'n3', pageId: 'pg2', nodeKey: 'keranjang-main-01', tag: 'main' })]
  return { page, nodes, states: [], interactions: [] } as unknown as uiux.PageDetail
}

function previewFor(mode: string): string {
  if (mode === 'debug') {
    return '<!doctype html><html><head><style>:root{}</style><!--myflow-canvas-runtime--></head><body><button data-myflow-id="produk-btn-simpan-01">Simpan</button></body></html>'
  }
  return '<!doctype html><html><body><button data-myflow-id="produk-btn-simpan-01">Simpan</button></body></html>'
}

function dispatchFromFrame(
  frameWindow: Window,
  type: 'inspect' | 'runtime-error',
  payload: Record<string, unknown>,
) {
  const event = new MessageEvent('message', {
    data: { source: 'myflow-canvas', type, payload },
    origin: 'null',
  })
  Object.defineProperty(event, 'source', { value: frameWindow })
  window.dispatchEvent(event)
}

async function settle() {
  await flushPromises()
  await flushPromises()
  await flushPromises()
}

async function setup(projectList: projects.Project[], pages?: uiux.Page[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedProjectsList.mockResolvedValueOnce(projectList)
  const pageList = pages ?? [makePage(), makePage({ id: 'pg2', name: 'Keranjang', route: '/keranjang' })]
  mockedPagesList.mockResolvedValue(pageList)
  mockedPageGet.mockImplementation(async (_pid, pageId) => {
    const p = pageList.find((x) => x.id === pageId)
    if (!p) throw JSON.stringify({ code: 'MF-DB-404', message: 'Halaman tidak ditemukan.' })
    return makeDetail(p)
  })
  mockedPreview.mockImplementation(async (_pid, _pageId, mode) => previewFor(mode))
  const store = useProjectStore()
  await store.loadProjects()
  const wrapper = mount(BackendWiringView, { global: { plugins: [pinia] }, attachTo: document.body })
  await settle()
  return { wrapper, store }
}

describe('BackendWiringView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.clearAllMocks()
    mockedProjectsList.mockReset().mockResolvedValue([])
    mockedPagesList.mockReset().mockResolvedValue([])
    mockedPageGet.mockReset().mockResolvedValue({} as never)
    mockedPreview.mockReset().mockResolvedValue('')
    mockedDebugList.mockReset().mockResolvedValue([])
    mockedDebugSave.mockReset()
    vi.mocked(DebugErrorResolve).mockReset()
    mockedAllowGet.mockReset().mockResolvedValue(['http://localhost', 'http://127.0.0.1'])
    mockedAllowUpdate.mockReset().mockResolvedValue([])
    vi.mocked(ApiEndpointsList).mockReset().mockResolvedValue([])
    vi.mocked(DatabaseSchemaList).mockReset().mockResolvedValue([])
    vi.mocked(BackendBindingsList).mockReset().mockResolvedValue([])
    vi.mocked(BackendBindingGet).mockReset().mockResolvedValue({} as never)
    vi.mocked(ValidationRulesList).mockReset().mockResolvedValue([])
    vi.mocked(EndpointTest).mockReset()
    vi.mocked(EndpointMockOutcome).mockReset()
  })

  it('memuat halaman, daftar node semua halaman, dan kanvas mode INSPECT', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    expect(mockedPagesList).toHaveBeenCalledWith('p1')
    expect(mockedPreview).toHaveBeenCalledWith('p1', 'pg1', 'inspect')
    const list = wrapper.find('[data-node-list]')
    expect(list.find('[data-node-key="produk-btn-simpan-01"]').exists()).toBe(true)
    expect(list.find('[data-node-key="keranjang-main-01"]').exists()).toBe(true)
    expect(wrapper.find('iframe[data-sandbox-frame]').attributes('srcdoc')).toBe(previewFor('inspect'))
    expect(wrapper.find('[data-mode="inspect"]').attributes('aria-pressed')).toBe('true')
    const select = wrapper.find('#bw-page-select')
    expect(select.findAll('option').map((o) => o.attributes('value'))).toEqual(['pg1', 'pg2'])
  })

  it('klik node di kanvas INSPECT & dari daftar node membuka SpecDrawer untuk node yang benar', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    const iframe = wrapper.find('iframe').element as HTMLIFrameElement
    dispatchFromFrame(iframe.contentWindow!, 'inspect', {
      id: 'produk-btn-simpan-01',
      tag: 'button',
      classes: '',
      tailwind: '',
      tokens: '',
      x: 4,
      y: 8,
    })
    await settle()
    const drawer = wrapper.find('[data-spec-drawer]')
    expect(drawer.exists()).toBe(true)
    expect(drawer.find('[data-spec-node-key]').text()).toBe('produk-btn-simpan-01')

    // Tutup lalu pilih node dari halaman lain lewat daftar node → pindah halaman & drawer node itu.
    await drawer.find('[data-action="close-spec-drawer"]').trigger('click')
    await settle()
    expect(wrapper.find('[data-spec-drawer]').exists()).toBe(false)
    await wrapper.find('[data-node-key="keranjang-main-01"]').trigger('click')
    await settle()
    await settle()
    expect(mockedPreview).toHaveBeenLastCalledWith('p1', 'pg2', 'inspect')
    const drawer2 = wrapper.find('[data-spec-drawer]')
    expect(drawer2.find('[data-spec-node-key]').text()).toBe('keranjang-main-01')
  })

  it('mode DEBUG memuat runtime, menangkap runtime-error, dan menampilkan overlay debug', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    await wrapper.find('[data-mode="debug"]').trigger('click')
    await settle()
    expect(mockedPreview).toHaveBeenLastCalledWith('p1', 'pg1', 'debug')
    const srcdoc = wrapper.find('iframe').attributes('srcdoc') ?? ''
    expect(srcdoc).not.toContain('<!--myflow-canvas-runtime-->')
    expect(srcdoc).toContain('runtime-error')
    expect(wrapper.find('[data-debug-overlay]').exists()).toBe(true)

    const frameWindow = (wrapper.find('iframe').element as HTMLIFrameElement).contentWindow!
    mockedDebugSave.mockResolvedValueOnce({
      id: 'dbg1',
      projectId: 'p1',
      pageId: 'pg1',
      nodeKey: 'produk-btn-simpan-01',
      message: 'TypeError: boom',
      severity: 'error',
      source: 'canvas',
      resolutionStatus: 'open',
      occurrences: 1,
      metaJson: '{}',
      stackTrace: 'at onclick',
      createdAt: '',
      updatedAt: '',
      resolvedAt: '',
      taskId: '',
    } as unknown as debugx.DebugLog)
    dispatchFromFrame(frameWindow, 'runtime-error', {
      message: 'TypeError: boom',
      stack: 'at onclick',
      level: 'error',
      node_key: 'produk-btn-simpan-01',
      timestamp: '2026-12-25T00:00:00Z',
    })
    await settle()
    expect(mockedDebugSave).toHaveBeenCalledWith(
      'p1',
      expect.objectContaining({ pageId: 'pg1', nodeKey: 'produk-btn-simpan-01', source: 'canvas', message: 'TypeError: boom' }),
    )
    expect(wrapper.find('[data-debug-overlay]').text()).toContain('TypeError: boom')
  })

  it('mengelola allowlist endpoint tester lewat modal dengan peringatan', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    await wrapper.find('[data-action="open-allowlist"]').trigger('click')
    await settle()
    expect(mockedAllowGet).toHaveBeenCalledWith('p1')
    expect(wrapper.find('[data-allowlist-warning]').text()).toContain('Peringatan')
    const input = wrapper.find('#allowlist-input')
    expect((input.element as HTMLTextAreaElement).value).toBe('http://localhost\nhttp://127.0.0.1')

    await input.setValue('http://localhost\nhttp://127.0.0.1\nhttp://127.0.0.1:8080')
    mockedAllowUpdate.mockResolvedValueOnce(['http://localhost', 'http://127.0.0.1', 'http://127.0.0.1:8080'])
    await wrapper.find('[data-action="save-allowlist"]').trigger('click')
    await settle()
    expect(mockedAllowUpdate).toHaveBeenCalledWith('p1', [
      'http://localhost',
      'http://127.0.0.1',
      'http://127.0.0.1:8080',
    ])
    expect(wrapper.find('[data-allowlist-status]').text()).toContain(id.backend.allowlist.saved)

    // Error dari backend ditampilkan.
    await input.setValue('ftp://localhost')
    mockedAllowUpdate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Entri allowlist #1 tidak valid.' }),
    )
    await wrapper.find('[data-action="save-allowlist"]').trigger('click')
    await settle()
    expect(wrapper.find('[data-allowlist-error]').text()).toContain('Entri allowlist #1 tidak valid.')
  })

  it('tanpa proyek aktif menampilkan empty state jujur tanpa memanggil binding backend', async () => {
    const { wrapper } = await setup([])
    expect(wrapper.text()).toContain(id.backend.noProjectTitle)
    expect(mockedPagesList).not.toHaveBeenCalled()
    expect(mockedAllowGet).not.toHaveBeenCalled()
  })
})
