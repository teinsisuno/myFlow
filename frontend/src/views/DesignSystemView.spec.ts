import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  DesignBuiltinsList,
  DesignComponentVersionsList,
  DesignComponentsCloneBuiltin,
  DesignComponentsList,
  DesignPreviewHtml,
  DesignPreviewHtmlFor,
  DesignTokensList,
  ProjectsList,
} from '../../wailsjs/go/main/App'
import type { design, projects } from '../../wailsjs/go/models'
import DesignSystemView from './DesignSystemView.vue'
import TokenPanel from '../components/design/TokenPanel.vue'
import { useProjectStore } from '../stores/project'
import { t as id } from '../i18n/id'
import { setI18nLocale } from '../i18n'

vi.mock('../../wailsjs/go/main/App', () => ({
  DashboardSummary: vi.fn(),
  DesignBuiltinsList: vi.fn(),
  DesignComponentVersionsList: vi.fn(),
  DesignComponentVersionsRestore: vi.fn(),
  DesignComponentsCloneBuiltin: vi.fn(),
  DesignComponentsCreate: vi.fn(),
  DesignComponentsDelete: vi.fn(),
  DesignComponentsList: vi.fn(),
  DesignComponentsUpdate: vi.fn(),
  DesignPreviewHtml: vi.fn(),
  DesignPreviewHtmlFor: vi.fn(),
  DesignTokensCreate: vi.fn(),
  DesignTokensDelete: vi.fn(),
  DesignTokensList: vi.fn(),
  DesignTokensUpdate: vi.fn(),
  GetSetting: vi.fn(),
  ProjectArchive: vi.fn(),
  ProjectCreate: vi.fn(),
  ProjectDelete: vi.fn(),
  ProjectDuplicate: vi.fn(),
  ProjectFolderConnect: vi.fn(),
  ProjectFolderCreate: vi.fn(),
  ProjectFolderDetach: vi.fn(),
  ProjectFolderScan: vi.fn(),
  ProjectGet: vi.fn(),
  ProjectPurge: vi.fn(),
  ProjectRestore: vi.fn(),
  ProjectTemplateDelete: vi.fn(),
  ProjectTemplateSave: vi.fn(),
  ProjectUpdate: vi.fn(),
  ProjectsList: vi.fn(),
  ProjectsTemplates: vi.fn(),
  SetSetting: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedTokens = vi.mocked(DesignTokensList)
const mockedComponents = vi.mocked(DesignComponentsList)
const mockedBuiltins = vi.mocked(DesignBuiltinsList)
const mockedPreview = vi.mocked(DesignPreviewHtml)
const mockedPreviewFor = vi.mocked(DesignPreviewHtmlFor)
const mockedVersions = vi.mocked(DesignComponentVersionsList)
const mockedClone = vi.mocked(DesignComponentsCloneBuiltin)
const mockedProjectsList = vi.mocked(ProjectsList)

const PREVIEW_ALL = '<!doctype html><html><body><section data-myflow-id="ds-button-primary-builtin">Button</section><section data-myflow-id="ds-button-primary-001">Mine</section></body></html>'
const PREVIEW_ONE = '<!doctype html><html><body><section data-myflow-id="ds-button-primary-001">only</section></body></html>'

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

function token(tokenId: string, over: Partial<Record<string, unknown>> = {}): design.Token {
  return {
    id: tokenId,
    projectId: 'p1',
    category: 'color',
    tokenKey: 'color-primary',
    value: '#3b82f6',
    notes: '',
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as design.Token
}

function component(over: Partial<Record<string, unknown>> = {}): design.Component {
  return {
    id: 'c1',
    projectId: 'p1',
    componentKey: 'ds-button-primary-001',
    name: 'Button Primary',
    category: 'button',
    description: 'Tombol utama',
    htmlTemplate: '<button class="mf-btn">Simpan</button>',
    css: '.mf-btn{color:#fff}',
    tailwindClasses: 'px-4',
    spec: { dimensions: '36px', states: ['default', 'hover'], events: ['click'], accessibility: 'Label' },
    version: 1,
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as design.Component
}

function builtin(): design.Builtin {
  return {
    key: 'ds-button-primary-builtin',
    category: 'button',
    variant: 'primary',
    name: 'Button Primary',
    description: 'Tombol aksi utama dengan latar warna primary.',
    tailwindClasses: 'bg-blue-500 px-4',
    tokens: ['color-primary', 'radius-md'],
    spec: { dimensions: '36px', states: ['default'], events: ['click'], accessibility: 'Label' },
  } as unknown as design.Builtin
}

function dispatchInspect(frameWindow: Window, payload: Record<string, unknown>) {
  const event = new MessageEvent('message', {
    data: { source: 'myflow-canvas', type: 'inspect', payload },
    origin: 'null',
  })
  Object.defineProperty(event, 'source', { value: frameWindow })
  window.dispatchEvent(event)
}

async function setup(projectList: projects.Project[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedProjectsList.mockResolvedValueOnce(projectList)
  const store = useProjectStore()
  await store.loadProjects()
  const wrapper = mount(DesignSystemView, { global: { plugins: [pinia] }, attachTo: document.body })
  await flushPromises()
  await flushPromises()
  return { wrapper, store }
}

describe('DesignSystemView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedProjectsList.mockReset().mockResolvedValue([])
    mockedTokens.mockReset().mockResolvedValue([token('t1')])
    mockedComponents.mockReset().mockResolvedValue([component()])
    mockedBuiltins.mockReset().mockResolvedValue([builtin()])
    mockedPreview.mockReset().mockResolvedValue(PREVIEW_ALL)
    mockedPreviewFor.mockReset().mockResolvedValue(PREVIEW_ONE)
    mockedVersions.mockReset().mockResolvedValue([])
    mockedClone.mockReset().mockResolvedValue(component({ id: 'c2' }))
  })

  it('tanpa proyek aktif menampilkan empty state jujur tanpa memanggil binding design', async () => {
    const { wrapper } = await setup([])
    expect(wrapper.text()).toContain(id.design.noProjectTitle)
    expect(wrapper.text()).toContain(id.design.noProjectBody)
    expect(mockedTokens).not.toHaveBeenCalled()
    expect(mockedPreview).not.toHaveBeenCalled()
  })

  it('memuat token, komponen, builtin, dan preview ke iframe sandbox', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    expect(mockedTokens).toHaveBeenCalledWith('p1')
    expect(mockedComponents).toHaveBeenCalledWith('p1')
    expect(mockedBuiltins).toHaveBeenCalledWith('p1')
    expect(mockedPreview).toHaveBeenCalledWith('p1')

    expect(wrapper.find('[data-token-id="t1"]').exists()).toBe(true)
    const iframe = wrapper.find('iframe[data-sandbox-frame]')
    expect(iframe.exists()).toBe(true)
    expect(iframe.attributes('sandbox')).toBe('allow-scripts')
    expect(iframe.attributes('srcdoc')).toBe(PREVIEW_ALL)
    expect(wrapper.find('[data-design-ai-section]').text()).toContain(id.design.aiTitle)

    const filter = wrapper.find('#preview-filter')
    const optionValues = filter.findAll('option').map((o) => o.attributes('value'))
    expect(optionValues).toEqual(['', 'ds-button-primary-builtin', 'ds-button-primary-001'])
    expect(wrapper.text()).toContain(id.design.editor.empty)
  })

  it('klik elemen di kanvas membuka Inspector dengan data komponen yang benar', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    const iframe = wrapper.find('iframe').element as HTMLIFrameElement
    const frameWindow = iframe.contentWindow!
    expect(frameWindow).toBeTruthy()

    dispatchInspect(frameWindow, {
      id: 'ds-button-primary-001',
      tag: 'button',
      classes: 'mf-btn',
      tailwind: 'px-4',
      tokens: 'color-primary radius-md',
      x: 30,
      y: 40,
    })
    await flushPromises()

    const inspector = wrapper.find('[data-inspector]')
    expect(inspector.exists()).toBe(true)
    expect(inspector.find('[data-inspector-field="componentId"]').text()).toContain('ds-button-primary-001')
    expect(inspector.find('[data-inspector-field="tag"]').text()).toContain('button')
    expect(inspector.find('[data-inspector-field="cssClass"]').text()).toContain('mf-btn')
    expect(inspector.find('[data-inspector-field="designToken"]').text()).toContain('color-primary radius-md')
    expect(inspector.find('[data-inspector-field="dimensions"]').text()).toContain('36px')
    expect(inspector.find('[data-inspector-field="states"]').text()).toContain('default, hover')
    expect(inspector.find('[data-inspector-field="events"]').text()).toContain('click')
    expect(inspector.find('[data-inspector-field="accessibility"]').text()).toContain('Label')
    expect(inspector.find('[data-inspector-field="description"]').text()).toContain('Tombol utama')

    // Editor beralih ke komponen proyek yang diklik dan memuat versinya.
    expect((wrapper.find('#component-name').element as HTMLInputElement).value).toBe('Button Primary')
    expect(mockedVersions).toHaveBeenCalledWith('p1', 'c1')

    await inspector.find('[data-action="close-inspector"]').trigger('click')
    expect(wrapper.find('[data-inspector]').exists()).toBe(false)
  })

  it('perubahan token memicu muat ulang daftar dan preview', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    expect(mockedPreview).toHaveBeenCalledTimes(1)

    wrapper.findComponent(TokenPanel).vm.$emit('changed')
    await flushPromises()
    await flushPromises()

    expect(mockedTokens).toHaveBeenCalledTimes(2)
    expect(mockedPreview).toHaveBeenCalledTimes(2)
  })

  it('toolbar filter memilih komponen yang ditampilkan lewat DesignPreviewHtmlFor', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    await wrapper.find('#preview-filter').setValue('ds-button-primary-001')
    await flushPromises()

    expect(mockedPreviewFor).toHaveBeenCalledWith('p1', 'ds-button-primary-001')
    expect(wrapper.find('iframe').attributes('srcdoc')).toBe(PREVIEW_ONE)

    await wrapper.find('#preview-filter').setValue('')
    await flushPromises()
    expect(mockedPreview).toHaveBeenCalledTimes(2)
    expect(wrapper.find('iframe').attributes('srcdoc')).toBe(PREVIEW_ALL)
  })

  it('klik builtin membuka Inspector lalu Salin ke Proyek memilih komponen baru', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    const frameWindow = (wrapper.find('iframe').element as HTMLIFrameElement).contentWindow!

    dispatchInspect(frameWindow, {
      id: 'ds-button-primary-builtin',
      tag: 'button',
      classes: 'mf-btn mf-btn-primary',
      tailwind: '',
      tokens: 'color-primary radius-md',
      x: 10,
      y: 10,
    })
    await flushPromises()

    const inspector = wrapper.find('[data-inspector]')
    expect(inspector.find('[data-inspector-field="componentId"]').text()).toContain('ds-button-primary-builtin')
    expect(inspector.find('[data-inspector-field="description"]').text()).toContain('Tombol aksi utama')
    expect(wrapper.find('[data-action="clone-builtin"]').exists()).toBe(true)

    mockedComponents.mockResolvedValue([component({ id: 'c2' })])
    await wrapper.find('[data-action="clone-builtin"]').trigger('click')
    await flushPromises()
    await flushPromises()

    expect(mockedClone).toHaveBeenCalledWith('p1', 'ds-button-primary-builtin')
    expect(wrapper.find('[data-component-key]').text()).toBe('ds-button-primary-001')
    expect(mockedComponents).toHaveBeenCalledTimes(2)
  })

  it('layout 3 kolom hanya pada xl; pada lg editor menumpuk di bawah galeri', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    const gridClasses = wrapper.find('[data-design-grid]').classes().join(' ')
    expect(gridClasses).toContain('xl:grid-cols-[250px_minmax(0,1fr)_330px]')
    expect(gridClasses).toContain('lg:grid-cols-[240px_minmax(0,1fr)]')
    expect(gridClasses).not.toContain('lg:grid-cols-[250px')
    const editor = wrapper.find('[data-editor-panel]')
    expect(editor.classes()).toContain('lg:col-span-2')
    expect(editor.classes()).toContain('xl:col-span-1')
  })

  it('perubahan editor yang belum disimpan dilindungi dialog konfirmasi saat memilih komponen lain', async () => {
    const { wrapper } = await setup([proj('p1', 'Toko Online')])
    const frameWindow = (wrapper.find('iframe').element as HTMLIFrameElement).contentWindow!
    dispatchInspect(frameWindow, {
      id: 'ds-button-primary-001',
      tag: 'button',
      classes: '',
      tailwind: '',
      tokens: '',
      x: 5,
      y: 5,
    })
    await flushPromises()
    await wrapper.find('#component-name').setValue('Nama Draf')
    await flushPromises()

    // Klik builtin lain di kanvas saat ada perubahan belum disimpan → minta konfirmasi.
    dispatchInspect(frameWindow, {
      id: 'ds-button-primary-builtin',
      tag: 'button',
      classes: '',
      tailwind: '',
      tokens: 'color-primary',
      x: 5,
      y: 5,
    })
    await flushPromises()
    const confirmDialog = () =>
      wrapper
        .findAll('[role="dialog"]')
        .find((d) => d.attributes('aria-label') === id.design.editor.unsavedTitle)
    let dialog = confirmDialog()
    expect(dialog).toBeDefined()
    expect(dialog!.text()).toContain(id.design.editor.unsavedConfirm)
    // Draf belum hilang sebelum dikonfirmasi.
    expect((wrapper.find('#component-name').element as HTMLInputElement).value).toBe('Nama Draf')

    // Batal → tetap di komponen yang sama dengan draf utuh.
    await dialog!.findAll('button').find((b) => b.text() === id.common.cancel)!.trigger('click')
    expect(confirmDialog()).toBeUndefined()
    expect((wrapper.find('#component-name').element as HTMLInputElement).value).toBe('Nama Draf')

    // Klik lagi → Buang Perubahan → beralih ke builtin.
    dispatchInspect(frameWindow, {
      id: 'ds-button-primary-builtin',
      tag: 'button',
      classes: '',
      tailwind: '',
      tokens: 'color-primary',
      x: 5,
      y: 5,
    })
    await flushPromises()
    dialog = confirmDialog()
    await wrapper.find('[data-action="discard-changes"]').trigger('click')
    await flushPromises()
    expect(confirmDialog()).toBeUndefined()
    expect(wrapper.find('[data-action="clone-builtin"]').exists()).toBe(true)
  })

  it('mengganti proyek aktif memuat data proyek baru dan membersihkan pilihan', async () => {
    mockedTokens.mockImplementation(async (projectId: string) =>
      projectId === 'p1' ? [token('t1', { tokenKey: 'color-alpha' })] : [token('t2', { tokenKey: 'color-beta' })],
    )
    const { wrapper, store } = await setup([proj('p1', 'Alpha'), proj('p2', 'Beta')])

    expect(wrapper.find('[data-token-value="color-alpha"]').exists()).toBe(true)
    const frameWindow = (wrapper.find('iframe').element as HTMLIFrameElement).contentWindow!
    dispatchInspect(frameWindow, { id: 'ds-button-primary-001', tag: 'button', classes: '', tailwind: '', tokens: '', x: 1, y: 1 })
    await flushPromises()
    expect(wrapper.find('[data-inspector]').exists()).toBe(true)

    await store.setActiveProject('p2')
    await flushPromises()
    await flushPromises()

    expect(mockedTokens).toHaveBeenLastCalledWith('p2')
    expect(mockedPreview).toHaveBeenLastCalledWith('p2')
    expect(wrapper.find('[data-token-value="color-beta"]').exists()).toBe(true)
    expect(wrapper.find('[data-token-value="color-alpha"]').exists()).toBe(false)
    expect(wrapper.find('[data-inspector]').exists()).toBe(false)
  })
})
