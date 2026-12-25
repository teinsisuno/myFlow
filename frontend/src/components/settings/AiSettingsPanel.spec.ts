import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  AIModelCreate,
  AIModelDelete,
  AIModelUpdate,
  AIModelsList,
  AIProjectDefaultModelGet,
  AIProjectDefaultModelSet,
  AIProviderClearKey,
  AIProviderCreate,
  AIProviderDelete,
  AIProviderModels,
  AIProviderTest,
  AIProviderUpdate,
  AIProvidersList,
} from '../../../wailsjs/go/main/App'
import type { ai, projects } from '../../../wailsjs/go/models'
import AiSettingsPanel from './AiSettingsPanel.vue'
import { useProjectStore } from '../../stores/project'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  AIModelCreate: vi.fn(),
  AIModelDelete: vi.fn(),
  AIModelUpdate: vi.fn(),
  AIModelsList: vi.fn(),
  AIProjectDefaultModelGet: vi.fn(),
  AIProjectDefaultModelSet: vi.fn(),
  AIProviderClearKey: vi.fn(),
  AIProviderCreate: vi.fn(),
  AIProviderDelete: vi.fn(),
  AIProviderModels: vi.fn(),
  AIProviderTest: vi.fn(),
  AIProviderUpdate: vi.fn(),
  AIProvidersList: vi.fn(),
}))

enableAutoUnmount(afterEach)

function provider(id: string, name: string, overrides: Record<string, unknown> = {}): ai.Provider {
  return {
    id,
    kind: 'openai',
    name,
    baseUrl: '',
    hasKey: true,
    extra: {},
    health: { ok: false, message: '', latencyMs: 0, testedAt: '' },
    lastTestedAt: '',
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    ...overrides,
  } as unknown as ai.Provider
}

function model(id: string, providerId: string, modelId: string, overrides: Record<string, unknown> = {}): ai.Model {
  return {
    id,
    providerId,
    modelId,
    displayName: modelId,
    contextBudget: 16000,
    maxOutputTokens: 4096,
    supportsJsonSchema: true,
    cost: {},
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    ...overrides,
  } as unknown as ai.Model
}

function project(id: string, name: string): projects.Project {
  return {
    id,
    userId: '',
    name,
    description: '',
    status: 'active',
    templateId: '',
    templateKey: 'blank',
    templateName: 'Kosong',
    deletedAt: '',
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  } as unknown as projects.Project
}

async function mountPanel(options: { activeProject?: boolean } = {}) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const projectStore = useProjectStore()
  if (options.activeProject !== false) {
    projectStore.projects = [project('proj-1', 'Proyek Satu')]
    projectStore.activeProjectId = 'proj-1'
  }
  const wrapper = mount(AiSettingsPanel, { global: { plugins: [pinia] } })
  await flushPromises()
  return { wrapper, projectStore }
}

