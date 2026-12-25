<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { ai } from '../../../wailsjs/go/models'
import { toApiError } from '../../lib/api'
import { t } from '../../i18n'
import {
  useAiStore,
  type ModelFormInput,
  type ProviderFormInput,
} from '../../stores/ai'
import { useProjectStore } from '../../stores/project'
import ModalDialog from '../common/ModalDialog.vue'
import EmptyState from '../common/EmptyState.vue'

const PROVIDER_KINDS = [
  'openai',
  'anthropic',
  'deepseek',
  'openrouter',
  'opencode',
  'ollama',
  'openai_compatible',
] as const

const KIND_LABEL_KEYS: Record<string, string> = {
  openai: 'settings.ai.kindOpenai',
  anthropic: 'settings.ai.kindAnthropic',
  deepseek: 'settings.ai.kindDeepseek',
  openrouter: 'settings.ai.kindOpenrouter',
  opencode: 'settings.ai.kindOpenCode',
  ollama: 'settings.ai.kindOllama',
  openai_compatible: 'settings.ai.kindOpenaiCompatible',
}

type ConfirmType = 'deleteProvider' | 'clearKey' | 'deleteModel'

interface ConfirmState {
  type: ConfirmType
  id: string
  name: string
}

const store = useAiStore()
const projectStore = useProjectStore()

const activeProjectId = computed(() => projectStore.activeProject?.id ?? null)

function kindLabel(kind: string): string {
  const key = KIND_LABEL_KEYS[kind]
  return key ? t(key) : kind
}

function providerName(id: string): string {
  const p = store.providers.find((item) => item.id === id)
  return p ? p.name : id
}

function formatTime(iso: string): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  try {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'short' }).format(date)
  } catch {
    return iso
  }
}

interface HealthInfo {
  ok: boolean
  message: string
  latencyMs: number
  testedAt: string
}

function healthInfo(p: ai.Provider): HealthInfo | null {
  const fresh = store.testResults[p.id]
  if (fresh) {
    return { ok: fresh.ok, message: fresh.message, latencyMs: fresh.latencyMs, testedAt: fresh.testedAt }
  }
  if (p.lastTestedAt || p.health?.testedAt) {
    return {
      ok: p.health.ok,
      message: p.health.message,
      latencyMs: p.health.latencyMs,
      testedAt: p.health.testedAt || p.lastTestedAt,
    }
  }
  return null
}

// --- Provider form ---
const providerModalOpen = ref(false)
const editingProvider = ref<ai.Provider | null>(null)
const pKind = ref<string>('openai')
const pName = ref('')
const pBaseUrl = ref('')
const pApiKey = ref('')
const providerSaving = ref(false)
const providerFormError = ref<string | null>(null)

const providerFormTitle = computed(() =>
  editingProvider.value ? t('settings.ai.providerFormEditTitle') : t('settings.ai.providerFormCreateTitle'),
)
const providerKeyPlaceholder = computed(() =>
  editingProvider.value?.hasKey ? t('settings.ai.apiKeyPlaceholderSaved') : t('settings.ai.apiKeyPlaceholderNew'),
)
const providerSubmitLabel = computed(() =>
  providerSaving.value ? t('settings.ai.providerFormSaving') : t('settings.ai.providerFormSubmit'),
)
const providerBaseUrlPlaceholder = computed(() =>
  pKind.value === 'opencode' ? t('settings.ai.openCodeBaseUrlPlaceholder') : t('settings.ai.baseUrlDefault'),
)

function openCreateProvider() {
  editingProvider.value = null
  pKind.value = 'openai'
  pName.value = ''
  pBaseUrl.value = ''
  pApiKey.value = ''
  providerFormError.value = null
  providerModalOpen.value = true
}

function openEditProvider(provider: ai.Provider) {
  editingProvider.value = provider
  pKind.value = provider.kind
  pName.value = provider.name
  pBaseUrl.value = provider.baseUrl ?? ''
  pApiKey.value = ''
  providerFormError.value = null
  providerModalOpen.value = true
}

