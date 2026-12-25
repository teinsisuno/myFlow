import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  DebugErrorResolve,
  DebugErrorSave,
  DebugErrorsList,
  DesignTokensList,
  UiNodeRelations,
  UiPageGet,
  UiPagePreviewHtml,
  UiPageSave,
  UiPageVersionsList,
  UiPageVersionsRestore,
  UiPagesCreate,
  UiPagesList,
  UiPagesUpdate,
  ProjectsList,
} from '../../wailsjs/go/main/App'
import type { debugx, design, projects, uiux } from '../../wailsjs/go/models'
import UiUxView from './UiUxView.vue'
import { useProjectStore } from '../stores/project'
import { t as id } from '../i18n/id'
import { setI18nLocale } from '../i18n'

vi.mock('../../wailsjs/go/main/App', () => ({
  DebugErrorResolve: vi.fn(),
  DebugErrorSave: vi.fn(),
  DebugErrorsList: vi.fn(),
  DesignTokensList: vi.fn(),
  GetSetting: vi.fn(),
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
  UiNodeInteractionsCreate: vi.fn(),
  UiNodeInteractionsDelete: vi.fn(),
  UiNodeInteractionsList: vi.fn(),
  UiNodeInteractionsUpdate: vi.fn(),
  UiNodeRelations: vi.fn(),
  UiNodeStatesCreate: vi.fn(),
  UiNodeStatesDelete: vi.fn(),
  UiNodeStatesList: vi.fn(),
  UiNodeStatesUpdate: vi.fn(),
  UiPageGet: vi.fn(),
  UiPagePreviewHtml: vi.fn(),
  UiPageSave: vi.fn(),
  UiPageVersionsList: vi.fn(),
  UiPageVersionsRestore: vi.fn(),
  UiPagesCreate: vi.fn(),
  UiPagesDelete: vi.fn(),
  UiPagesList: vi.fn(),
  UiPagesUpdate: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedProjectsList = vi.mocked(ProjectsList)
const mockedTokens = vi.mocked(DesignTokensList)
const mockedDebugList = vi.mocked(DebugErrorsList)
const mockedDebugSave = vi.mocked(DebugErrorSave)
const mockedDebugResolve = vi.mocked(DebugErrorResolve)
const mockedPagesList = vi.mocked(UiPagesList)
const mockedPageGet = vi.mocked(UiPageGet)
const mockedPreview = vi.mocked(UiPagePreviewHtml)
const mockedVersionsList = vi.mocked(UiPageVersionsList)
const mockedSave = vi.mocked(UiPageSave)
const mockedRelations = vi.mocked(UiNodeRelations)
const mockedPagesCreate = vi.mocked(UiPagesCreate)
const mockedPagesUpdate = vi.mocked(UiPagesUpdate)
const mockedRestore = vi.mocked(UiPageVersionsRestore)

const HTML_ONE =
  '<main data-myflow-id="produk-main-01"><button data-myflow-id="produk-btn-01" class="btn color-primary">Simpan</button></main>'
const HTML_TWO = '<main data-myflow-id="keranjang-main-01"><p>Keranjang</p></main>'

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
    name: 'Daftar Produk',
    route: '/produk',
    description: '',
    layoutJson: '{}',
    responsiveRulesJson: '{}',
    uxFlow: [],
    html: HTML_ONE,
    version: 2,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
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
    positionJson: '{"index":0}',
    specJson: '{}',
    createdAt: '',
    updatedAt: '2026-01-02T00:00:00Z',
    lastChangedVersion: 2,
    ...over,
  } as unknown as uiux.Node
}

function makeDetail(page: uiux.Page): uiux.PageDetail {
  const nodes = page.id === 'pg1'
    ? [
        makeNode(),
        makeNode({
          id: 'n2',
          nodeKey: 'produk-btn-01',
          tag: 'button',
          label: 'Simpan',
          parentId: 'n1',
          parentKey: 'produk-main-01',
          classes: 'btn color-primary',
          tailwindClasses: 'px-4 py-2',
          positionJson: '{"index":1}',
        }),
      ]
    : [makeNode({ id: 'n3', pageId: page.id, nodeKey: 'keranjang-main-01', tag: 'main' })]
  const states = page.id === 'pg1'
    ? [
        {
          id: 'st1',
          projectId: 'p1',
          nodeId: 'n2',
          state: 'hover',
          specJson: '{"color":"#fff"}',
          createdAt: '',
          updatedAt: '',
        } as uiux.NodeState,
      ]
    : []
  const interactions = page.id === 'pg1'
    ? [
        {
          id: 'ix1',
          projectId: 'p1',
          nodeId: 'n2',
          event: 'click',
          effectType: 'navigate',
          target: '/sukses',
          specJson: '{}',
          createdAt: '',
          updatedAt: '',
        } as uiux.Interaction,
      ]
    : []
  return { page, nodes, states, interactions } as unknown as uiux.PageDetail
}

function makeToken(): design.Token {
  return {
    id: 'tok1',
    projectId: 'p1',
    category: 'color',
    tokenKey: 'color-primary',
    value: '#3b82f6',
    notes: '',
    createdAt: '',
    updatedAt: '',
  } as unknown as design.Token
}

function previewFor(mode: string): string {
  if (mode === 'debug') {
    return '<!doctype html><html><head><style>:root{}</style><!--myflow-canvas-runtime--></head><body><main data-myflow-id="produk-main-01">Preview debug</main></body></html>'
  }
  return `<!doctype html><html><body><main data-myflow-id="produk-main-01">Preview ${mode}</main></body></html>`
}

function makeDebugLog(over: Partial<Record<string, unknown>> = {}): debugx.DebugLog {
  return {
    id: 'dbg1',
    projectId: 'p1',
    pageId: 'pg1',
    nodeKey: 'produk-btn-01',
    taskId: '',
    severity: 'error',
    source: 'canvas',
    message: 'TypeError: boom',
    stackTrace: 'at onclick (about:srcdoc:3:1)',
    metaJson: '{"kind":"runtime"}',
    resolutionStatus: 'open',
    occurrences: 1,
    createdAt: '2026-12-25T00:00:00Z',
    updatedAt: '2026-12-25T00:00:00Z',
    resolvedAt: '',
    ...over,
  } as unknown as debugx.DebugLog
}

function dispatchFromFrame(
  frameWindow: Window,
  type: 'inspect' | 'navigate' | 'runtime-error',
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

interface SetupOptions {
  pages?: uiux.Page[]
  versions?: uiux.Version[]
}

async function setup(projectList: projects.Project[], opts: SetupOptions = {}) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedProjectsList.mockResolvedValueOnce(projectList)
  const pages = opts.pages ?? [makePage()]
  mockedPagesList.mockResolvedValue(pages)
  mockedPageGet.mockImplementation(async (_projectId, pageId) => {
    const page = pages.find((p) => p.id === pageId)
    if (!page) throw JSON.stringify({ code: 'MF-DB-404', message: 'Halaman tidak ditemukan.' })
    return makeDetail(page)
  })
  mockedPreview.mockImplementation(async (_projectId, _pageId, mode) => previewFor(mode))
  mockedVersionsList.mockResolvedValue(
    opts.versions ?? [
      { id: 'v2', projectId: 'p1', pageId: 'pg1', version: 2, html: HTML_ONE, nodes: [], note: 'Isi awal', author: 'user', createdAt: '2026-01-02T00:00:00Z' },
      { id: 'v1', projectId: 'p1', pageId: 'pg1', version: 1, html: '<main></main>', nodes: [], note: 'Halaman dibuat', author: 'user', createdAt: '2026-01-01T00:00:00Z' },
    ] as unknown as uiux.Version[],
  )

  const store = useProjectStore()
  await store.loadProjects()
  const wrapper = mount(UiUxView, { global: { plugins: [pinia] }, attachTo: document.body })
  await settle()
  return { wrapper, store }
}

function frameWindowOf(wrapper: ReturnType<typeof mount>): Window {
  const iframe = wrapper.find('iframe[data-sandbox-frame]').element as HTMLIFrameElement
  return iframe.contentWindow!
}

describe('UiUxView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.clearAllMocks()
    mockedProjectsList.mockReset().mockResolvedValue([])
    mockedTokens.mockReset().mockResolvedValue([makeToken()])
    mockedPagesList.mockReset().mockResolvedValue([])
    mockedPageGet.mockReset()
    mockedPreview.mockReset()
    mockedVersionsList.mockReset().mockResolvedValue([])
    mockedSave.mockReset()
    mockedRelations.mockReset().mockResolvedValue([])
    mockedPagesCreate.mockReset()
    mockedPagesUpdate.mockReset()
    mockedRestore.mockReset()
    mockedDebugList.mockReset().mockResolvedValue([])
    mockedDebugSave.mockReset()
    mockedDebugResolve.mockReset()
  })

  it('memuat halaman, detail node, dan preview ke iframe sandbox', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    expect(mockedPagesList).toHaveBeenCalledWith('p1')
    expect(mockedPageGet).toHaveBeenCalledWith('p1', 'pg1')
    expect(mockedPreview).toHaveBeenCalledWith('p1', 'pg1', 'preview')
    expect(mockedTokens).toHaveBeenCalledWith('p1')

    expect(wrapper.find('[data-page-id="pg1"]').exists()).toBe(true)
    expect(wrapper.find('[data-page-version]').text()).toContain('2')
    const iframe = wrapper.find('iframe[data-sandbox-frame]')
    expect(iframe.exists()).toBe(true)
    expect(iframe.attributes('sandbox')).toBe('allow-scripts')
    expect(iframe.attributes('srcdoc')).toBe(previewFor('preview'))
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe(HTML_ONE)
    expect(wrapper.find('[data-debug-placeholder]').exists()).toBe(false)
    expect(wrapper.find('[data-mode="debug"]').exists()).toBe(true)
    expect(wrapper.text()).toContain(id.uiux.inspector.previewHint)
  })

  it('toggle PREVIEW/INSPECT memuat ulang preview mode baru dan breakpoint mengubah lebar frame', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    await wrapper.find('[data-mode="inspect"]').trigger('click')
    await settle()
    expect(mockedPreview).toHaveBeenLastCalledWith('p1', 'pg1', 'inspect')
    expect(wrapper.find('iframe').attributes('srcdoc')).toBe(previewFor('inspect'))
    expect(wrapper.find('[data-mode="inspect"]').attributes('aria-pressed')).toBe('true')

    await wrapper.find('[data-mode="preview"]').trigger('click')
    await settle()
    expect(mockedPreview).toHaveBeenLastCalledWith('p1', 'pg1', 'preview')
    expect(wrapper.find('iframe').attributes('srcdoc')).toBe(previewFor('preview'))

    expect(wrapper.find('[data-frame-viewport]').attributes('data-frame-width')).toBe('1280')
    await wrapper.find('[data-breakpoint="tablet"]').trigger('click')
    expect(wrapper.find('[data-frame-viewport]').attributes('data-frame-width')).toBe('768')
    expect(wrapper.find('[data-frame-viewport]').attributes('style')).toContain('width: 768px')
    await wrapper.find('[data-breakpoint="mobile"]').trigger('click')
    expect(wrapper.find('[data-frame-viewport]').attributes('data-frame-width')).toBe('390')
    await wrapper.find('[data-breakpoint="desktop"]').trigger('click')
    expect(wrapper.find('[data-frame-viewport]').attributes('data-frame-width')).toBe('1280')
  })

  it('klik elemen di mode INSPECT mengirim node_key ke backend dan menampilkan Inspector lengkap', async () => {
    mockedRelations.mockResolvedValue([
      {
        id: 'rel1',
        relation: 'parent_child',
        fromNodeId: 'n1',
        fromNodeKey: 'produk-main-01',
        toNodeId: 'n2',
        toNodeKey: 'produk-btn-01',
        direction: 'in',
      },
    ] as unknown as uiux.NodeRelation[])
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    await wrapper.find('[data-mode="inspect"]').trigger('click')
    await settle()
    dispatchFromFrame(frameWindowOf(wrapper), 'inspect', {
      id: 'produk-btn-01',
      tag: 'button',
      classes: 'btn color-primary',
      tailwind: 'px-4 py-2',
      tokens: '',
      x: 12,
      y: 20,
    })
    await settle()

    expect(mockedRelations).toHaveBeenCalledWith('n2')
    const inspector = wrapper.find('[data-node-inspector]')
    expect(inspector.find('[data-inspector-field="nodeKey"]').text()).toContain('produk-btn-01')
    expect(inspector.find('[data-inspector-field="tag"]').text()).toContain('button')
    expect(inspector.find('[data-inspector-field="label"]').text()).toContain('Simpan')
    expect(inspector.find('[data-inspector-field="parent"]').text()).toContain('produk-main-01')
    expect(inspector.find('[data-inspector-field="children"]').text()).toContain('—')
    expect(inspector.find('[data-inspector-field="relations"]').text()).toContain('produk-main-01 → produk-btn-01')
    expect(inspector.find('[data-inspector-field="classes"]').text()).toContain('btn color-primary')
    expect(inspector.find('[data-inspector-field="tailwindClasses"]').text()).toContain('px-4 py-2')
    expect(inspector.find('[data-inspector-field="tokens"]').text()).toContain('color-primary: #3b82f6')
    expect(inspector.find('[data-inspector-field="states"]').text()).toContain('hover')
    expect(inspector.find('[data-inspector-field="interactions"]').text()).toContain('click → navigate')
    expect(inspector.find('[data-inspector-field="bindings"]').text()).toContain('Belum ada binding backend')
    expect(inspector.find('[data-inspector-field="lastVersion"]').text()).toContain('Versi 2')

    // Node yang tidak ada di registry ditampilkan sebagai peringatan, bukan crash.
    dispatchFromFrame(frameWindowOf(wrapper), 'inspect', { id: 'tidak-ada-01', tag: 'div', classes: '', tailwind: '', tokens: '', x: 1, y: 2 })
    await settle()
    expect(wrapper.find('[data-inspector-unknown]').text()).toContain('tidak-ada-01')
  })

  it('menampilkan error MF-VAL-NODE_ID_LOST lalu menghapus node secara eksplisit saat dikonfirmasi', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    const lostHtml = '<main data-myflow-id="produk-main-01"><p>baru</p></main>'
    const finalHtml = '<main data-myflow-id="produk-main-01"><p data-myflow-id="page-p-01">baru</p></main>'

    await wrapper.find('#ui-html-editor').setValue(lostHtml)
    expect(wrapper.find('[data-editor-dirty]').exists()).toBe(true)
    await wrapper.find('#ui-save-note').setValue('Hapus tombol')

    mockedSave.mockRejectedValueOnce(
      JSON.stringify({
        code: 'MF-VAL-NODE_ID_LOST',
        message: 'ID node hilang dari HTML tanpa izin penghapusan eksplisit.',
        details: { nodeKeys: ['produk-btn-01'] },
      }),
    )
    await wrapper.find('[data-action="apply-html"]').trigger('click')
    await settle()

    expect(mockedSave).toHaveBeenCalledWith('p1', 'pg1', lostHtml, 'Hapus tombol', [])
    expect(wrapper.find('[data-save-error]').text()).toContain('ID node hilang dari HTML')
    expect(wrapper.find('[data-lost-key]').text()).toBe('produk-btn-01')
    expect(wrapper.find('[data-action="allow-remove-keys"]').exists()).toBe(true)

    mockedSave.mockResolvedValueOnce({
      page: makePage({ version: 3, html: finalHtml }),
      version: 3,
      html: finalHtml,
      assignedKeys: ['page-p-01'],
    } as unknown as uiux.SaveResult)
    await wrapper.find('[data-action="allow-remove-keys"]').trigger('click')
    await settle()

    expect(mockedSave).toHaveBeenLastCalledWith('p1', 'pg1', lostHtml, 'Hapus tombol', ['produk-btn-01'])
    expect(wrapper.find('[data-save-status]').text()).toContain('versi 3')
    expect(wrapper.find('[data-assigned-key]').text()).toBe('page-p-01')
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe(finalHtml)
    expect(wrapper.find('[data-editor-dirty]').exists()).toBe(false)
    expect(wrapper.find('[data-page-version]').text()).toContain('3')
    expect(wrapper.find('[data-lost-keys]').exists()).toBe(false)
  })

  it('navigasi internal dari kanvas berpindah halaman sesuai route proyek atau menampilkan pemberitahuan', async () => {
    const page1 = makePage()
    const page2 = makePage({ id: 'pg2', name: 'Keranjang', route: '/keranjang', html: HTML_TWO, version: 1 })
    const { wrapper } = await setup([proj('p1', 'Toko Online')], { pages: [page1, page2] })
    const frameWindow = frameWindowOf(wrapper)

    dispatchFromFrame(frameWindow, 'navigate', { target: '#/keranjang' })
    await settle()
    expect(wrapper.find('[data-page-id="pg2"] [data-action="select-page"]').attributes('aria-current')).toBe('true')
    expect(mockedPageGet).toHaveBeenLastCalledWith('p1', 'pg2')
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe(HTML_TWO)

    dispatchFromFrame(frameWindowOf(wrapper), 'navigate', { target: '/tidak-ada' })
    await settle()
    expect(wrapper.find('[data-navigate-notice]').text()).toContain('/tidak-ada')
    expect(wrapper.find('[data-page-id="pg2"] [data-action="select-page"]').attributes('aria-current')).toBe('true')
  })

  it('perubahan HTML yang belum diterapkan meminta konfirmasi sebelum berpindah halaman', async () => {
    const page1 = makePage()
    const page2 = makePage({ id: 'pg2', name: 'Keranjang', route: '/keranjang', html: HTML_TWO, version: 1 })
    const { wrapper } = await setup([proj('p1', 'Toko Online')], { pages: [page1, page2] })

    await wrapper.find('#ui-html-editor').setValue('<main data-myflow-id="produk-main-01">draf</main>')
    await wrapper.find('[data-page-id="pg2"] [data-action="select-page"]').trigger('click')
    expect(wrapper.find('[data-action="discard-edits"]').exists()).toBe(true)
    expect(mockedPageGet).not.toHaveBeenCalledWith('p1', 'pg2')

    await wrapper.find('[data-action="keep-editing"]').trigger('click')
    expect(wrapper.find('[data-action="discard-edits"]').exists()).toBe(false)
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toContain('draf')

    await wrapper.find('[data-page-id="pg2"] [data-action="select-page"]').trigger('click')
    await wrapper.find('[data-action="discard-edits"]').trigger('click')
    await settle()
    expect(mockedPageGet).toHaveBeenLastCalledWith('p1', 'pg2')
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe(HTML_TWO)
  })

  it('membuat halaman baru lewat modal dan memilihnya sebagai halaman aktif', async () => {
    const page1 = makePage()
    const created = makePage({ id: 'pg3', name: 'Keranjang', route: '/keranjang', html: '<main></main>', version: 1 })
    const { wrapper } = await setup([proj('p1', 'Toko Online')], { pages: [page1, created] })
    // Detail untuk halaman baru dibuat sesuai halaman yang diminta.
    mockedPageGet.mockImplementation(async (_pid, pageId) => makeDetail(pageId === 'pg3' ? created : page1))

    await wrapper.find('[data-action="new-page"]').trigger('click')
    expect(wrapper.find('#page-name').exists()).toBe(true)
    await wrapper.find('[data-action="submit-page"]').trigger('submit')
    expect(wrapper.find('[data-page-form-error]').text()).toContain(id.uiux.pages.form.nameRequired)

    await wrapper.find('#page-name').setValue('Keranjang')
    await wrapper.find('#page-route').setValue('/keranjang')
    mockedPagesCreate.mockResolvedValueOnce(created)
    await wrapper.find('[data-page-form]').trigger('submit')
    await settle()

    expect(mockedPagesCreate).toHaveBeenCalledTimes(1)
    const [pid, input] = mockedPagesCreate.mock.calls[0]
    expect(pid).toBe('p1')
    expect(input).toMatchObject({
      name: 'Keranjang',
      route: '/keranjang',
      description: '',
      layoutJson: '{}',
      responsiveRulesJson: '{}',
      uxFlow: [],
    })
    expect(wrapper.find('[data-page-id="pg3"] [data-action="select-page"]').attributes('aria-current')).toBe('true')
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe('<main></main>')
  })

  it('memulihkan versi lama lewat tab Riwayat membuat versi baru tanpa menghapus riwayat', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    await wrapper.find('[data-action="toggle-history"]').trigger('click')
    expect(wrapper.find('[data-panel-content="versions"]').exists()).toBe(true)
    expect(wrapper.find('[data-version="2"]').exists()).toBe(true)

    const v1 = wrapper.find('[data-version="1"]')
    await v1.find('[data-action="view-version"]').trigger('click')
    expect(v1.find('[data-version-html]').text()).toBe('<main></main>')

    await v1.find('[data-action="restore-version"]').trigger('click')
    await wrapper.find('#restore-note').setValue('Kembali ke awal')
    const restoredHtml = '<main data-myflow-id="produk-main-01">pulih</main>'
    mockedRestore.mockResolvedValueOnce({
      page: makePage({ version: 3, html: restoredHtml }),
      version: 3,
      html: restoredHtml,
      assignedKeys: [],
    } as unknown as uiux.SaveResult)
    await wrapper.find('[data-action="confirm-restore"]').trigger('click')
    await settle()

    expect(mockedRestore).toHaveBeenCalledWith('p1', 'pg1', 1, 'Kembali ke awal')
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe(restoredHtml)
    expect(wrapper.find('[data-save-status]').text()).toContain('dipulihkan dari versi 1 sebagai versi 3')
    expect(wrapper.find('[data-page-version]').text()).toContain('3')
  })

  it('mode DEBUG memuat preview dengan runtime inline dan menangkap runtime-error → DebugErrorSave + highlight', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    await wrapper.find('[data-mode="debug"]').trigger('click')
    await settle()
    expect(mockedPreview).toHaveBeenLastCalledWith('p1', 'pg1', 'debug')
    const srcdoc = wrapper.find('iframe').attributes('srcdoc') ?? ''
    expect(srcdoc).not.toContain('<!--myflow-canvas-runtime-->')
    expect(srcdoc).toContain('runtime-error')
    expect(srcdoc).toContain('var SOURCE = \'myflow-canvas\';')
    expect(srcdoc.indexOf('var SOURCE')).toBeLessThan(srcdoc.indexOf('Preview debug'))

    const frameWindow = frameWindowOf(wrapper)
    const postSpy = vi.spyOn(frameWindow, 'postMessage')
    const saved = makeDebugLog()
    mockedDebugSave.mockResolvedValueOnce(saved)
    dispatchFromFrame(frameWindow, 'runtime-error', {
      message: 'TypeError: boom',
      stack: 'at onclick (about:srcdoc:3:1)',
      level: 'error',
      node_key: 'produk-btn-01',
      timestamp: '2026-12-25T00:00:00Z',
    })
    await settle()

    expect(mockedDebugSave).toHaveBeenCalledWith('p1', {
      pageId: 'pg1',
      nodeKey: 'produk-btn-01',
      severity: 'error',
      source: 'canvas',
      message: 'TypeError: boom',
      stackTrace: 'at onclick (about:srcdoc:3:1)',
      metaJson: JSON.stringify({
        timestamp: '2026-12-25T00:00:00Z',
        level: 'error',
        kind: 'runtime',
      }),
    })
    const overlay = wrapper.find('[data-debug-overlay]')
    expect(overlay.exists()).toBe(true)
    expect(overlay.find('[data-debug-error-id="dbg1"]').text()).toContain('TypeError: boom')
    expect(overlay.find('[data-debug-occurrence]').text()).toContain('×1')
    expect(overlay.find('[data-debug-node]').text()).toBe('produk-btn-01')
    expect(overlay.find('[data-debug-stack]').text()).toContain('at onclick')
    // Highlight node dikirim ke iframe untuk error terpilih.
    expect(postSpy).toHaveBeenCalledWith(
      {
        source: 'myflow-parent',
        type: 'highlight',
        node_keys: ['produk-btn-01'],
        payload: { node_keys: ['produk-btn-01'] },
      },
      '*',
    )

    // Kejadian berulang dari backend (id sama, occurrences naik) → counter bertambah.
    mockedDebugSave.mockResolvedValueOnce(makeDebugLog({ occurrences: 2 }))
    dispatchFromFrame(frameWindow, 'runtime-error', {
      message: 'TypeError: boom',
      stack: 'at onclick (about:srcdoc:3:1)',
      level: 'error',
      node_key: 'produk-btn-01',
      timestamp: '2026-12-25T00:00:01Z',
    })
    await settle()
    expect(wrapper.findAll('[data-debug-error-id="dbg1"]')).toHaveLength(1)
    expect(wrapper.find('[data-debug-occurrence]').text()).toContain('×2')
  })

  it('runtime-error diabaikan parent saat mode bukan DEBUG', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    dispatchFromFrame(frameWindowOf(wrapper), 'runtime-error', {
      message: 'Diabaikan',
      stack: '',
      level: 'error',
      node_key: null,
      timestamp: '',
    })
    await settle()
    expect(mockedDebugSave).not.toHaveBeenCalled()
    expect(wrapper.find('[data-debug-overlay]').exists()).toBe(false)
  })

  it('tab Error memuat Error History dengan filter & resolusi eksplisit', async () => {
    const openErr = makeDebugLog()
    const resolvedErr = makeDebugLog({
      id: 'dbg2',
      nodeKey: '',
      message: 'Sudah selesai',
      resolutionStatus: 'resolved',
      resolvedAt: '2026-12-25T01:00:00Z',
    })
    mockedDebugList.mockResolvedValue([openErr, resolvedErr] as unknown as debugx.DebugLog[])
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    await wrapper.find('[data-tab="errors"]').trigger('click')
    await settle()
    const panel = wrapper.find('[data-panel-content="errors"]')
    expect(panel.exists()).toBe(true)
    expect(mockedDebugList).toHaveBeenCalledWith('p1', {
      status: '',
      severity: '',
      pageId: '',
      nodeKey: '',
    })
    expect(panel.find('[data-debug-error-id="dbg1"]').exists()).toBe(true)
    expect(panel.find('[data-debug-error-id="dbg2"]').attributes('data-debug-error-status')).toBe('resolved')

    // Klik item menampilkan detail stack & metadata.
    await panel.find('[data-debug-error-id="dbg1"] [data-action="select-error"]').trigger('click')
    expect(panel.find('[data-debug-detail]').text()).toContain('at onclick')
    expect(panel.find('[data-debug-meta]').text()).toContain('"kind":"runtime"')
    expect(panel.find('[data-fix-placeholder]').text()).toContain('sesi 14')

    // Filter severity memanggil ulang DebugErrorsList dengan filter baru.
    await panel.find('#debug-filter-severity').setValue('warning')
    await settle()
    expect(mockedDebugList).toHaveBeenLastCalledWith('p1', expect.objectContaining({ severity: 'warning' }))

    // Resolusi eksplisit memanggil binding dan memperbarui daftar.
    mockedDebugList.mockResolvedValue([resolvedErr] as unknown as debugx.DebugLog[])
    mockedDebugResolve.mockResolvedValueOnce(
      makeDebugLog({ resolutionStatus: 'resolved', resolvedAt: '2026-12-25T02:00:00Z' }),
    )
    await wrapper.find('[data-action="resolve-error"]').trigger('click')
    await settle()
    expect(mockedDebugResolve).toHaveBeenCalledWith('p1', 'dbg1', 'resolved')
  })

  it('tanpa proyek aktif menampilkan empty state jujur tanpa memanggil binding UI/UX', async () => {
    const { wrapper } = await setup([])
    expect(wrapper.text()).toContain(id.uiux.noProjectTitle)
    expect(mockedPagesList).not.toHaveBeenCalled()
    expect(mockedPreview).not.toHaveBeenCalled()
  })

  it('toggle mode saat halaman baru masih dimuat tidak membatalkan pemuatan detail & menyimpan terkunci', async () => {
    const page1 = makePage()
    const page2 = makePage({ id: 'pg2', name: 'Keranjang', route: '/keranjang', html: HTML_TWO, version: 1 })
    const { wrapper } = await setup([proj('p1', 'Toko Online')], { pages: [page1, page2] })

    let resolveDetail: (v: uiux.PageDetail) => void = () => {}
    const pendingDetail = new Promise<uiux.PageDetail>((resolve) => {
      resolveDetail = resolve
    })
    mockedPageGet.mockImplementation((_pid, pageId) =>
      pageId === 'pg2' ? pendingDetail : Promise.resolve(makeDetail(page1)),
    )

    await wrapper.find('[data-page-id="pg2"] [data-action="select-page"]').trigger('click')
    await flushPromises()
    // Selama detail halaman baru belum siap, editor kosong & tombol simpan terkunci.
    expect(wrapper.find('[data-action="save-version"]').attributes('disabled')).toBeDefined()
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe('')
    await wrapper.find('[data-action="save-version"]').trigger('click')
    expect(mockedSave).not.toHaveBeenCalled()

    // Ganti mode ke INSPECT selagi detail masih dimuat.
    await wrapper.find('[data-mode="inspect"]').trigger('click')
    await flushPromises()
    resolveDetail(makeDetail(page2))
    await settle()

    // Detail & editor halaman baru tetap terisi walau mode berubah di tengah jalan.
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe(HTML_TWO)
    expect(wrapper.find('[data-page-version]').text()).toContain('1')
    expect(wrapper.find('[data-action="save-version"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('iframe').attributes('srcdoc')).toBe(previewFor('inspect'))
    dispatchFromFrame(frameWindowOf(wrapper), 'inspect', {
      id: 'keranjang-main-01',
      tag: 'main',
      classes: '',
      tailwind: '',
      tokens: '',
      x: 1,
      y: 2,
    })
    await settle()
    expect(wrapper.find('[data-inspector-field="nodeKey"]').text()).toContain('keranjang-main-01')
  })

  it('kegagalan memuat detail mengosongkan editor dan mengunci simpan', async () => {
    const page1 = makePage()
    const page2 = makePage({ id: 'pg2', name: 'Keranjang', route: '/keranjang', html: HTML_TWO, version: 1 })
    const { wrapper } = await setup([proj('p1', 'Toko Online')], { pages: [page1, page2] })
    mockedPageGet.mockImplementation((_pid, pageId) => {
      if (pageId === 'pg2') {
        return Promise.reject(JSON.stringify({ code: 'MF-DB-500', message: 'Gagal memuat detail.' }))
      }
      return Promise.resolve(makeDetail(page1))
    })

    await wrapper.find('[data-page-id="pg2"] [data-action="select-page"]').trigger('click')
    await settle()
    expect(wrapper.find('[data-detail-error]').text()).toContain('Gagal memuat detail.')
    expect((wrapper.find('#ui-html-editor').element as HTMLTextAreaElement).value).toBe('')
    expect(wrapper.find('[data-action="save-version"]').attributes('disabled')).toBeDefined()
    await wrapper.find('[data-action="save-version"]').trigger('click')
    expect(mockedSave).not.toHaveBeenCalled()
  })

  it('pesan navigate dari halaman diabaikan saat mode INSPECT', async () => {
    const page1 = makePage()
    const page2 = makePage({ id: 'pg2', name: 'Keranjang', route: '/keranjang', html: HTML_TWO, version: 1 })
    const { wrapper } = await setup([proj('p1', 'Toko Online')], { pages: [page1, page2] })

    await wrapper.find('[data-mode="inspect"]').trigger('click')
    await settle()
    dispatchFromFrame(frameWindowOf(wrapper), 'navigate', { target: '/keranjang' })
    await settle()
    expect(wrapper.find('[data-page-id="pg1"] [data-action="select-page"]').attributes('aria-current')).toBe('true')
    expect(mockedPageGet).not.toHaveBeenCalledWith('p1', 'pg2')
  })
})
