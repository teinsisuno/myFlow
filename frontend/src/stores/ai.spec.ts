import { beforeEach, describe, expect, it, vi } from 'vitest'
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
} from '../../wailsjs/go/main/App'
import type { ai } from '../../wailsjs/go/models'
import { useAiStore } from './ai'

vi.mock('../../wailsjs/go/main/App', () => ({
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

function model(id: string, providerId: string, modelId: string): ai.Model {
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
  } as unknown as ai.Model
}

describe('useAiStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
    vi.mocked(AIProvidersList).mockResolvedValue([])
    vi.mocked(AIModelsList).mockResolvedValue([])
  })

  it('load memuat provider & model sekali dan mendukung force reload', async () => {
    const p = provider('p1', 'OpenAI')
    const m = model('m1', 'p1', 'gpt-x')
    vi.mocked(AIProvidersList).mockResolvedValue([p])
    vi.mocked(AIModelsList).mockResolvedValue([m])
    const store = useAiStore()

    await store.load()
    expect(store.loaded).toBe(true)
    expect(store.loading).toBe(false)
    expect(store.providers).toHaveLength(1)
    expect(store.models).toHaveLength(1)
    expect(store.modelsByProvider.p1).toHaveLength(1)

    vi.mocked(AIProvidersList).mockClear()
    await store.load()
    expect(AIProvidersList).not.toHaveBeenCalled()

    await store.load(true)
    expect(AIProvidersList).toHaveBeenCalledTimes(1)
  })

  it('load menyimpan pesan error yang terbaca', async () => {
    vi.mocked(AIProvidersList).mockRejectedValue(
      JSON.stringify({ code: 'MF-DB-500', message: 'database gagal dibaca' }),
    )
    const store = useAiStore()
    await store.load()
    expect(store.loaded).toBe(false)
    expect(store.loading).toBe(false)
    expect(store.error).toContain('database gagal dibaca')
  })

  it('create/update/delete provider memanggil binding dan memuat ulang daftar', async () => {
    const created = provider('p1', 'OpenAI')
    vi.mocked(AIProviderCreate).mockResolvedValue(created)
    vi.mocked(AIProvidersList).mockResolvedValue([created])
    vi.mocked(AIProviderUpdate).mockResolvedValue(provider('p1', 'OpenAI Baru'))
    vi.mocked(AIProviderDelete).mockResolvedValue(undefined)
    const store = useAiStore()

    const input = {
      kind: 'openai',
      name: 'OpenAI',
      baseUrl: '',
      apiKey: 'sk-rahasia',
      clearKey: false,
      extra: {},
    }
    await store.createProvider(input)
    expect(AIProviderCreate).toHaveBeenCalledWith(input)
    expect(store.providers).toHaveLength(1)

    await store.updateProvider('p1', input)
    expect(AIProviderUpdate).toHaveBeenCalledWith('p1', input)

    await store.deleteProvider('p1')
    expect(AIProviderDelete).toHaveBeenCalledWith('p1')
  })

  it('clearProviderKey & testProvider memperbarui provider dan hasil test', async () => {
    let resolveTest!: (value: ai.TestResult) => void
    const pending = new Promise<ai.TestResult>((resolve) => {
      resolveTest = resolve
    })
    const cleared = provider('p1', 'OpenAI', { hasKey: false })
    const tested = provider('p1', 'OpenAI', {
      hasKey: false,
      lastTestedAt: '2026-01-01T01:00:00Z',
      health: { ok: true, message: 'Koneksi berhasil.', latencyMs: 42, testedAt: '2026-01-01T01:00:00Z' },
    })
    vi.mocked(AIProviderClearKey).mockResolvedValue(cleared)
    vi.mocked(AIProviderTest).mockReturnValue(pending)
    vi.mocked(AIProvidersList).mockResolvedValueOnce([cleared]).mockResolvedValueOnce([tested])
    const store = useAiStore()

    await store.clearProviderKey('p1')
    expect(AIProviderClearKey).toHaveBeenCalledWith('p1')
    expect(store.providers[0].hasKey).toBe(false)

    const promise = store.testProvider('p1')
    expect(store.testingId).toBe('p1')
    resolveTest({
      ok: true,
      code: '',
      message: 'Koneksi berhasil.',
      latencyMs: 42,
      testedAt: '2026-01-01T01:00:00Z',
    } as unknown as ai.TestResult)
    const result = await promise
    expect(result.ok).toBe(true)
    expect(store.testingId).toBeNull()
    expect(store.testResults.p1.ok).toBe(true)
    expect(store.providers[0].health.ok).toBe(true)
  })

  it('fetchProviderModels menyimpan daftar model remote dan error terpisah', async () => {
    vi.mocked(AIProviderModels).mockResolvedValueOnce([
      { id: 'model-a', name: 'model-a' },
      { id: 'model-b', name: 'model-b' },
    ] as unknown as ai.ProviderModel[])
    const store = useAiStore()

    await store.fetchProviderModels('p1')
    expect(store.remoteModels.p1.map((m) => m.id)).toEqual(['model-a', 'model-b'])
    expect(store.remoteModelsLoading.p1).toBe(false)
    expect(store.remoteModelsError.p1).toBe('')

    vi.mocked(AIProviderModels).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-AI-404', message: 'Provider ini tidak menyediakan daftar model.' }),
    )
    await expect(store.fetchProviderModels('p2')).rejects.toBeTruthy()
    expect(store.remoteModelsError.p2).toContain('tidak menyediakan daftar model')
  })

  it('CRUD model dan model default proyek', async () => {
    const m = model('m1', 'p1', 'gpt-x')
    vi.mocked(AIModelCreate).mockResolvedValue(m)
    vi.mocked(AIModelUpdate).mockResolvedValue(m)
    vi.mocked(AIModelDelete).mockResolvedValue(undefined)
    vi.mocked(AIModelsList).mockResolvedValue([m])
    vi.mocked(AIProjectDefaultModelGet).mockResolvedValueOnce({
      set: true,
      model: m,
    } as unknown as ai.ProjectDefaultModel).mockResolvedValueOnce({
      set: false,
      model: m,
    } as unknown as ai.ProjectDefaultModel)
    vi.mocked(AIProjectDefaultModelSet).mockResolvedValue(undefined)
    const store = useAiStore()

    const input = {
      providerId: 'p1',
      modelId: 'gpt-x',
      displayName: 'GPT X',
      contextBudget: 16000,
      maxOutputTokens: 4096,
      supportsJsonSchema: true,
      cost: {},
    }
    await store.createModel(input)
    expect(AIModelCreate).toHaveBeenCalledWith(input)
    expect(store.models).toHaveLength(1)

    await store.updateModel('m1', input)
    expect(AIModelUpdate).toHaveBeenCalledWith('m1', input)

    await store.deleteModel('m1')
    expect(AIModelDelete).toHaveBeenCalledWith('m1')

    expect((await store.getProjectDefaultModel('proj'))?.id).toBe('m1')
    expect(await store.getProjectDefaultModel('proj')).toBeNull()
    await store.setProjectDefaultModel('proj', 'm1')
    expect(AIProjectDefaultModelSet).toHaveBeenCalledWith('proj', 'm1')
  })

  it('reset membersihkan seluruh state', async () => {
    vi.mocked(AIProvidersList).mockResolvedValue([provider('p1', 'OpenAI')])
    const store = useAiStore()
    await store.load()
    store.reset()
    expect(store.providers).toEqual([])
    expect(store.models).toEqual([])
    expect(store.loaded).toBe(false)
    expect(store.error).toBeNull()
    expect(store.testResults).toEqual({})
  })
})