async function submitProvider() {
  if (providerSaving.value) return
  providerFormError.value = null
  const kind = pKind.value.trim()
  const name = pName.value.trim()
  const baseUrl = pBaseUrl.value.trim()
  const apiKey = pApiKey.value.trim()
  if (!kind) {
    providerFormError.value = t('settings.ai.providerKindRequired')
    return
  }
  if (!name) {
    providerFormError.value = t('settings.ai.providerNameRequired')
    return
  }
  if (kind === 'openai_compatible' && !baseUrl) {
    providerFormError.value = t('settings.ai.providerBaseUrlRequired')
    return
  }
  if (baseUrl && !/^https?:\/\//i.test(baseUrl)) {
    providerFormError.value = t('settings.ai.providerBaseUrlInvalid')
    return
  }
  providerSaving.value = true
  try {
    const input: ProviderFormInput = {
      kind,
      name,
      baseUrl,
      apiKey,
      clearKey: false,
      extra: editingProvider.value?.extra ?? {},
    }
    if (editingProvider.value) {
      await store.updateProvider(editingProvider.value.id, input)
    } else {
      await store.createProvider(input)
    }
    providerModalOpen.value = false
  } catch (e) {
    providerFormError.value = toApiError(e).message
  } finally {
    providerSaving.value = false
  }
}

// --- Provider actions ---
async function runProviderTest(providerId: string) {
  try {
    await store.testProvider(providerId)
  } catch {
    // Pesan error binding sudah dicatat store.testErrors dan ditampilkan di kartu provider.
  }
}

const remoteOpenId = ref<string | null>(null)

async function toggleRemoteModels(provider: ai.Provider) {
  if (remoteOpenId.value === provider.id) {
    remoteOpenId.value = null
    return
  }
  remoteOpenId.value = provider.id
  if (!store.remoteModels[provider.id]) {
    try {
      await store.fetchProviderModels(provider.id)
    } catch {
      // pesan error tersimpan di store.remoteModelsError
    }
  }
}

function remoteModelsFor(providerId: string): ai.ProviderModel[] {
  return store.remoteModels[providerId] ?? []
}

function isRemoteAdded(providerId: string, modelId: string): boolean {
  return store.models.some((m) => m.providerId === providerId && m.modelId === modelId)
}

// --- Model form ---
const modelModalOpen = ref(false)
const editingModel = ref<ai.Model | null>(null)
const mProviderId = ref('')
const mModelId = ref('')
const mDisplayName = ref('')
const mContextBudget = ref<number | string>(16000)
const mMaxOutputTokens = ref<number | string>(4096)
const mSupportsJsonSchema = ref(false)
const modelSaving = ref(false)
const modelFormError = ref<string | null>(null)

const modelFormTitle = computed(() =>
  editingModel.value ? t('settings.ai.modelFormEditTitle') : t('settings.ai.modelFormCreateTitle'),
)
const modelSubmitLabel = computed(() =>
  modelSaving.value ? t('settings.ai.modelFormSaving') : t('settings.ai.modelFormSubmit'),
)

function openCreateModel(providerId?: string, modelId?: string) {
  editingModel.value = null
  mProviderId.value = providerId ?? store.providers[0]?.id ?? ''
  mModelId.value = modelId ?? ''
  mDisplayName.value = ''
  mContextBudget.value = 16000
  mMaxOutputTokens.value = 4096
  mSupportsJsonSchema.value = false
  modelFormError.value = null
  modelModalOpen.value = true
}

function openEditModel(model: ai.Model) {
  editingModel.value = model
  mProviderId.value = model.providerId
  mModelId.value = model.modelId
  mDisplayName.value = model.displayName ?? ''
  mContextBudget.value = model.contextBudget
  mMaxOutputTokens.value = model.maxOutputTokens
  mSupportsJsonSchema.value = model.supportsJsonSchema
  modelFormError.value = null
  modelModalOpen.value = true
}

