<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  ApiEndpointsCreate,
  ApiEndpointsList,
  ApiEndpointsUnlock,
  ApiEndpointsUpdate,
  BackendAiBindingDraft,
  BackendBindingGet,
  BackendBindingsCreate,
  BackendBindingsDelete,
  BackendBindingsList,
  BackendBindingsUnlock,
  BackendBindingsUpdate,
  DatabaseSchemaList,
  DatabaseSchemaSave,
} from '../../../wailsjs/go/main/App'
import type { backend, features, uiux } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import { useAiFeaturesStore } from '../../stores/aiFeatures'
import AiUnavailableNotice from '../ai/AiUnavailableNotice.vue'
import AiGenerationNotice from '../ai/AiGenerationNotice.vue'
import AiProposalPanel from '../ai/AiProposalPanel.vue'
import ModalDialog from '../common/ModalDialog.vue'
import ValidationRulesPanel from './ValidationRulesPanel.vue'
import TesterPanel from './TesterPanel.vue'

const props = defineProps<{
  projectId: string
  node: uiux.Node
  pageId: string
  pageName: string
}>()

const emit = defineEmits<{ (e: 'close'): void }>()

// --- Aksi AI binding draft untuk node ini (sesi 14) ---
const ai = useAiFeaturesStore()
const aiInstruction = ref('')
const aiBusy = ref(false)
const aiError = ref<string | null>(null)
const aiResult = ref<features.GenerationResult | null>(null)
const aiDone = computed(() => (aiResult.value?.valid ? t('ai.backend.aiDone') : null))
const aiBindingProposals = computed(() =>
  ai.proposals.filter((p) => p.type === 'binding_draft' && p.sourceRef === props.node.id),
)

async function runAiBinding(): Promise<void> {
  const instruction = aiInstruction.value.trim()
  if (aiBusy.value || !ai.configured) return
  aiBusy.value = true
  aiError.value = null
  aiResult.value = null
  try {
    const request = {
      nodeId: props.node.id,
      instruction,
      language: '',
    } as unknown as features.BindingAiRequest
    const res = await call(BackendAiBindingDraft, props.projectId, request)
    aiResult.value = res
    if (res.valid) {
      aiInstruction.value = ''
      await ai.refresh(props.projectId)
    }
  } catch (e) {
    aiError.value = toApiError(e).message
  } finally {
    aiBusy.value = false
  }
}

function onAiBindingDecided(): void {
  void loadAll()
}

const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'] as const

const endpoints = ref<backend.Endpoint[]>([])
const schemas = ref<backend.Schema[]>([])
const bindings = ref<backend.Binding[]>([])
const selectedBindingId = ref<string | null>(null)
const loading = ref(false)
const loadError = ref<string | null>(null)

const form = reactive({
  endpointId: '',
  requestSchemaJson: '{}',
  responseSchemaJson: '{}',
  errorHandlingJson: '{}',
  validationJson: '[]',
  status: 'draft',
  dbTable: '',
  dbColumns: [] as string[],
})

const endpointForm = reactive({
  id: '',
  method: 'GET',
  route: '',
  summary: '',
  description: '',
  authRulesJson: '{}',
  status: 'draft',
})

const showEndpointCreate = ref(false)
const newEndpoint = reactive({ method: 'POST', route: '', summary: '' })
const endpointError = ref<string | null>(null)
const endpointSaved = ref<string | null>(null)
const endpointBusy = ref(false)

const showSchemaForm = ref(false)
const newSchema = reactive({ tableName: '', columnsText: '' })
const schemaError = ref<string | null>(null)
const schemaSaved = ref<string | null>(null)
const schemaBusy = ref(false)

const bindingError = ref<string | null>(null)
const bindingSaved = ref<string | null>(null)
const bindingBusy = ref(false)

type ConfirmKind =
  | 'lock-binding'
  | 'unlock-binding'
  | 'delete-binding'
  | 'lock-endpoint'
  | 'unlock-endpoint'
const confirmAction = ref<ConfirmKind | null>(null)
const confirmError = ref<string | null>(null)
const confirmBusy = ref(false)

const currentBinding = computed(
  () => bindings.value.find((b) => b.id === selectedBindingId.value) ?? null,
)
const isNewBinding = computed(() => selectedBindingId.value === null)
const bindingLocked = computed(() => currentBinding.value?.status === 'locked')
const selectedEndpoint = computed(
  () => endpoints.value.find((e) => e.id === form.endpointId) ?? null,
)
const endpointLocked = computed(() => selectedEndpoint.value?.status === 'locked')
const selectedSchema = computed(
  () => schemas.value.find((s) => s.tableName === form.dbTable) ?? null,
)
const schemaColumns = computed(() => selectedSchema.value?.columns ?? [])