describe('AiSettingsPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.resetAllMocks()
    vi.mocked(AIProvidersList).mockResolvedValue([])
    vi.mocked(AIModelsList).mockResolvedValue([])
    vi.mocked(AIProjectDefaultModelGet).mockResolvedValue({
      set: false,
      model: model('m0', 'p0', 'x'),
    } as unknown as ai.ProjectDefaultModel)
    vi.mocked(AIProjectDefaultModelSet).mockResolvedValue(undefined)
    vi.mocked(AIProviderDelete).mockResolvedValue(undefined)
    vi.mocked(AIProviderClearKey).mockResolvedValue(provider('p1', 'OpenAI', { hasKey: false }))
    vi.mocked(AIModelDelete).mockResolvedValue(undefined)
  })

  it('menampilkan daftar provider, model, dan default model proyek', async () => {
    const p1 = provider('p1', 'OpenAI Utama')
    const m1 = model('m1', 'p1', 'gpt-x', { displayName: 'GPT X' })
    vi.mocked(AIProvidersList).mockResolvedValue([p1])
    vi.mocked(AIModelsList).mockResolvedValue([m1])
    vi.mocked(AIProjectDefaultModelGet).mockResolvedValue({
      set: true,
      model: m1,
    } as unknown as ai.ProjectDefaultModel)
    const { wrapper } = await mountPanel()
    const text = wrapper.text()

    expect(text).toContain(id.settings.ai.providersTitle)
    expect(text).toContain('OpenAI Utama')
    expect(text).toContain(id.settings.ai.hasKey)
    expect(text).toContain(id.settings.ai.baseUrlDefault)
    expect(text).toContain(id.settings.ai.healthNever)
    expect(text).toContain('GPT X')
    expect(text).toContain('gpt-x')
    expect(text).toContain(id.settings.ai.modelSupportsSchemaYes)
    expect((wrapper.find('#ai-default-model').element as HTMLSelectElement).value).toBe('m1')
    expect(AIProjectDefaultModelGet).toHaveBeenCalledWith('proj-1')
  })

  it('menampilkan empty state dan menonaktifkan tambah model tanpa provider', async () => {
    const { wrapper } = await mountPanel()
    const text = wrapper.text()

    expect(text).toContain(id.settings.ai.emptyTitle)
    expect(text).toContain(id.settings.ai.modelsNeedProvider)
    expect(wrapper.find('[data-action="ai-add-model"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('#ai-default-model').attributes('disabled')).toBeDefined()
    expect(text).toContain(id.settings.ai.defaultNoModels)
  })

  it('menambah provider lewat modal dengan API key type=password', async () => {
    const created = provider('p1', 'Lokal', { kind: 'openai_compatible', hasKey: true })
    vi.mocked(AIProviderCreate).mockResolvedValue(created)
    vi.mocked(AIProvidersList).mockResolvedValueOnce([]).mockResolvedValue([created])
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-action="ai-add-provider"]').trigger('click')
    expect(wrapper.find('#ai-provider-api-key').attributes('type')).toBe('password')
    await wrapper.find('#ai-provider-kind').setValue('openai_compatible')
    await wrapper.find('#ai-provider-name').setValue('Lokal')
    await wrapper.find('#ai-provider-base-url').setValue('http://127.0.0.1:11434')
    await wrapper.find('#ai-provider-api-key').setValue('sk-baru')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(AIProviderCreate).toHaveBeenCalledWith({
      kind: 'openai_compatible',
      name: 'Lokal',
      baseUrl: 'http://127.0.0.1:11434',
      apiKey: 'sk-baru',
      clearKey: false,
      extra: {},
    })
    expect(wrapper.text()).toContain('Lokal')
    expect(wrapper.find('#ai-provider-name').exists()).toBe(false)
  })

  it('memvalidasi form provider sebelum memanggil binding', async () => {
    const { wrapper } = await mountPanel()
    await wrapper.find('[data-action="ai-add-provider"]').trigger('click')
    await wrapper.find('#ai-provider-name').setValue('  ')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(AIProviderCreate).not.toHaveBeenCalled()
    expect(wrapper.find('[role="alert"]').text()).toContain(id.settings.ai.providerNameRequired)
  })

  it('edit provider tidak pernah menampilkan ulang key dan memakai placeholder tersimpan', async () => {
    const p1 = provider('p1', 'OpenAI')
    vi.mocked(AIProvidersList).mockResolvedValue([p1])
    vi.mocked(AIProviderUpdate).mockResolvedValue(p1)
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-action="ai-edit-provider"]').trigger('click')
    const keyInput = wrapper.find('#ai-provider-api-key')
    expect(keyInput.attributes('type')).toBe('password')
    expect(keyInput.attributes('placeholder')).toBe(id.settings.ai.apiKeyPlaceholderSaved)
    expect((keyInput.element as HTMLInputElement).value).toBe('')

    await wrapper.find('#ai-provider-name').setValue('OpenAI Baru')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(AIProviderUpdate).toHaveBeenCalledWith('p1', {
      kind: 'openai',
      name: 'OpenAI Baru',
      baseUrl: '',
      apiKey: '',
      clearKey: false,
      extra: {},
    })
  })

  it('Test Connection menampilkan hasil & latency jujur', async () => {
    const p1 = provider('p1', 'OpenAI')
    const tested = provider('p1', 'OpenAI', {
      lastTestedAt: '2026-01-01T01:00:00Z',
      health: { ok: true, message: 'Koneksi berhasil.', latencyMs: 35, testedAt: '2026-01-01T01:00:00Z' },
    })
    vi.mocked(AIProvidersList).mockResolvedValueOnce([p1]).mockResolvedValue([tested])
    vi.mocked(AIProviderTest).mockResolvedValue({
      ok: true,
      code: '',
      message: 'Koneksi berhasil.',
      latencyMs: 35,
      testedAt: '2026-01-01T01:00:00Z',
    } as unknown as ai.TestResult)
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-provider-id="p1"] [data-action="ai-test-provider"]').trigger('click')
    await flushPromises()

    expect(AIProviderTest).toHaveBeenCalledWith('p1')
    const text = wrapper.text()
    expect(text).toContain(id.settings.ai.healthOk)
    expect(text).toContain('35 ms')
    expect(text).toContain('Koneksi berhasil.')
  })

  it('menghapus API key lewat dialog konfirmasi', async () => {
    vi.mocked(AIProvidersList).mockResolvedValueOnce([provider('p1', 'OpenAI')]).mockResolvedValue([
      provider('p1', 'OpenAI', { hasKey: false }),
    ])
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-provider-id="p1"] [data-action="ai-clear-key"]').trigger('click')
    expect(wrapper.text()).toContain(id.settings.ai.clearKeyTitle)
    await wrapper.find('[data-action="ai-confirm-action"]').trigger('click')
    await flushPromises()

    expect(AIProviderClearKey).toHaveBeenCalledWith('p1')
    expect(wrapper.text()).toContain(id.settings.ai.noKey)
  })

  it('menghapus provider lewat dialog konfirmasi', async () => {
    vi.mocked(AIProvidersList).mockResolvedValueOnce([provider('p1', 'OpenAI')]).mockResolvedValue([])
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-provider-id="p1"] [data-action="ai-delete-provider"]').trigger('click')
    expect(wrapper.text()).toContain(id.settings.ai.deleteConfirm.replace('{name}', 'OpenAI'))
    await wrapper.find('[data-action="ai-confirm-action"]').trigger('click')
    await flushPromises()

    expect(AIProviderDelete).toHaveBeenCalledWith('p1')
  })

  it('menampilkan model remote provider lalu mengisi modal model baru', async () => {
    vi.mocked(AIProvidersList).mockResolvedValue([provider('p1', 'Ollama', { kind: 'ollama' })])
    vi.mocked(AIProviderModels).mockResolvedValue([
      { id: 'llama3:8b', name: 'llama3:8b' },
      { id: 'qwen2.5:7b', name: 'qwen2.5:7b' },
    ] as unknown as ai.ProviderModel[])
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-provider-id="p1"] [data-action="ai-remote-models"]').trigger('click')
    await flushPromises()
    expect(AIProviderModels).toHaveBeenCalledWith('p1')
    expect(wrapper.text()).toContain('llama3:8b')

    await wrapper.find('[data-action="ai-use-remote-model"][data-model-id="qwen2.5:7b"]').trigger('click')
    expect((wrapper.find('#ai-model-id').element as HTMLInputElement).value).toBe('qwen2.5:7b')
    expect((wrapper.find('#ai-model-context-budget').element as HTMLInputElement).value).toBe('16000')
  })

  it('tambah model mengirim angka & supportsJsonSchema', async () => {
    const p1 = provider('p1', 'OpenAI')
    const created = model('m1', 'p1', 'gpt-x', { displayName: 'GPT X' })
    vi.mocked(AIProvidersList).mockResolvedValue([p1])
    vi.mocked(AIModelsList).mockResolvedValueOnce([]).mockResolvedValue([created])
    vi.mocked(AIModelCreate).mockResolvedValue(created)
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-action="ai-add-model"]').trigger('click')
    await wrapper.find('#ai-model-id').setValue('gpt-x')
    await wrapper.find('#ai-model-display-name').setValue('GPT X')
    await wrapper.find('#ai-model-context-budget').setValue('32000')
    await wrapper.find('#ai-model-max-output').setValue('2048')
    await wrapper.find('#ai-model-supports-schema').setValue(true)
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(AIModelCreate).toHaveBeenCalledWith({
      providerId: 'p1',
      modelId: 'gpt-x',
      displayName: 'GPT X',
      contextBudget: 32000,
      maxOutputTokens: 2048,
      supportsJsonSchema: true,
      cost: {},
    })
    expect(wrapper.text()).toContain('GPT X')
  })

  it('validasi form model menolak model ID kosong & budget tidak valid', async () => {
    vi.mocked(AIProvidersList).mockResolvedValue([provider('p1', 'OpenAI')])
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-action="ai-add-model"]').trigger('click')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain(id.settings.ai.modelIdRequired)
    expect(AIModelCreate).not.toHaveBeenCalled()

    await wrapper.find('#ai-model-id').setValue('gpt-x')
    await wrapper.find('#ai-model-context-budget').setValue('0')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').text()).toContain(id.settings.ai.modelBudgetInvalid)
  })

  it('edit dan hapus model', async () => {
    const p1 = provider('p1', 'OpenAI')
    const m1 = model('m1', 'p1', 'gpt-x', { displayName: 'GPT X' })
    vi.mocked(AIProvidersList).mockResolvedValue([p1])
    vi.mocked(AIModelsList).mockResolvedValue([m1])
    vi.mocked(AIModelUpdate).mockResolvedValue(m1)
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-model-row-id="m1"] [data-action="ai-edit-model"]').trigger('click')
    expect((wrapper.find('#ai-model-id').element as HTMLInputElement).value).toBe('gpt-x')
    await wrapper.find('#ai-model-display-name').setValue('GPT X Baru')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()
    expect(AIModelUpdate).toHaveBeenCalledWith(
      'm1',
      expect.objectContaining({ providerId: 'p1', modelId: 'gpt-x', displayName: 'GPT X Baru', contextBudget: 16000 }),
    )

    await wrapper.find('[data-model-row-id="m1"] [data-action="ai-delete-model"]').trigger('click')
    await wrapper.find('[data-action="ai-confirm-action"]').trigger('click')
    await flushPromises()
    expect(AIModelDelete).toHaveBeenCalledWith('m1')
  })

  it('mengganti model default proyek memanggil binding project_settings', async () => {
    const p1 = provider('p1', 'OpenAI')
    const m1 = model('m1', 'p1', 'gpt-x')
    const m2 = model('m2', 'p1', 'gpt-y')
    vi.mocked(AIProvidersList).mockResolvedValue([p1])
    vi.mocked(AIModelsList).mockResolvedValue([m1, m2])
    const { wrapper } = await mountPanel()

    await wrapper.find('#ai-default-model').setValue('m2')
    await flushPromises()

    expect(AIProjectDefaultModelSet).toHaveBeenCalledWith('proj-1', 'm2')
    expect(wrapper.text()).toContain(id.settings.ai.defaultSaved)
  })

  it('tanpa proyek aktif menampilkan pesan jujur', async () => {
    vi.mocked(AIProvidersList).mockResolvedValue([provider('p1', 'OpenAI')])
    const { wrapper } = await mountPanel({ activeProject: false })
    expect(wrapper.text()).toContain(id.settings.ai.defaultNoProject)
    expect(AIProjectDefaultModelGet).not.toHaveBeenCalled()
  })

  it('error pemuatan menampilkan pesan dan tombol coba lagi', async () => {
    vi.mocked(AIProvidersList)
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'database terkunci' }))
      .mockResolvedValueOnce([provider('p1', 'OpenAI')])
    const { wrapper } = await mountPanel()

    expect(wrapper.text()).toContain(id.settings.ai.loadError)
    expect(wrapper.text()).toContain('database terkunci')

    const retry = wrapper.findAll('button').find((b) => b.text().includes(id.common.retry))
    expect(retry).toBeDefined()
    await retry!.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('OpenAI')
  })

  it('menu bahasa Inggris memakai katalog en', async () => {
    setI18nLocale('en')
    const { wrapper } = await mountPanel()
    expect(wrapper.text()).toContain('No AI providers yet')
    expect(wrapper.text()).toContain('Add Provider')
  })
})