async function submitModel() {
  if (modelSaving.value) return
  modelFormError.value = null
  const providerId = mProviderId.value.trim()
  const modelId = mModelId.value.trim()
  if (!providerId) {
    modelFormError.value = t('settings.ai.modelProviderRequired')
    return
  }
  if (!modelId) {
    modelFormError.value = t('settings.ai.modelIdRequired')
    return
  }
  const contextBudget = Number(mContextBudget.value)
  if (!Number.isFinite(contextBudget) || contextBudget <= 0) {
    modelFormError.value = t('settings.ai.modelBudgetInvalid')
    return
  }
  const maxOutputTokens = Number(mMaxOutputTokens.value)
  if (!Number.isFinite(maxOutputTokens) || maxOutputTokens <= 0) {
    modelFormError.value = t('settings.ai.modelOutputInvalid')
    return
  }
  modelSaving.value = true
  try {
    const input: ModelFormInput = {
      providerId,
      modelId,
      displayName: mDisplayName.value.trim(),
      contextBudget,
      maxOutputTokens,
      supportsJsonSchema: mSupportsJsonSchema.value,
      cost: editingModel.value?.cost ?? {},
    }
    if (editingModel.value) {
      await store.updateModel(editingModel.value.id, input)
    } else {
      await store.createModel(input)
    }
    modelModalOpen.value = false
    await loadDefaultModel(activeProjectId.value)
  } catch (e) {
    modelFormError.value = toApiError(e).message
  } finally {
    modelSaving.value = false
  }
}

// --- Confirm dialog ---
const confirmState = ref<ConfirmState | null>(null)
const confirmBusy = ref(false)
const confirmError = ref<string | null>(null)

const confirmTitle = computed(() => {
  const c = confirmState.value
  if (!c) return ''
  if (c.type === 'deleteProvider') return t('settings.ai.deleteTitle')
  if (c.type === 'clearKey') return t('settings.ai.clearKeyTitle')
  return t('settings.ai.modelDeleteTitle')
})
const confirmBody = computed(() => {
  const c = confirmState.value
  if (!c) return ''
  if (c.type === 'deleteProvider') return t('settings.ai.deleteConfirm', { name: c.name })
  if (c.type === 'clearKey') return t('settings.ai.clearKeyConfirm', { name: c.name })
  return t('settings.ai.modelDeleteConfirm', { name: c.name })
})
const confirmButtonLabel = computed(() => {
  const c = confirmState.value
  if (!c) return t('common.cancel')
  if (c.type === 'clearKey') return t('settings.ai.clearKeyConfirmButton')
  if (c.type === 'deleteProvider') return t('settings.ai.deleteConfirmButton')
  return t('settings.ai.modelDeleteConfirmButton')
})

function askDeleteProvider(provider: ai.Provider) {
  confirmError.value = null
  confirmState.value = { type: 'deleteProvider', id: provider.id, name: provider.name }
}

function askClearKey(provider: ai.Provider) {
  confirmError.value = null
  confirmState.value = { type: 'clearKey', id: provider.id, name: provider.name }
}

function askDeleteModel(model: ai.Model) {
  confirmError.value = null
  confirmState.value = {
    type: 'deleteModel',
    id: model.id,
    name: model.displayName || model.modelId,
  }
}

async function runConfirm() {
  const c = confirmState.value
  if (!c || confirmBusy.value) return
  confirmBusy.value = true
  confirmError.value = null
  try {
    if (c.type === 'deleteProvider') {
      await store.deleteProvider(c.id)
      if (remoteOpenId.value === c.id) remoteOpenId.value = null
    } else if (c.type === 'clearKey') {
      await store.clearProviderKey(c.id)
    } else {
      await store.deleteModel(c.id)
    }
    confirmState.value = null
    await loadDefaultModel(activeProjectId.value)
  } catch (e) {
    confirmError.value = toApiError(e).message
  } finally {
    confirmBusy.value = false
  }
}

// --- Default model per proyek ---
const defaultModelId = ref('')
const defaultLoading = ref(false)
const defaultSaving = ref(false)
const defaultError = ref<string | null>(null)
const defaultSaved = ref(false)
let defaultRequestSeq = 0