const confirmContent = computed(() => {
  switch (confirmAction.value) {
    case 'lock-binding':
      return { title: t('backend.drawer.confirmLockTitle'), body: t('backend.drawer.confirmLockBody') }
    case 'unlock-binding':
      return { title: t('backend.drawer.confirmUnlockTitle'), body: t('backend.drawer.confirmUnlockBody') }
    case 'delete-binding':
      return { title: t('backend.drawer.confirmDeleteTitle'), body: t('backend.drawer.confirmDeleteBody') }
    case 'lock-endpoint':
      return { title: t('backend.drawer.confirmEndpointLockTitle'), body: t('backend.drawer.confirmEndpointLockBody') }
    case 'unlock-endpoint':
      return { title: t('backend.drawer.confirmEndpointUnlockTitle'), body: t('backend.drawer.confirmEndpointUnlockBody') }
    default:
      return null
  }
})

let loadSeq = 0
let detailSeq = 0

function syncEndpointForm() {
  const ep = endpoints.value.find((e) => e.id === form.endpointId)
  if (!ep) {
    endpointForm.id = ''
    return
  }
  endpointForm.id = ep.id
  endpointForm.method = ep.method
  endpointForm.route = ep.route
  endpointForm.summary = ep.summary
  endpointForm.description = ep.description
  endpointForm.authRulesJson = ep.authRulesJson || '{}'
  endpointForm.status = ep.status
}

watch(
  () => [form.endpointId, endpoints.value] as const,
  () => syncEndpointForm(),
)

watch(
  () => form.dbTable,
  (table) => {
    const sc = schemas.value.find((s) => s.tableName === table)
    const valid = new Set((sc?.columns ?? []).map((c) => c.name))
    form.dbColumns = form.dbColumns.filter((name) => valid.has(name))
  },
)

function applyBindingToForm(b: backend.Binding) {
  form.endpointId = b.endpointId || ''
  form.requestSchemaJson = b.requestSchemaJson || '{}'
  form.responseSchemaJson = b.responseSchemaJson || '{}'
  form.errorHandlingJson = b.errorHandlingJson || '{}'
  form.validationJson = b.validationJson || '[]'
  form.status = b.status || 'draft'
  let table = ''
  let columns: string[] = []
  try {
    const parsed: unknown = JSON.parse(b.dbMappingJson || '{}')
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      const obj = parsed as Record<string, unknown>
      if (typeof obj.table === 'string') table = obj.table
      if (Array.isArray(obj.columns)) {
        columns = obj.columns
          .map((c) => (c && typeof c === 'object' ? (c as Record<string, unknown>).name : ''))
          .filter((n): n is string => typeof n === 'string' && n !== '')
      }
    }
  } catch {
    table = ''
    columns = []
  }
  form.dbTable = table
  form.dbColumns = columns
  syncEndpointForm()
}

function startNewBinding() {
  detailSeq++
  selectedBindingId.value = null
  form.endpointId = ''
  form.requestSchemaJson = '{}'
  form.responseSchemaJson = '{}'
  form.errorHandlingJson = '{}'
  form.validationJson = '[]'
  form.status = 'draft'
  form.dbTable = ''
  form.dbColumns = []
  syncEndpointForm()
}

async function selectBindingById(id: string) {
  const seq = ++detailSeq
  try {
    const detail = await call(BackendBindingGet, props.projectId, id)
    if (seq !== detailSeq) return
    selectedBindingId.value = detail.binding.id
    bindings.value = bindings.value.map((b) => (b.id === detail.binding.id ? detail.binding : b))
    applyBindingToForm(detail.binding)
  } catch (e) {
    if (seq === detailSeq) bindingError.value = toApiError(e).message
  }
}

function selectBinding(b: backend.Binding) {
  bindingError.value = null
  bindingSaved.value = null
  void selectBindingById(b.id)
}

function newBinding() {
  if (bindingLocked.value) return
  bindingError.value = null
  bindingSaved.value = null
  startNewBinding()
}