describe('AiSettingsPanel test connection states', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.resetAllMocks()
    vi.mocked(AIProvidersList).mockResolvedValue([])
    vi.mocked(AIModelsList).mockResolvedValue([])
    vi.mocked(AIProjectDefaultModelGet).mockResolvedValue({
      set: false,
      model: model('m0', 'p0', 'x'),
    } as unknown as ai.ProjectDefaultModel)
  })

  it('menampilkan error binding saat Test Connection gagal dipanggil, bukan sukses palsu', async () => {
    vi.mocked(AIProvidersList).mockResolvedValue([provider('p1', 'OpenAI')])
    vi.mocked(AIProviderTest).mockRejectedValue(
      JSON.stringify({ code: 'MF-AI-404', message: 'Provider AI tidak ditemukan.' }),
    )
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-provider-id="p1"] [data-action="ai-test-provider"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('Provider AI tidak ditemukan.')
    expect(wrapper.text()).not.toContain(id.settings.ai.healthOk)
    expect(wrapper.text()).toContain(id.settings.ai.healthNever)
  })

  it('hasil test lama hilang setelah provider diubah dan backend mereset health', async () => {
    const untested = provider('p1', 'OpenAI')
    const tested = provider('p1', 'OpenAI', {
      lastTestedAt: '2026-01-01T01:00:00Z',
      health: { ok: true, message: 'Koneksi berhasil.', latencyMs: 35, testedAt: '2026-01-01T01:00:00Z' },
    })
    const afterEdit = provider('p1', 'OpenAI Baru')
    vi.mocked(AIProvidersList).mockResolvedValueOnce([untested]).mockResolvedValue([tested])
    vi.mocked(AIProviderTest).mockResolvedValue({
      ok: true,
      code: '',
      message: 'Koneksi berhasil.',
      latencyMs: 35,
      testedAt: '2026-01-01T01:00:00Z',
    } as unknown as ai.TestResult)
    vi.mocked(AIProviderUpdate).mockResolvedValue(afterEdit)
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-provider-id="p1"] [data-action="ai-test-provider"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain(id.settings.ai.healthOk)

    vi.mocked(AIProvidersList).mockResolvedValue([afterEdit])
    await wrapper.find('[data-provider-id="p1"] [data-action="ai-edit-provider"]').trigger('click')
    await wrapper.find('#ai-provider-name').setValue('OpenAI Baru')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(wrapper.text()).toContain('OpenAI Baru')
    expect(wrapper.text()).not.toContain(id.settings.ai.healthOk)
    expect(wrapper.text()).toContain(id.settings.ai.healthNever)
  })
})