async function loadDefaultModel(projectId: string | null) {
  const token = ++defaultRequestSeq
  defaultSaved.value = false
  defaultError.value = null
  if (!projectId) {
    defaultModelId.value = ''
    defaultLoading.value = false
    return
  }
  defaultLoading.value = true
  try {
    const model = await store.getProjectDefaultModel(projectId)
    if (token !== defaultRequestSeq) return
    defaultModelId.value = model ? model.id : ''
  } catch (e) {
    if (token !== defaultRequestSeq) return
    defaultModelId.value = ''
    defaultError.value = toApiError(e).message || t('settings.ai.defaultLoadError')
  } finally {
    if (token === defaultRequestSeq) defaultLoading.value = false
  }
}

async function onDefaultModelChange() {
  const projectId = activeProjectId.value
  if (!projectId || defaultSaving.value) return
  defaultSaving.value = true
  defaultError.value = null
  defaultSaved.value = false
  try {
    await store.setProjectDefaultModel(projectId, defaultModelId.value)
    if (activeProjectId.value === projectId) defaultSaved.value = true
  } catch (e) {
    defaultError.value = toApiError(e).message
    await loadDefaultModel(projectId)
  } finally {
    defaultSaving.value = false
  }
}

watch(
  activeProjectId,
  (id) => {
    void loadDefaultModel(id)
  },
  { immediate: true },
)

onMounted(() => {
  void store.load()
})
</script>