describe('useAiStore test result lifecycle', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
    vi.mocked(AIProvidersList).mockResolvedValue([])
    vi.mocked(AIModelsList).mockResolvedValue([])
  })

  it('menghapus hasil test lama saat provider diubah/di-clear dan mencatat error binding', async () => {
    const p1 = provider('p1', 'OpenAI')
    vi.mocked(AIProvidersList).mockResolvedValue([p1])
    vi.mocked(AIProviderTest).mockResolvedValue({
      ok: true,
      code: '',
      message: 'Koneksi berhasil.',
      latencyMs: 10,
      testedAt: '2026-01-01T00:00:00Z',
    } as unknown as ai.TestResult)
    const store = useAiStore()
    await store.testProvider('p1')
    expect(store.testResults.p1?.ok).toBe(true)

    vi.mocked(AIProviderUpdate).mockResolvedValue(p1)
    await store.updateProvider('p1', {
      kind: 'openai',
      name: 'OpenAI',
      baseUrl: 'https://contoh',
      apiKey: '',
      clearKey: false,
      extra: {},
    })
    expect(store.testResults.p1).toBeUndefined()

    await store.testProvider('p1')
    vi.mocked(AIProviderClearKey).mockResolvedValue(p1)
    await store.clearProviderKey('p1')
    expect(store.testResults.p1).toBeUndefined()

    vi.mocked(AIProviderTest).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-AI-404', message: 'Provider AI tidak ditemukan.' }),
    )
    await expect(store.testProvider('p1')).rejects.toBeTruthy()
    expect(store.testErrors.p1).toContain('tidak ditemukan')
    expect(store.testingId).toBeNull()
  })
})