describe('AiSettingsPanel OpenCode provider', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.resetAllMocks()
    vi.mocked(AIProvidersList).mockResolvedValue([])
    vi.mocked(AIModelsList).mockResolvedValue([])
    vi.mocked(AIProjectDefaultModelGet).mockResolvedValue({
      set: false,
      model: model('m0', 'p0', 'x'),
    } as unknown as ai.ProjectDefaultModel)
  })

  it('menampilkan opsi OpenCode, hint, placeholder base URL, dan membuat provider kind opencode', async () => {
    const created = provider('p1', 'OpenCode Console', { kind: 'opencode', baseUrl: '' })
    vi.mocked(AIProviderCreate).mockResolvedValue(created)
    vi.mocked(AIProvidersList).mockResolvedValueOnce([]).mockResolvedValue([created])
    const { wrapper } = await mountPanel()

    await wrapper.find('[data-action="ai-add-provider"]').trigger('click')
    const select = wrapper.find('#ai-provider-kind')
    expect(select.text()).toContain(id.settings.ai.kindOpenCode)
    expect(wrapper.find('[data-opencode-hint]').exists()).toBe(false)

    await select.setValue('opencode')
    expect(wrapper.find('[data-opencode-hint]').text()).toContain('Bearer')
    expect(wrapper.find('#ai-provider-base-url').attributes('placeholder')).toBe(
      id.settings.ai.openCodeBaseUrlPlaceholder,
    )

    await wrapper.find('#ai-provider-name').setValue('OpenCode Console')
    await wrapper.find('#ai-provider-api-key').setValue('oc-key-123')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(AIProviderCreate).toHaveBeenCalledWith({
      kind: 'opencode',
      name: 'OpenCode Console',
      baseUrl: '',
      apiKey: 'oc-key-123',
      clearKey: false,
      extra: {},
    })
    expect(wrapper.text()).toContain('OpenCode Console')
    expect(wrapper.text()).toContain('OpenCode (Console)')
  })
})