<template>
  <div role="tabpanel" :aria-label="t('settings.ai.title')" class="flex max-w-4xl flex-col gap-6">
    <p v-if="store.loading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('settings.ai.loading') }}
    </p>

    <div v-else-if="store.error" class="rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('settings.ai.loadError') }}</p>
      <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ store.error }}</p>
      <button
        type="button"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="store.load(true)"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else>
      <!-- Providers -->
      <section aria-labelledby="ai-providers-title" class="flex flex-col gap-3">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 id="ai-providers-title" class="text-[15px] font-semibold text-mf-text">
              {{ t('settings.ai.providersTitle') }}
            </h3>
            <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.ai.providersDesc') }}</p>
          </div>
          <button
            type="button"
            data-action="ai-add-provider"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
            @click="openCreateProvider"
          >
            <i class="bx bx-plus" aria-hidden="true"></i>
            {{ t('settings.ai.addProvider') }}
          </button>
        </div>

        <EmptyState
          v-if="store.providers.length === 0"
          icon="bx-chip"
          :title="t('settings.ai.emptyTitle')"
          :description="t('settings.ai.emptyDesc')"
        />

        <ul v-else class="flex flex-col gap-3">
          <li
            v-for="provider in store.providers"
            :key="provider.id"
            :data-provider-id="provider.id"
            class="rounded-lg border border-mf-border bg-mf-surface p-4"
          >
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <h4 class="text-[14px] font-semibold text-mf-text">{{ provider.name }}</h4>
                  <span class="rounded-md bg-mf-app px-2 py-0.5 text-[11px] font-medium text-mf-muted">
                    {{ kindLabel(provider.kind) }}
                  </span>
                  <span
                    class="rounded-md px-2 py-0.5 text-[11px] font-medium"
                    :class="
                      provider.hasKey
                        ? 'bg-mf-success/15 text-mf-success'
                        : 'bg-mf-app text-mf-muted'
                    "
                  >
                    {{ provider.hasKey ? t('settings.ai.hasKey') : t('settings.ai.noKey') }}
                  </span>
                </div>
                <p class="mt-1 break-all font-mono text-[12px] text-mf-muted">
                  {{ provider.baseUrl || t('settings.ai.baseUrlDefault') }}
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-1.5">
                <button
                  type="button"
                  data-action="ai-test-provider"
                  class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
                  :disabled="store.testingId !== null"
                  @click="runProviderTest(provider.id)"
                >
                  <i
                    class="bx text-sm"
                    :class="store.testingId === provider.id ? 'bx-loader-alt bx-spin' : 'bx-plug'"
                    aria-hidden="true"
                  ></i>
                  {{ store.testingId === provider.id ? t('settings.ai.testing') : t('settings.ai.test') }}
                </button>
                <button
                  type="button"
                  data-action="ai-remote-models"
                  class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app"
                  @click="toggleRemoteModels(provider)"
                >
                  <i class="bx bx-list-ul text-sm" aria-hidden="true"></i>
                  {{ remoteOpenId === provider.id ? t('settings.ai.remoteModelsHide') : t('settings.ai.remoteModelsShow') }}
                </button>
                <button
                  type="button"
                  data-action="ai-edit-provider"
                  class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app"
                  @click="openEditProvider(provider)"
                >
                  {{ t('settings.ai.edit') }}
                </button>
                <button
                  v-if="provider.hasKey"
                  type="button"
                  data-action="ai-clear-key"
                  class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app"
                  @click="askClearKey(provider)"
                >
                  {{ t('settings.ai.clearKey') }}
                </button>
                <button
                  type="button"
                  data-action="ai-delete-provider"
                  class="rounded-md border border-mf-danger/40 px-2.5 py-1 text-[12px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10"
                  @click="askDeleteProvider(provider)"
                >
                  {{ t('settings.ai.delete') }}
                </button>
              </div>
            </div>

            <div v-if="healthInfo(provider)" class="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px]">
              <span
                class="inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium"
                :class="
                  healthInfo(provider)!.ok
                    ? 'bg-mf-success/15 text-mf-success'
                    : 'bg-mf-danger/15 text-mf-danger'
                "
              >
                <i
                  class="bx text-sm"
                  :class="healthInfo(provider)!.ok ? 'bx-check-circle' : 'bx-error-circle'"
                  aria-hidden="true"
                ></i>
                {{ healthInfo(provider)!.ok ? t('settings.ai.healthOk') : t('settings.ai.healthFail') }}
              </span>
              <span class="text-mf-muted">
                {{ t('settings.ai.healthLatency', { ms: healthInfo(provider)!.latencyMs }) }}
              </span>
              <span v-if="healthInfo(provider)!.testedAt" class="text-mf-muted">
                {{ t('settings.ai.lastTested', { time: formatTime(healthInfo(provider)!.testedAt) }) }}
              </span>
              <span v-if="healthInfo(provider)!.message" class="break-words text-mf-text">
                {{ healthInfo(provider)!.message }}
              </span>
            </div>
            <p v-else class="mt-3 text-[12px] text-mf-muted">{{ t('settings.ai.healthNever') }}</p>
            <p v-if="store.testErrors[provider.id]" role="alert" class="mt-2 text-[12px] text-mf-danger">
              {{ store.testErrors[provider.id] }}
            </p>

            <div
              v-if="remoteOpenId === provider.id"
              class="mt-3 rounded-md border border-mf-border bg-mf-app/60 p-3"
              data-remote-models
            >
              <p
                v-if="store.remoteModelsLoading[provider.id]"
                role="status"
                class="flex items-center gap-2 text-[12px] text-mf-muted"
              >
                <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
                {{ t('settings.ai.remoteModelsLoading') }}
              </p>
              <p v-else-if="store.remoteModelsError[provider.id]" role="alert" class="text-[12px] text-mf-danger">
                {{ t('settings.ai.remoteModelsError') }} {{ store.remoteModelsError[provider.id] }}
              </p>
              <p v-else-if="remoteModelsFor(provider.id).length === 0" class="text-[12px] text-mf-muted">
                {{ t('settings.ai.remoteModelsEmpty') }}
              </p>
              <ul v-else class="flex max-h-48 flex-col gap-1 overflow-y-auto">
                <li
                  v-for="remote in remoteModelsFor(provider.id)"
                  :key="remote.id"
                  class="flex items-center justify-between gap-2 text-[12px]"
                >
                  <span class="min-w-0 truncate font-mono text-mf-text">{{ remote.id }}</span>
                  <button
                    type="button"
                    data-action="ai-use-remote-model"
                    :data-model-id="remote.id"
                    class="shrink-0 rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
                    :disabled="isRemoteAdded(provider.id, remote.id)"
                    @click="openCreateModel(provider.id, remote.id)"
                  >
                    {{ isRemoteAdded(provider.id, remote.id) ? t('settings.ai.remoteModelsAlready') : t('settings.ai.remoteModelsUse') }}
                  </button>
                </li>
              </ul>
            </div>
          </li>
        </ul>
      </section>

      <!-- Models -->
      <section aria-labelledby="ai-models-title" class="flex flex-col gap-3">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 id="ai-models-title" class="text-[15px] font-semibold text-mf-text">
              {{ t('settings.ai.modelsTitle') }}
            </h3>
            <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.ai.modelsDesc') }}</p>
          </div>
          <button
            type="button"
            data-action="ai-add-model"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-50"
            :disabled="store.providers.length === 0"
            @click="openCreateModel()"
          >
            <i class="bx bx-plus" aria-hidden="true"></i>
            {{ t('settings.ai.addModel') }}
          </button>
        </div>

        <p v-if="store.providers.length === 0" class="text-[13px] text-mf-muted">
          {{ t('settings.ai.modelsNeedProvider') }}
        </p>
        <EmptyState
          v-else-if="store.models.length === 0"
          icon="bx-cube"
          :title="t('settings.ai.modelsEmptyTitle')"
          :description="t('settings.ai.modelsEmptyDesc')"
        />

        <div v-else class="overflow-x-auto rounded-lg border border-mf-border bg-mf-surface">
          <table class="w-full text-left text-[13px]">
            <thead class="border-b border-mf-border text-[11px] uppercase tracking-wide text-mf-muted">
              <tr>
                <th class="px-3 py-2 font-medium">{{ t('settings.ai.modelDisplayName') }}</th>
                <th class="px-3 py-2 font-medium">{{ t('settings.ai.modelProviderLabel') }}</th>
                <th class="px-3 py-2 font-medium">{{ t('settings.ai.modelContextBudget') }}</th>
                <th class="px-3 py-2 font-medium">{{ t('settings.ai.modelMaxOutput') }}</th>
                <th class="px-3 py-2 font-medium">{{ t('settings.ai.modelSupportsSchema') }}</th>
                <th class="px-3 py-2 font-medium"></th>
              </tr>
            </thead>
            <tbody class="divide-y divide-mf-border">
              <tr v-for="model in store.models" :key="model.id" :data-model-row-id="model.id">
                <td class="px-3 py-2">
                  <p class="font-medium text-mf-text">{{ model.displayName || model.modelId }}</p>
                  <p class="font-mono text-[11px] text-mf-muted">{{ model.modelId }}</p>
                </td>
                <td class="px-3 py-2 text-mf-text">{{ providerName(model.providerId) }}</td>
                <td class="px-3 py-2 font-mono text-[12px] text-mf-text">{{ model.contextBudget }}</td>
                <td class="px-3 py-2 font-mono text-[12px] text-mf-text">{{ model.maxOutputTokens }}</td>
                <td class="px-3 py-2">
                  <span
                    class="rounded-md px-2 py-0.5 text-[11px] font-medium"
                    :class="
                      model.supportsJsonSchema
                        ? 'bg-mf-success/15 text-mf-success'
                        : 'bg-mf-app text-mf-muted'
                    "
                  >
                    {{ model.supportsJsonSchema ? t('settings.ai.modelSupportsSchemaYes') : t('settings.ai.modelSupportsSchemaNo') }}
                  </span>
                </td>
                <td class="px-3 py-2">
                  <div class="flex justify-end gap-1.5">
                    <button
                      type="button"
                      data-action="ai-edit-model"
                      class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app"
                      @click="openEditModel(model)"
                    >
                      {{ t('settings.ai.edit') }}
                    </button>
                    <button
                      type="button"
                      data-action="ai-delete-model"
                      class="rounded-md border border-mf-danger/40 px-2.5 py-1 text-[12px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10"
                      @click="askDeleteModel(model)"
                    >
                      {{ t('settings.ai.delete') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- Default model per project -->
      <section aria-labelledby="ai-default-title" class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <h3 id="ai-default-title" class="text-[15px] font-semibold text-mf-text">
          {{ t('settings.ai.defaultTitle') }}
        </h3>
        <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.ai.defaultDesc') }}</p>

        <p v-if="!activeProjectId" class="mt-3 text-[13px] text-mf-muted">
          {{ t('settings.ai.defaultNoProject') }}
        </p>
        <div v-else class="mt-3 flex flex-col gap-2">
          <label for="ai-default-model" class="text-[11px] font-medium text-mf-muted">
            {{ t('settings.ai.defaultSelectLabel') }}
          </label>
          <select
            id="ai-default-model"
            v-model="defaultModelId"
            class="max-w-md rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text disabled:opacity-60"
            :disabled="defaultLoading || defaultSaving || store.models.length === 0"
            @change="onDefaultModelChange"
          >
            <option value="">{{ t('settings.ai.defaultOptionNone') }}</option>
            <option v-for="model in store.models" :key="model.id" :value="model.id">
              {{ model.displayName || model.modelId }} — {{ providerName(model.providerId) }} ({{ model.modelId }})
            </option>
          </select>
          <p v-if="defaultLoading" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
            <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
            {{ t('settings.ai.defaultLoading') }}
          </p>
          <p v-else-if="defaultSaving" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
            <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
            {{ t('settings.ai.defaultSaving') }}
          </p>
          <p v-else-if="defaultSaved" role="status" class="flex items-center gap-1 text-[12px] text-mf-success">
            <i class="bx bx-check-circle" aria-hidden="true"></i>
            {{ t('settings.ai.defaultSaved') }}
          </p>
          <p v-if="defaultError" role="alert" class="text-[12px] text-mf-danger">{{ defaultError }}</p>
          <p v-if="store.models.length === 0" class="text-[12px] text-mf-muted">
            {{ t('settings.ai.defaultNoModels') }}
          </p>
        </div>
      </section>

      <!-- Modal provider -->
      <ModalDialog v-if="providerModalOpen" :title="providerFormTitle" @close="providerModalOpen = false">
        <form novalidate class="flex flex-col gap-4" @submit.prevent="submitProvider">
          <div class="flex flex-col gap-1">
            <label for="ai-provider-kind" class="text-[11px] font-medium text-mf-muted">
              {{ t('settings.ai.kindLabel') }}
            </label>
            <select
              id="ai-provider-kind"
              v-model="pKind"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
            >
              <option v-for="kind in PROVIDER_KINDS" :key="kind" :value="kind">
                {{ kindLabel(kind) }}
              </option>
            </select>
            <p v-if="pKind === 'opencode'" data-opencode-hint class="text-[11px] text-mf-muted">
              {{ t('settings.ai.openCodeHint') }}
            </p>
          </div>
          <div class="flex flex-col gap-1">
            <label for="ai-provider-name" class="text-[11px] font-medium text-mf-muted">
              {{ t('settings.ai.nameLabel') }}
            </label>
            <input
              id="ai-provider-name"
              v-model="pName"
              type="text"
              maxlength="120"
              autocomplete="off"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
            />
          </div>
          <div class="flex flex-col gap-1">
            <label for="ai-provider-base-url" class="text-[11px] font-medium text-mf-muted">
              {{ t('settings.ai.baseUrlLabel') }}
            </label>
            <input
              id="ai-provider-base-url"
              v-model="pBaseUrl"
              type="url"
              maxlength="500"
              autocomplete="off"
              :placeholder="providerBaseUrlPlaceholder"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text"
            />
            <p class="text-[11px] text-mf-muted">{{ t('settings.ai.baseUrlHint') }}</p>
          </div>
          <div class="flex flex-col gap-1">
            <label for="ai-provider-api-key" class="text-[11px] font-medium text-mf-muted">
              {{ t('settings.ai.apiKeyLabel') }}
            </label>
            <input
              id="ai-provider-api-key"
              v-model="pApiKey"
              type="password"
              maxlength="4096"
              autocomplete="new-password"
              :placeholder="providerKeyPlaceholder"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text"
            />
            <p class="text-[11px] text-mf-muted">{{ t('settings.ai.apiKeyHint') }}</p>
          </div>
          <p v-if="providerFormError" role="alert" class="text-[13px] text-mf-danger">{{ providerFormError }}</p>
          <div class="flex justify-end gap-2">
            <button
              type="button"
              class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
              @click="providerModalOpen = false"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              type="submit"
              data-action="ai-submit-provider"
              class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
              :disabled="providerSaving"
            >
              <i v-if="providerSaving" class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
              {{ providerSubmitLabel }}
            </button>
          </div>
        </form>
      </ModalDialog>

      <!-- Modal model -->
      <ModalDialog v-if="modelModalOpen" :title="modelFormTitle" @close="modelModalOpen = false">
        <form novalidate class="flex flex-col gap-4" @submit.prevent="submitModel">
          <div class="flex flex-col gap-1">
            <label for="ai-model-provider" class="text-[11px] font-medium text-mf-muted">
              {{ t('settings.ai.modelProviderLabel') }}
            </label>
            <select
              id="ai-model-provider"
              v-model="mProviderId"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
            >
              <option v-for="provider in store.providers" :key="provider.id" :value="provider.id">
                {{ provider.name }} ({{ kindLabel(provider.kind) }})
              </option>
            </select>
          </div>
          <div class="flex flex-col gap-1">
            <label for="ai-model-id" class="text-[11px] font-medium text-mf-muted">
              {{ t('settings.ai.modelIdLabel') }}
            </label>
            <input
              id="ai-model-id"
              v-model="mModelId"
              type="text"
              maxlength="200"
              autocomplete="off"
              :placeholder="t('settings.ai.modelIdPlaceholder')"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text"
            />
          </div>
          <div class="flex flex-col gap-1">
            <label for="ai-model-display-name" class="text-[11px] font-medium text-mf-muted">
              {{ t('settings.ai.modelDisplayName') }}
            </label>
            <input
              id="ai-model-display-name"
              v-model="mDisplayName"
              type="text"
              maxlength="200"
              autocomplete="off"
              :placeholder="t('settings.ai.modelDisplayNamePlaceholder')"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
            />
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="flex flex-col gap-1">
              <label for="ai-model-context-budget" class="text-[11px] font-medium text-mf-muted">
                {{ t('settings.ai.modelContextBudget') }}
              </label>
              <input
                id="ai-model-context-budget"
                v-model="mContextBudget"
                type="number"
                min="1"
                max="2000000"
                step="1"
                class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text"
              />
            </div>
            <div class="flex flex-col gap-1">
              <label for="ai-model-max-output" class="text-[11px] font-medium text-mf-muted">
                {{ t('settings.ai.modelMaxOutput') }}
              </label>
              <input
                id="ai-model-max-output"
                v-model="mMaxOutputTokens"
                type="number"
                min="1"
                max="1000000"
                step="1"
                class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text"
              />
            </div>
          </div>
          <label class="flex cursor-pointer items-start gap-2 text-[13px] text-mf-text">
            <input
              id="ai-model-supports-schema"
              v-model="mSupportsJsonSchema"
              type="checkbox"
              class="mt-0.5 h-4 w-4 accent-[var(--mf-primary)]"
            />
            <span>{{ t('settings.ai.modelSupportsSchema') }}</span>
          </label>
          <p v-if="modelFormError" role="alert" class="text-[13px] text-mf-danger">{{ modelFormError }}</p>
          <div class="flex justify-end gap-2">
            <button
              type="button"
              class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
              @click="modelModalOpen = false"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              type="submit"
              data-action="ai-submit-model"
              class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
              :disabled="modelSaving"
            >
              <i v-if="modelSaving" class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
              {{ modelSubmitLabel }}
            </button>
          </div>
        </form>
      </ModalDialog>

      <!-- Modal konfirmasi -->
      <ModalDialog v-if="confirmState" :title="confirmTitle" @close="confirmState = null">
        <p class="text-[13px] text-mf-text">{{ confirmBody }}</p>
        <p v-if="confirmError" role="alert" class="mt-3 text-[13px] text-mf-danger">{{ confirmError }}</p>
        <div class="mt-4 flex justify-end gap-2">
          <button
            type="button"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
            @click="confirmState = null"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-action="ai-confirm-action"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
            :disabled="confirmBusy"
            @click="runConfirm"
          >
            <i v-if="confirmBusy" class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
            {{ confirmButtonLabel }}
          </button>
        </div>
      </ModalDialog>
    </template>
  </div>
</template>
