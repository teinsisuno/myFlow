import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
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
import { call, toApiError } from '../lib/api'

/** Input form provider; API key hanya dikirim satu arah ke backend. */
export interface ProviderFormInput {
  kind: string
  name: string
  baseUrl: string
  apiKey: string
  clearKey: boolean
  extra: Record<string, unknown>
}

/** Input form model. */
export interface ModelFormInput {
  providerId: string
  modelId: string
  displayName: string
  contextBudget: number
  maxOutputTokens: number
  supportsJsonSchema: boolean
  cost: Record<string, unknown>
}

export const useAiStore = defineStore('ai', () => {
  const providers = ref<ai.Provider[]>([])
  const models = ref<ai.Model[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref<string | null>(null)

  const testingId = ref<string | null>(null)
  const testResults = ref<Record<string, ai.TestResult>>({})
  const testErrors = ref<Record<string, string>>({})
  const remoteModels = ref<Record<string, ai.ProviderModel[]>>({})
  const remoteModelsLoading = ref<Record<string, boolean>>({})
  const remoteModelsError = ref<Record<string, string>>({})

  const modelsByProvider = computed(() => {
    const map: Record<string, ai.Model[]> = {}
    for (const model of models.value) {
      const key = model.providerId
      if (!map[key]) map[key] = []
      map[key].push(model)
    }
    return map
  })

  async function load(force = false): Promise<void> {
    if (loaded.value && !force) return
    loading.value = true
    error.value = null
    try {
      const [providerList, modelList] = await Promise.all([
        call(AIProvidersList),
        call(AIModelsList, ''),
      ])
      providers.value = Array.isArray(providerList) ? providerList : []
      models.value = Array.isArray(modelList) ? modelList : []
      loaded.value = true
    } catch (e) {
      error.value = toApiError(e).message
    } finally {
      loading.value = false
    }
  }

  async function reloadProviders(): Promise<void> {
    const list = await call(AIProvidersList)
    providers.value = Array.isArray(list) ? list : []
  }

  async function reloadModels(): Promise<void> {
    const list = await call(AIModelsList, '')
    models.value = Array.isArray(list) ? list : []
  }

  async function createProvider(input: ProviderFormInput): Promise<ai.Provider> {
    const created = await call(AIProviderCreate, input as unknown as ai.ProviderInput)
    await Promise.all([reloadProviders(), reloadModels()])
    return created
  }

  async function updateProvider(id: string, input: ProviderFormInput): Promise<ai.Provider> {
    const updated = await call(AIProviderUpdate, id, input as unknown as ai.ProviderInput)
    delete testResults.value[id]
    delete testErrors.value[id]
    await Promise.all([reloadProviders(), reloadModels()])
    return updated
  }

  async function deleteProvider(id: string): Promise<void> {
    await call(AIProviderDelete, id)
    delete testResults.value[id]
    delete testErrors.value[id]
    delete remoteModels.value[id]
    delete remoteModelsError.value[id]
    await Promise.all([reloadProviders(), reloadModels()])
  }

  async function clearProviderKey(id: string): Promise<ai.Provider> {
    const updated = await call(AIProviderClearKey, id)
    delete testResults.value[id]
    delete testErrors.value[id]
    await reloadProviders()
    return updated
  }

  async function testProvider(id: string): Promise<ai.TestResult> {
    const previous = testingId.value
    testingId.value = id
    try {
      const result = await call(AIProviderTest, id)
      testResults.value = { ...testResults.value, [id]: result }
      const remainingErrors = { ...testErrors.value }
      delete remainingErrors[id]
      testErrors.value = remainingErrors
      await reloadProviders()
      return result
    } catch (e) {
      testErrors.value = { ...testErrors.value, [id]: toApiError(e).message }
      throw e
    } finally {
      if (testingId.value === id) {
        testingId.value = previous && previous !== id ? previous : null
      }
    }
  }

  async function fetchProviderModels(id: string): Promise<ai.ProviderModel[]> {
    remoteModelsLoading.value = { ...remoteModelsLoading.value, [id]: true }
    remoteModelsError.value = { ...remoteModelsError.value, [id]: '' }
    try {
      const list = await call(AIProviderModels, id)
      const normalized = Array.isArray(list) ? list : []
      remoteModels.value = { ...remoteModels.value, [id]: normalized }
      return normalized
    } catch (e) {
      remoteModelsError.value = { ...remoteModelsError.value, [id]: toApiError(e).message }
      throw e
    } finally {
      remoteModelsLoading.value = { ...remoteModelsLoading.value, [id]: false }
    }
  }

  async function createModel(input: ModelFormInput): Promise<ai.Model> {
    const created = await call(AIModelCreate, input as unknown as ai.ModelInput)
    await reloadModels()
    return created
  }

  async function updateModel(id: string, input: ModelFormInput): Promise<ai.Model> {
    const updated = await call(AIModelUpdate, id, input as unknown as ai.ModelInput)
    await reloadModels()
    return updated
  }

  async function deleteModel(id: string): Promise<void> {
    await call(AIModelDelete, id)
    await reloadModels()
  }

  async function getProjectDefaultModel(projectId: string): Promise<ai.Model | null> {
    const res = await call(AIProjectDefaultModelGet, projectId)
    if (res && res.set) return res.model
    return null
  }

  async function setProjectDefaultModel(projectId: string, modelId: string): Promise<void> {
    await call(AIProjectDefaultModelSet, projectId, modelId)
  }

  /** Membersihkan state saat logout. */
  function reset(): void {
    providers.value = []
    models.value = []
    loading.value = false
    loaded.value = false
    error.value = null
    testingId.value = null
    testResults.value = {}
    testErrors.value = {}
    remoteModels.value = {}
    remoteModelsLoading.value = {}
    remoteModelsError.value = {}
  }

  return {
    providers,
    models,
    loading,
    loaded,
    error,
    testingId,
    testResults,
    testErrors,
    remoteModels,
    remoteModelsLoading,
    remoteModelsError,
    modelsByProvider,
    load,
    reloadProviders,
    reloadModels,
    createProvider,
    updateProvider,
    deleteProvider,
    clearProviderKey,
    testProvider,
    fetchProviderModels,
    createModel,
    updateModel,
    deleteModel,
    getProjectDefaultModel,
    setProjectDefaultModel,
    reset,
  }
})