async function loadAll() {
  const seq = ++loadSeq
  loading.value = true
  loadError.value = null
  bindingError.value = null
  bindingSaved.value = null
  endpointError.value = null
  endpointSaved.value = null
  schemaError.value = null
  schemaSaved.value = null
  showEndpointCreate.value = false
  showSchemaForm.value = false
  try {
    const [eps, scs, bnds] = await Promise.all([
      call(ApiEndpointsList, props.projectId),
      call(DatabaseSchemaList, props.projectId),
      call(BackendBindingsList, props.projectId, props.node.id),
    ])
    if (seq !== loadSeq) return
    endpoints.value = Array.isArray(eps) ? eps : []
    schemas.value = Array.isArray(scs) ? scs : []
    bindings.value = Array.isArray(bnds) ? bnds : []
    if (bindings.value.length > 0) {
      await selectBindingById(bindings.value[0].id)
    } else {
      startNewBinding()
    }
  } catch (e) {
    if (seq !== loadSeq) return
    loadError.value = toApiError(e).message
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

watch(
  () => [props.projectId, props.node.id] as const,
  () => {
    selectedBindingId.value = null
    void loadAll()
  },
  { immediate: true },
)

function buildDBMapping(): string {
  if (!form.dbTable) return '{}'
  const sc = schemas.value.find((s) => s.tableName === form.dbTable)
  if (!sc) return '{}'
  const columns = sc.columns
    .filter((c) => form.dbColumns.includes(c.name))
    .map((c) => ({ name: c.name, type: c.dataType, nullable: c.nullable, locked: c.locked }))
  return JSON.stringify({ table: sc.tableName, columns })
}

function bindingPayload(status: string) {
  return {
    nodeId: props.node.id,
    endpointId: form.endpointId,
    requestSchemaJson: form.requestSchemaJson,
    responseSchemaJson: form.responseSchemaJson,
    dbMappingJson: buildDBMapping(),
    validationJson: form.validationJson,
    errorHandlingJson: form.errorHandlingJson,
    status,
  }
}

function endpointPayload(status: string) {
  return {
    method: endpointForm.method,
    route: endpointForm.route,
    summary: endpointForm.summary,
    description: endpointForm.description,
    authRulesJson: endpointForm.authRulesJson,
    status,
  }
}

async function refreshBindings(selectId: string | null) {
  const list = await call(BackendBindingsList, props.projectId, props.node.id)
  bindings.value = Array.isArray(list) ? list : []
  if (selectId && bindings.value.some((b) => b.id === selectId)) {
    await selectBindingById(selectId)
  } else if (bindings.value.length > 0) {
    await selectBindingById(bindings.value[0].id)
  } else {
    startNewBinding()
  }
}

async function saveBinding() {
  if (bindingBusy.value || bindingLocked.value) return
  bindingBusy.value = true
  bindingError.value = null
  bindingSaved.value = null
  try {
    let saved: backend.Binding
    if (selectedBindingId.value) {
      saved = await call(
        BackendBindingsUpdate,
        props.projectId,
        selectedBindingId.value,
        bindingPayload('draft') as unknown as backend.BindingInput,
      )
    } else {
      saved = await call(
        BackendBindingsCreate,
        props.projectId,
        bindingPayload('draft') as unknown as backend.BindingInput,
      )
    }
    await refreshBindings(saved.id)
    bindingSaved.value = t('backend.drawer.bindingSaved')
  } catch (e) {
    bindingError.value = toApiError(e).message
  } finally {
    bindingBusy.value = false
  }
}

function openConfirm(action: ConfirmKind) {
  confirmError.value = null
  confirmAction.value = action
}

function closeConfirm() {
  if (confirmBusy.value) return
  confirmAction.value = null
  confirmError.value = null
}

async function reloadEndpoints(selectId?: string) {
  const eps = await call(ApiEndpointsList, props.projectId)
  endpoints.value = Array.isArray(eps) ? eps : []
  if (selectId) {
    form.endpointId = selectId
    syncEndpointForm()
  }
}

async function createEndpoint() {
  if (endpointBusy.value) return
  endpointBusy.value = true
  endpointError.value = null
  endpointSaved.value = null
  try {
    const created = await call(ApiEndpointsCreate, props.projectId, {
      method: newEndpoint.method,
      route: newEndpoint.route,
      summary: newEndpoint.summary,
      description: '',
      authRulesJson: '{}',
      status: 'draft',
    } as unknown as backend.EndpointInput)
    showEndpointCreate.value = false
    newEndpoint.method = 'POST'
    newEndpoint.route = ''
    newEndpoint.summary = ''
    await reloadEndpoints(created.id)
    endpointSaved.value = t('backend.drawer.endpointSaved')
  } catch (e) {
    endpointError.value = toApiError(e).message
  } finally {
    endpointBusy.value = false
  }
}

async function saveEndpoint() {
  const ep = selectedEndpoint.value
  if (!ep || endpointLocked.value || endpointBusy.value) return
  endpointBusy.value = true
  endpointError.value = null
  endpointSaved.value = null
  try {
    const updated = await call(
      ApiEndpointsUpdate,
      props.projectId,
      ep.id,
      endpointPayload('draft') as unknown as backend.EndpointInput,
    )
    await reloadEndpoints(updated.id)
    endpointSaved.value = t('backend.drawer.endpointSaved')
  } catch (e) {
    endpointError.value = toApiError(e).message
  } finally {
    endpointBusy.value = false
  }
}

function parseColumnsText(text: string) {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line !== '')
    .map((line) => {
      const tokens = line.split(/\s+/)
      const flags = tokens.slice(2).map((f) => f.toLowerCase())
      const notNull = flags.includes('notnull') || flags.includes('required')
      return {
        name: tokens[0] ?? '',
        dataType: tokens[1] ?? '',
        nullable: !notNull,
        locked: flags.includes('locked'),
        notes: '',
      }
    })
}

async function saveNewSchema() {
  if (schemaBusy.value) return
  schemaBusy.value = true
  schemaError.value = null
  schemaSaved.value = null
  try {
    const created = await call(DatabaseSchemaSave, props.projectId, {
      id: '',
      tableName: newSchema.tableName,
      description: '',
      columns: parseColumnsText(newSchema.columnsText),
    } as unknown as backend.SchemaInput)
    const scs = await call(DatabaseSchemaList, props.projectId)
    schemas.value = Array.isArray(scs) ? scs : []
    showSchemaForm.value = false
    newSchema.tableName = ''
    newSchema.columnsText = ''
    form.dbTable = created.tableName
    form.dbColumns = []
    schemaSaved.value = t('backend.drawer.schemaSaved')
  } catch (e) {
    schemaError.value = toApiError(e).message
  } finally {
    schemaBusy.value = false
  }
}

async function runConfirmed() {
  const action = confirmAction.value
  if (!action || confirmBusy.value) return
  confirmBusy.value = true
  confirmError.value = null
  try {
    if (action === 'lock-binding') {
      const id = selectedBindingId.value
      if (!id) return
      const saved = await call(
        BackendBindingsUpdate,
        props.projectId,
        id,
        bindingPayload('locked') as unknown as backend.BindingInput,
      )
      confirmAction.value = null
      await refreshBindings(saved.id)
      bindingSaved.value = t('backend.drawer.bindingSaved')
    } else if (action === 'unlock-binding') {
      const id = selectedBindingId.value
      if (!id) return
      await call(BackendBindingsUnlock, props.projectId, id)
      confirmAction.value = null
      await refreshBindings(id)
      bindingSaved.value = t('backend.drawer.bindingSaved')
    } else if (action === 'delete-binding') {
      const id = selectedBindingId.value
      if (!id) return
      await call(BackendBindingsDelete, props.projectId, id)
      confirmAction.value = null
      await refreshBindings(null)
    } else if (action === 'lock-endpoint') {
      const ep = selectedEndpoint.value
      if (!ep) return
      const updated = await call(
        ApiEndpointsUpdate,
        props.projectId,
        ep.id,
        endpointPayload('locked') as unknown as backend.EndpointInput,
      )
      confirmAction.value = null
      await reloadEndpoints(updated.id)
      endpointSaved.value = t('backend.drawer.endpointSaved')
    } else if (action === 'unlock-endpoint') {
      const ep = selectedEndpoint.value
      if (!ep) return
      const updated = await call(ApiEndpointsUnlock, props.projectId, ep.id)
      confirmAction.value = null
      await reloadEndpoints(updated.id)
      endpointSaved.value = t('backend.drawer.endpointSaved')
    }
  } catch (e) {
    confirmError.value = toApiError(e).message
  } finally {
    confirmBusy.value = false
  }
}
</script>

<template>
  <aside
    data-spec-drawer
    class="fixed inset-y-0 right-0 z-40 flex w-[380px] max-w-full flex-col border-l border-mf-border bg-mf-surface shadow-2xl"
  >
    <header class="flex shrink-0 items-center justify-between gap-2 border-b border-mf-border px-3 py-2.5">
      <h3 class="text-[14px] font-semibold text-mf-text">{{ t('backend.drawer.title') }}</h3>
      <button
        type="button"
        data-action="close-spec-drawer"
        :aria-label="t('backend.drawer.close')"
        :title="t('backend.drawer.close')"
        class="inline-flex h-7 w-7 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        @click="emit('close')"
      >
        <i class="bx bx-x text-lg" aria-hidden="true"></i>
      </button>
    </header>

    <div class="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-3">
      <section>
        <p class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('backend.drawer.nodeLabel') }}
        </p>
        <p data-spec-node-key class="break-all font-mono text-[13px] font-semibold text-mf-text">
          {{ node.nodeKey }}
        </p>
        <p class="text-[11px] text-mf-muted">
          {{ node.tag }} · {{ node.label || '—' }} · {{ t('backend.drawer.pageLabel') }}: {{ pageName || '—' }}
        </p>
      </section>

      <section
        data-ai-binding-section
        class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app p-2.5"
      >
        <h4 class="flex items-center gap-1.5 text-[12px] font-semibold text-mf-text">
          <i class="bx bx-sparkles text-mf-primary" aria-hidden="true"></i>
          {{ t('ai.backend.aiSection') }}
        </h4>
        <AiUnavailableNotice :status="ai.status" compact />
        <template v-if="ai.status && ai.configured">
          <label for="backend-ai-instruction" class="text-[10px] font-medium text-mf-muted">
            {{ t('ai.backend.aiInstructionLabel') }}
          </label>
          <textarea
            id="backend-ai-instruction"
            v-model="aiInstruction"
            rows="2"
            :placeholder="t('ai.backend.aiInstructionPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-surface px-2 py-1.5 text-[11px] text-mf-text"
          ></textarea>
          <div>
            <button
              type="button"
              data-action="backend-ai-binding-draft"
              :disabled="aiBusy"
              class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-2.5 py-1 text-[11px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
              @click="runAiBinding"
            >
              <i class="bx bx-sparkles" aria-hidden="true"></i>
              {{ aiBusy ? t('ai.backend.aiRunning') : t('ai.backend.aiDraft') }}
            </button>
          </div>
        </template>
        <AiGenerationNotice
          :loading="aiBusy"
          :error="aiError"
          :result="aiResult"
          :done-message="aiDone"
          :loading-text="t('ai.backend.aiRunning')"
        />
        <section class="flex flex-col gap-1.5 border-t border-mf-border pt-2">
          <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('ai.backend.aiProposalsTitle') }}</h5>
          <AiProposalPanel
            :project-id="projectId"
            :proposals="aiBindingProposals"
            :loading="ai.proposalsLoading"
            :error="ai.error"
            :empty-text="t('ai.backend.aiProposalsEmpty')"
            compact
            @decided="onAiBindingDecided"
          />
        </section>
      </section>

      <p v-if="loading" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
        {{ t('common.loading') }}
      </p>
      <p
        v-else-if="loadError"
        role="alert"
        data-spec-load-error
        class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[12px] text-mf-danger"
      >
        {{ loadError }}
      </p>

      <template v-else>
        <p
          v-if="bindingError"
          role="alert"
          data-binding-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[12px] text-mf-danger"
        >
          {{ bindingError }}
        </p>
        <p
          v-if="bindingSaved"
          role="status"
          data-binding-status-message
          class="rounded-md border border-mf-success/40 bg-mf-success/10 px-2.5 py-1.5 text-[12px] text-mf-text"
        >
          {{ bindingSaved }}
        </p>

        <!-- Daftar binding node -->
        <section data-bindings-section class="flex flex-col gap-1.5">
          <div class="flex items-center justify-between gap-2">
            <h4 class="text-[12px] font-semibold text-mf-text">{{ t('backend.drawer.bindingsTitle') }}</h4>
            <button
              type="button"
              data-action="new-binding"
              :disabled="bindingLocked"
              class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-50"
              @click="newBinding"
            >
              {{ t('backend.drawer.bindingNew') }}
            </button>
          </div>
          <p v-if="bindings.length === 0" class="text-[11px] text-mf-muted">
            {{ t('backend.drawer.bindingsEmpty') }}
          </p>
          <ul v-else class="flex flex-col gap-1.5">
            <li
              v-for="b in bindings"
              :key="b.id"
              :data-binding-id="b.id"
              :data-binding-status="b.status"
              class="rounded-md border p-2"
              :class="
                b.id === selectedBindingId
                  ? 'border-mf-primary bg-mf-primary/10'
                  : 'border-mf-border bg-mf-app'
              "
            >
              <button
                type="button"
                data-action="select-binding"
                :aria-label="t('backend.drawer.bindingSelectAria', { label: b.endpointMethod || t('backend.drawer.noEndpoint') })"
                class="flex w-full min-w-0 flex-col items-start gap-0.5 text-left"
                @click="selectBinding(b)"
              >
                <span class="flex w-full items-center justify-between gap-2">
                  <span class="min-w-0 break-all font-mono text-[11px] text-mf-text">
                    {{ b.endpointMethod ? `${b.endpointMethod} ${b.endpointRoute}` : t('backend.drawer.noEndpoint') }}
                  </span>
                  <span
                    data-binding-badge
                    class="shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
                    :class="
                      b.status === 'locked'
                        ? 'border-mf-inspect/60 bg-mf-inspect/10 text-mf-inspect'
                        : 'border-mf-border bg-mf-surface text-mf-muted'
                    "
                  >
                    {{ b.status === 'locked' ? t('backend.drawer.lockBadge') : t('backend.drawer.draftBadge') }}
                  </span>
                </span>
                <span class="text-[10px] text-mf-muted">
                  {{ t('backend.drawer.version', { version: b.version }) }} · {{ b.id.slice(0, 8) }}
                </span>
              </button>
            </li>
          </ul>
          <p v-if="isNewBinding" class="text-[10px] text-mf-muted">
            {{ t('backend.drawer.bindingNew') }}
          </p>
        </section>

        <p
          v-if="bindingLocked"
          data-binding-locked-note
          class="rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-2.5 py-1.5 text-[11px] text-mf-text"
        >
          {{ t('backend.drawer.bindingLockedNote') }}
        </p>

        <!-- Endpoint API -->
        <section data-endpoint-section class="flex flex-col gap-2 border-t border-mf-border pt-3">
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('backend.drawer.endpointSection') }}</h4>
          <label for="binding-endpoint" class="text-[10px] font-medium text-mf-muted">
            {{ t('backend.drawer.endpointSelect') }}
          </label>
          <div class="flex gap-1.5">
            <select
              id="binding-endpoint"
              v-model="form.endpointId"
              :disabled="bindingLocked"
              class="min-w-0 flex-1 rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[12px] text-mf-text disabled:opacity-60"
            >
              <option value="">{{ t('backend.drawer.noEndpoint') }}</option>
              <option v-for="ep in endpoints" :key="ep.id" :value="ep.id">
                {{ ep.method }} {{ ep.route }}{{ ep.status === 'locked' ? ` · ${t('backend.drawer.lockBadge')}` : '' }}
              </option>
            </select>
            <button
              type="button"
              data-action="toggle-new-endpoint"
              :disabled="bindingLocked"
              class="shrink-0 rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-50"
              @click="showEndpointCreate = !showEndpointCreate"
            >
              {{ t('backend.drawer.endpointNew') }}
            </button>
          </div>

          <div
            v-if="showEndpointCreate"
            data-new-endpoint
            class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2"
          >
            <div class="grid grid-cols-[92px_minmax(0,1fr)] gap-1.5">
              <select
                id="new-endpoint-method"
                v-model="newEndpoint.method"
                class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 text-[11px] text-mf-text"
              >
                <option v-for="m in METHODS" :key="m" :value="m">{{ m }}</option>
              </select>
              <input
                id="new-endpoint-route"
                v-model="newEndpoint.route"
                type="text"
                placeholder="/api/v1/products"
                class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text"
              />
            </div>
            <input
              id="new-endpoint-summary"
              v-model="newEndpoint.summary"
              type="text"
              :placeholder="t('backend.drawer.endpointSummary')"
              class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 text-[11px] text-mf-text"
            />
            <button
              type="button"
              data-action="create-endpoint"
              :disabled="endpointBusy"
              class="inline-flex items-center justify-center gap-1 rounded-md bg-mf-primary px-2 py-1 text-[11px] font-medium text-white hover:opacity-90 disabled:opacity-60"
              @click="createEndpoint"
            >
              <i class="bx bx-plus" aria-hidden="true"></i>
              {{ t('backend.drawer.endpointCreate') }}
            </button>
          </div>

          <p
            v-if="endpointError"
            role="alert"
            data-endpoint-error
            class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[11px] text-mf-danger"
          >
            {{ endpointError }}
          </p>
          <p v-if="endpointSaved" role="status" data-endpoint-status class="text-[11px] text-mf-success">
            {{ endpointSaved }}
          </p>

          <p v-if="!selectedEndpoint" class="text-[11px] text-mf-muted">
            {{ t('backend.drawer.endpointEmptyHint') }}
          </p>
          <div
            v-else
            data-endpoint-editor
            class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2"
          >
            <div class="flex items-center justify-between gap-2">
              <span
                data-endpoint-status-badge
                class="rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
                :class="
                  endpointLocked
                    ? 'border-mf-inspect/60 bg-mf-inspect/10 text-mf-inspect'
                    : 'border-mf-border bg-mf-surface text-mf-muted'
                "
              >
                {{ endpointLocked ? t('backend.drawer.lockBadge') : t('backend.drawer.draftBadge') }} ·
                {{ t('backend.drawer.version', { version: selectedEndpoint.version }) }}
              </span>
            </div>
            <div class="grid grid-cols-[92px_minmax(0,1fr)] gap-1.5">
              <select
                id="endpoint-method"
                v-model="endpointForm.method"
                :disabled="endpointLocked"
                class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 text-[11px] text-mf-text disabled:opacity-60"
              >
                <option v-for="m in METHODS" :key="m" :value="m">{{ m }}</option>
              </select>
              <input
                id="endpoint-route"
                v-model="endpointForm.route"
                type="text"
                :disabled="endpointLocked"
                class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text disabled:opacity-60"
              />
            </div>
            <label for="endpoint-summary" class="text-[10px] font-medium text-mf-muted">
              {{ t('backend.drawer.endpointSummary') }}
            </label>
            <input
              id="endpoint-summary"
              v-model="endpointForm.summary"
              type="text"
              :disabled="endpointLocked"
              class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 text-[11px] text-mf-text disabled:opacity-60"
            />
            <label for="endpoint-auth-rules" class="text-[10px] font-medium text-mf-muted">
              {{ t('backend.drawer.endpointAuthRules') }}
            </label>
            <textarea
              id="endpoint-auth-rules"
              v-model="endpointForm.authRulesJson"
              rows="2"
              spellcheck="false"
              :disabled="endpointLocked"
              class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text disabled:opacity-60"
            ></textarea>
            <div class="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                data-action="save-endpoint"
                :disabled="endpointLocked || endpointBusy"
                class="rounded-md bg-mf-primary px-2 py-1 text-[11px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-50"
                @click="saveEndpoint"
              >
                {{ t('backend.drawer.endpointSave') }}
              </button>
              <button
                v-if="!endpointLocked"
                type="button"
                data-action="lock-endpoint"
                :disabled="endpointBusy"
                class="rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-surface disabled:opacity-50"
                @click="openConfirm('lock-endpoint')"
              >
                {{ t('backend.drawer.endpointLock') }}
              </button>
              <button
                v-else
                type="button"
                data-action="unlock-endpoint"
                :disabled="endpointBusy"
                class="rounded-md border border-mf-inspect/60 px-2 py-1 text-[11px] font-medium text-mf-inspect hover:bg-mf-inspect/10 disabled:opacity-50"
                @click="openConfirm('unlock-endpoint')"
              >
                {{ t('backend.drawer.endpointUnlock') }}
              </button>
            </div>
          </div>
        </section>

        <!-- Database mapping -->
        <section data-db-section class="flex flex-col gap-2 border-t border-mf-border pt-3">
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('backend.drawer.dbSection') }}</h4>
          <label for="db-table" class="text-[10px] font-medium text-mf-muted">
            {{ t('backend.drawer.dbTable') }}
          </label>
          <div class="flex gap-1.5">
            <select
              id="db-table"
              v-model="form.dbTable"
              :disabled="bindingLocked"
              class="min-w-0 flex-1 rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[12px] text-mf-text disabled:opacity-60"
            >
              <option value="">{{ t('backend.drawer.dbNoTable') }}</option>
              <option v-for="sc in schemas" :key="sc.id" :value="sc.tableName">{{ sc.tableName }}</option>
              <option v-if="form.dbTable && !selectedSchema" :value="form.dbTable">
                {{ form.dbTable }} (—)
              </option>
            </select>
            <button
              type="button"
              data-action="toggle-schema-form"
              :disabled="bindingLocked"
              class="shrink-0 rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-50"
              @click="showSchemaForm = !showSchemaForm"
            >
              {{ t('backend.drawer.dbAddSchema') }}
            </button>
          </div>

          <div
            v-if="showSchemaForm"
            data-new-schema
            class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2"
          >
            <label for="new-schema-table" class="text-[10px] font-medium text-mf-muted">
              {{ t('backend.drawer.dbNewTable') }}
            </label>
            <input
              id="new-schema-table"
              v-model="newSchema.tableName"
              type="text"
              placeholder="products"
              class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text"
            />
            <label for="new-schema-columns" class="text-[10px] font-medium text-mf-muted">
              {{ t('backend.drawer.dbNewColumns') }}
            </label>
            <textarea
              id="new-schema-columns"
              v-model="newSchema.columnsText"
              rows="3"
              spellcheck="false"
              :placeholder="t('backend.drawer.dbNewColumnsPlaceholder')"
              class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text"
            ></textarea>
            <button
              type="button"
              data-action="save-schema"
              :disabled="schemaBusy"
              class="inline-flex items-center justify-center gap-1 rounded-md bg-mf-primary px-2 py-1 text-[11px] font-medium text-white hover:opacity-90 disabled:opacity-60"
              @click="saveNewSchema"
            >
              <i class="bx bx-save" aria-hidden="true"></i>
              {{ t('backend.drawer.dbCreateSchema') }}
            </button>
          </div>

          <p
            v-if="schemaError"
            role="alert"
            data-schema-error
            class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[11px] text-mf-danger"
          >
            {{ schemaError }}
          </p>
          <p v-if="schemaSaved" role="status" data-schema-status class="text-[11px] text-mf-success">
            {{ schemaSaved }}
          </p>

          <div v-if="form.dbTable" class="flex flex-col gap-1.5">
            <span class="text-[10px] font-medium text-mf-muted">{{ t('backend.drawer.dbColumns') }}</span>
            <p v-if="schemaColumns.length === 0" class="text-[11px] text-mf-muted">
              {{ t('backend.drawer.dbNoColumns') }}
            </p>
            <div v-else class="flex flex-wrap gap-1.5">
              <label
                v-for="c in schemaColumns"
                :key="c.id"
                :data-db-column="c.name"
                :data-locked="c.locked ? '1' : '0'"
                class="flex items-center gap-1 rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[11px] text-mf-text"
              >
                <input
                  v-model="form.dbColumns"
                  type="checkbox"
                  :value="c.name"
                  :disabled="bindingLocked"
                />
                <span class="font-mono">{{ c.name }}</span>
                <span class="text-[10px] text-mf-muted">{{ c.dataType }}</span>
                <span
                  v-if="c.locked"
                  data-db-locked-mark
                  class="rounded-full border border-mf-inspect/50 bg-mf-inspect/10 px-1 text-[9px] font-medium text-mf-inspect"
                >
                  {{ t('backend.drawer.dbLockedMark') }}
                </span>
              </label>
            </div>
          </div>
        </section>

        <!-- Payload & schema -->
        <section data-payload-section class="flex flex-col gap-2 border-t border-mf-border pt-3">
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('backend.drawer.schemaSection') }}</h4>
          <label for="binding-request-schema" class="text-[10px] font-medium text-mf-muted">
            {{ t('backend.drawer.requestSchema') }}
          </label>
          <textarea
            id="binding-request-schema"
            v-model="form.requestSchemaJson"
            rows="4"
            spellcheck="false"
            :disabled="bindingLocked"
            :placeholder="t('backend.drawer.requestSchemaHint')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[11px] text-mf-text disabled:opacity-60"
          ></textarea>
          <p class="text-[10px] text-mf-muted">{{ t('backend.drawer.requestSchemaHint') }}</p>

          <label for="binding-response-schema" class="text-[10px] font-medium text-mf-muted">
            {{ t('backend.drawer.responseSchema') }}
          </label>
          <textarea
            id="binding-response-schema"
            v-model="form.responseSchemaJson"
            rows="4"
            spellcheck="false"
            :disabled="bindingLocked"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[11px] text-mf-text disabled:opacity-60"
          ></textarea>
          <p class="text-[10px] text-mf-muted">{{ t('backend.drawer.responseSchemaHint') }}</p>

          <label for="binding-error-handling" class="text-[10px] font-medium text-mf-muted">
            {{ t('backend.drawer.errorHandling') }}
          </label>
          <textarea
            id="binding-error-handling"
            v-model="form.errorHandlingJson"
            rows="2"
            spellcheck="false"
            :disabled="bindingLocked"
            :placeholder="t('backend.drawer.errorHandlingHint')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[11px] text-mf-text disabled:opacity-60"
          ></textarea>

          <label for="binding-validation-json" class="text-[10px] font-medium text-mf-muted">
            {{ t('backend.drawer.validationJson') }}
          </label>
          <textarea
            id="binding-validation-json"
            v-model="form.validationJson"
            rows="2"
            spellcheck="false"
            :disabled="bindingLocked"
            :placeholder="t('backend.drawer.validationJsonHint')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[11px] text-mf-text disabled:opacity-60"
          ></textarea>
        </section>

        <!-- Aksi binding -->
        <section class="flex flex-wrap items-center gap-1.5 border-t border-mf-border pt-3">
          <button
            type="button"
            data-action="save-binding"
            :disabled="bindingBusy || bindingLocked"
            class="inline-flex items-center gap-1 rounded-md bg-mf-primary px-2.5 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-50"
            @click="saveBinding"
          >
            <i class="bx bx-save" aria-hidden="true"></i>
            {{ bindingBusy ? t('backend.drawer.bindingSaving') : t('backend.drawer.bindingSave') }}
          </button>
          <button
            v-if="selectedBindingId && !bindingLocked"
            type="button"
            data-action="lock-binding"
            :disabled="bindingBusy"
            class="rounded-md border border-mf-border px-2.5 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-50"
            @click="openConfirm('lock-binding')"
          >
            {{ t('backend.drawer.bindingLock') }}
          </button>
          <button
            v-if="selectedBindingId && bindingLocked"
            type="button"
            data-action="unlock-binding"
            :disabled="bindingBusy"
            class="rounded-md border border-mf-inspect/60 px-2.5 py-1.5 text-[12px] font-medium text-mf-inspect hover:bg-mf-inspect/10 disabled:opacity-50"
            @click="openConfirm('unlock-binding')"
          >
            {{ t('backend.drawer.bindingUnlock') }}
          </button>
          <button
            v-if="selectedBindingId && !bindingLocked"
            type="button"
            data-action="delete-binding"
            :disabled="bindingBusy"
            class="rounded-md border border-mf-danger/50 px-2.5 py-1.5 text-[12px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-50"
            @click="openConfirm('delete-binding')"
          >
            {{ t('backend.drawer.bindingDelete') }}
          </button>
        </section>

        <!-- Validation rules -->
        <section class="border-t border-mf-border pt-3">
          <ValidationRulesPanel :project-id="projectId" :binding-id="selectedBindingId ?? ''" />
        </section>

        <!-- Endpoint tester -->
        <section data-tester-section class="border-t border-mf-border pt-3">
          <TesterPanel
            :project-id="projectId"
            :node-key="node.nodeKey"
            :page-id="pageId"
            :binding-id="selectedBindingId ?? ''"
            :default-method="selectedEndpoint?.method ?? ''"
            :default-route="selectedEndpoint?.route ?? ''"
          />
        </section>
      </template>
    </div>

    <ModalDialog
      v-if="confirmAction && confirmContent"
      :title="confirmContent.title"
      @close="closeConfirm"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">{{ confirmContent.body }}</p>
        <p
          v-if="confirmError"
          role="alert"
          data-confirm-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
        >
          {{ confirmError }}
        </p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="cancel-confirm"
            :disabled="confirmBusy"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-60"
            @click="closeConfirm"
          >
            {{ t('backend.drawer.cancel') }}
          </button>
          <button
            type="button"
            data-action="confirm-action"
            :disabled="confirmBusy"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="runConfirmed"
          >
            {{ t('backend.drawer.confirmYes') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </aside>
</template>
