import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  ConvertCancel,
  ConvertGet,
  ConvertPointersList,
  ConvertStart,
  ConvertStartAnalysis,
  ProjectsList,
} from '../../wailsjs/go/main/App'
import type { convert, projects } from '../../wailsjs/go/models'
import ConvertView from './ConvertView.vue'
import { useProjectStore } from '../stores/project'
import { t as id } from '../i18n/id'
import { setI18nLocale } from '../i18n'

vi.mock('../../wailsjs/go/main/App', () => ({
  ConvertCancel: vi.fn(),
  ConvertGet: vi.fn(),
  ConvertPointersList: vi.fn(),
  ConvertRetryStep: vi.fn(),
  ConvertStart: vi.fn(),
  ConvertStartAnalysis: vi.fn(),
  ProjectsList: vi.fn(),
  ProjectsTemplates: vi.fn(),
  GetSetting: vi.fn(),
  SetSetting: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedGet = vi.mocked(ConvertGet)
const mockedStart = vi.mocked(ConvertStart)
const mockedStartAnalysis = vi.mocked(ConvertStartAnalysis)
const mockedCancel = vi.mocked(ConvertCancel)
const mockedPointers = vi.mocked(ConvertPointersList)
const mockedList = vi.mocked(ProjectsList)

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

function step(
  name: string,
  status: string,
  extra: Partial<convert.Step> = {},
): convert.Step {
  return {
    id: 's-' + name,
    step: name,
    position: 0,
    status,
    summary: undefined,
    errorCode: '',
    errorMessage: '',
    startedAt: '',
    finishedAt: '',
    ...extra,
  } as unknown as convert.Step
}

function conversion(status: string, steps: convert.Step[], pointerCounts: Record<string, number> = {}): convert.Conversion {
  return {
    id: 'conv-1',
    projectId: 'p1',
    sourceKind: 'existing',
    sourceRef: '/tmp/lama',
    sourceBranch: '',
    targetPath: '',
    status,
    startedAt: '',
    finishedAt: '',
    createdAt: '',
    updatedAt: '',
    steps,
    pointerCounts,
  } as unknown as convert.Conversion
}

const ROUTER_STUB = { RouterLink: { props: ['to'], template: '<a><slot /></a>' } }

async function setup(opts: {
  projects?: projects.Project[]
  get?: () => Promise<convert.Conversion>
} = {}) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedList.mockResolvedValue((opts.projects ?? []) as never)
  mockedGet.mockReset()
  if (opts.get) mockedGet.mockImplementation(opts.get as never)
  const projectStore = useProjectStore()
  await projectStore.loadProjects()
  const wrapper = mount(ConvertView, {
    global: { plugins: [pinia], stubs: ROUTER_STUB },
  })
  await flushPromises()
  await flushPromises()
  return { wrapper, projectStore }
}

describe('ConvertView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedList.mockReset().mockResolvedValue([])
    mockedStart.mockReset()
    mockedStartAnalysis.mockReset()
    mockedCancel.mockReset()
    mockedPointers.mockReset()
  })

  it('tanpa proyek aktif menampilkan wizard dengan 3 sumber dan field berganti sesuai sumber', async () => {
    const { wrapper } = await setup()
    expect(wrapper.text()).toContain(id.convert.source.clone)
    expect(wrapper.text()).toContain(id.convert.source.copy)
    expect(wrapper.text()).toContain(id.convert.source.existing)
    expect(wrapper.find('#convert-gitUrl').exists()).toBe(true)
    expect(wrapper.find('#convert-sourcePath').exists()).toBe(false)

    await wrapper.find('[data-source="copy"]').trigger('click')
    expect(wrapper.find('#convert-sourcePath').exists()).toBe(true)
    expect(wrapper.find('#convert-targetPath').exists()).toBe(true)
    expect(wrapper.find('#convert-gitUrl').exists()).toBe(false)
  })

  it('mengirim ConvertStart untuk sumber folder existing lalu menampilkan proyek baru', async () => {
    const { wrapper, projectStore } = await setup({ projects: [] })
    const newProject = proj('p2', 'Proyek Lama')
    const conv = conversion('ready', [
      step('workspace', 'done'),
      step('stack', 'done'),
      step('idea', 'skipped', { errorCode: 'MF-AI-CONFIG', errorMessage: 'Belum ada AI' }),
    ])
    mockedStart.mockResolvedValue({ project: newProject, conversion: conv } as never)
    mockedList.mockResolvedValue([newProject] as never)
    mockedGet.mockResolvedValue(conv as never)

    await wrapper.find('[data-source="existing"]').trigger('click')
    await wrapper.find('#convert-sourcePath').setValue('D:\\Projects\\lama')
    await wrapper.find('#convert-name').setValue('Proyek Lama')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    await flushPromises()

    expect(mockedStart).toHaveBeenCalledWith(
      expect.objectContaining({
        sourceKind: 'existing',
        name: 'Proyek Lama',
        sourcePath: 'D:\\Projects\\lama',
      }),
    )
    expect(projectStore.activeProjectId).toBe('p2')
    expect(wrapper.text()).toContain('Proyek Lama')
  })

  it('konversi ready dengan AI belum dikonfigurasi menampilkan notice dan tombol Jalankan analisis', async () => {
    const conv = conversion('ready', [
      step('workspace', 'done'),
      step('stack', 'done'),
      step('idea', 'skipped', { errorCode: 'MF-AI-CONFIG', errorMessage: 'Belum ada AI' }),
    ])
    const { wrapper } = await setup({
      projects: [proj('p1', 'Lama')],
      get: () => Promise.resolve(conv),
    })
    expect(wrapper.text()).toContain(id.convert.result.noAiNotice)
    mockedStartAnalysis.mockResolvedValue(conv as never)
    const button = wrapper.findAll('button').find((b) => b.text().includes(id.convert.result.startAnalysis))
    expect(button).toBeDefined()
    await button!.trigger('click')
    await flushPromises()
    expect(mockedStartAnalysis).toHaveBeenCalledWith('p1')
  })

  it('konversi completed menampilkan modul dan memuat pointer saat di-expand', async () => {
    const steps = [
      step('workspace', 'done'),
      step('stack', 'done'),
      step('idea', 'done', { summary: { filled: 8, kept: 0 } as Record<string, unknown> }),
      step('arch_decisions', 'done', { summary: { updated: true, items: 2 } as Record<string, unknown> }),
      step('arch_structure', 'done', { summary: { updated: true, items: 3 } as Record<string, unknown> }),
      step('arch_db', 'done', { summary: { updated: true } as Record<string, unknown> }),
      step('design', 'done', { summary: { created: 2, updated: 1, skipped: 0, warnings: [] } as Record<string, unknown> }),
      step('uiux', 'done', { summary: { created: 1, updated: 0, skipped: 0, warnings: [] } as Record<string, unknown> }),
      step('backend', 'done', { summary: { created: 2, updated: 0, skipped: 0, warnings: [] } as Record<string, unknown> }),
    ]
    const conv = conversion('completed', steps, { idea: 1 })
    mockedPointers.mockResolvedValue([
      {
        id: 'pt1',
        module: 'idea',
        entityType: 'project_idea',
        entityId: 'idea-1',
        relPath: 'src/main.ts',
        lineStart: 3,
        lineEnd: 0,
        symbol: 'main',
        note: 'titik masuk',
      },
    ] as never)
    const { wrapper } = await setup({
      projects: [proj('p1', 'Lama')],
      get: () => Promise.resolve(conv),
    })
    expect(wrapper.text()).toContain(id.convert.result.modules.idea)
    expect(wrapper.text()).toContain(id.convert.result.modules.backend)
    expect(wrapper.text()).toContain('8 field terisi')

    const pointerBtn = wrapper.findAll('button').find((b) => b.text().includes('Sumber kode'))
    expect(pointerBtn).toBeDefined()
    await pointerBtn!.trigger('click')
    await flushPromises()
    expect(mockedPointers).toHaveBeenCalledWith('p1', 'idea')
    expect(wrapper.text()).toContain('src/main.ts:3')
  })

  it('ConvertGet 404 menampilkan wizard tanpa pesan error', async () => {
    const { wrapper } = await setup({
      projects: [proj('p1', 'Lama')],
      get: () => Promise.reject(JSON.stringify({ code: 'MF-DB-404', message: 'Konversi tidak ditemukan.' })),
    })
    expect(wrapper.find('form').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('Konversi tidak ditemukan.')
  })

  it('tombol Batalkan saat analyzing memanggil ConvertCancel', async () => {
    const analyzing = conversion('analyzing', [
      step('workspace', 'done'),
      step('stack', 'done'),
      step('idea', 'running'),
      step('arch_decisions', 'pending'),
    ])
    const cancelled = conversion('cancelled', [
      step('workspace', 'done'),
      step('stack', 'done'),
      step('idea', 'cancelled'),
      step('arch_decisions', 'pending'),
    ])
    const { wrapper } = await setup({
      projects: [proj('p1', 'Lama')],
      get: () => Promise.resolve(analyzing),
    })
    expect(wrapper.text()).toContain(id.convert.step.idea)
    mockedCancel.mockResolvedValue(cancelled as never)
    const cancelBtn = wrapper.findAll('button').find((b) => b.text().includes(id.convert.result.cancel))
    expect(cancelBtn).toBeDefined()
    await cancelBtn!.trigger('click')
    await flushPromises()
    expect(mockedCancel).toHaveBeenCalledWith('p1')
    expect(wrapper.text()).toContain(id.convert.status.cancelled)
  })
})
