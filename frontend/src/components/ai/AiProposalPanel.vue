<script setup lang="ts">
import { reactive, ref } from 'vue'
import { AiProposalPreviewHtml } from '../../../wailsjs/go/main/App'
import type { features } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { renderMarkdown } from '../../lib/markdown'
import { t } from '../../i18n'
import { useAiFeaturesStore } from '../../stores/aiFeatures'
import ModalDialog from '../common/ModalDialog.vue'
import SandboxFrame from '../canvas/SandboxFrame.vue'

const props = defineProps<{
  projectId: string
  proposals: features.Proposal[]
  loading: boolean
  error: string | null
  emptyText?: string
  compact?: boolean
}>()

const emit = defineEmits<{
  (e: 'decided', proposal: features.Proposal, action: 'approved' | 'rejected'): void
}>()

const store = useAiFeaturesStore()

const editingId = ref<string | null>(null)
const editText = ref('')
const editError = ref<string | null>(null)
const edited = reactive<Record<string, Record<string, unknown>>>({})

const confirm = ref<{ mode: 'approve' | 'reject'; proposal: features.Proposal } | null>(null)
const note = ref('')
const localError = ref<string | null>(null)

const previews = reactive<Record<string, string>>({})
const previewOpen = reactive<Record<string, boolean>>({})
const previewBusy = ref<string | null>(null)
const previewError = reactive<Record<string, string>>({})

function typeLabel(type: string): string {
  const key = `ai.proposal.type.${type}`
  const label = t(key)
  return label === key ? type : label
}

function formatTime(iso: string): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  try {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'short' }).format(date)
  } catch {
    return iso
  }
}

function payloadOf(p: features.Proposal): Record<string, any> {
  const stored = edited[p.id]
  if (stored) return stored
  return (p.payload ?? {}) as Record<string, any>
}

function previewOf(p: features.Proposal): Record<string, any> {
  return asRecord(p.preview)
}

function asRecord(v: unknown): Record<string, any> {
  return v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, any>) : {}
}

function asArray(v: unknown): any[] {
  return Array.isArray(v) ? (v as any[]) : []
}

function asString(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

function pretty(v: unknown): string {
  try {
    return JSON.stringify(v ?? {}, null, 2)
  } catch {
    return String(v)
  }
}

function valueText(v: unknown): string {
  if (v === undefined || v === null) return '—'
  if (typeof v === 'string') return v === '' ? '—' : v
  return pretty(v)
}

function decisionActionLabel(action: string): string {
  if (action === 'update') return t('ai.proposal.decisionUpdate')
  if (action === 'supersede') return t('ai.proposal.decisionSupersede')
  return t('ai.proposal.decisionCreate')
}

function bindingPayload(p: features.Proposal): Record<string, any> {
  return asRecord(payloadOf(p).binding)
}

function endpointInfo(p: features.Proposal): { isNew: boolean; method: string; route: string } {
  const payload = payloadOf(p)
  const ep = asRecord(payload.endpoint)
  if (asString(payload.endpoint_id) !== '') {
    return { isNew: false, method: '', route: asString(payload.endpoint_id) }
  }
  return { isNew: true, method: asString(ep.method), route: asString(ep.route) }
}

function designPreview(p: features.Proposal): { tokens: Record<string, any>[]; components: Record<string, any>[] } {
  const preview = previewOf(p)
  return { tokens: asArray(preview.tokens).map(asRecord), components: asArray(preview.components).map(asRecord) }
}

function startEdit(p: features.Proposal): void {
  editingId.value = p.id
  editText.value = JSON.stringify(payloadOf(p), null, 2)
  editError.value = null
}

function cancelEdit(): void {
  editingId.value = null
  editError.value = null
}

function saveEdit(p: features.Proposal): void {
  let parsed: unknown
  try {
    parsed = JSON.parse(editText.value)
  } catch {
    editError.value = t('ai.proposal.editInvalid')
    return
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    editError.value = t('ai.proposal.editInvalid')
    return
  }
  edited[p.id] = parsed as Record<string, unknown>
  delete previews[p.id]
  previewOpen[p.id] = false
  editingId.value = null
  editError.value = null
}

async function togglePreview(p: features.Proposal): Promise<void> {
  if (previewOpen[p.id]) {
    previewOpen[p.id] = false
    return
  }
  previewOpen[p.id] = true
  if (previews[p.id]) return
  previewBusy.value = p.id
  previewError[p.id] = ''
  try {
    const html = await call(AiProposalPreviewHtml, props.projectId, p.id)
    previews[p.id] = typeof html === 'string' ? html : ''
  } catch (e) {
    previewError[p.id] = toApiError(e).message
  } finally {
    if (previewBusy.value === p.id) previewBusy.value = null
  }
}

function askDecide(mode: 'approve' | 'reject', p: features.Proposal): void {
  localError.value = null
  note.value = ''
  confirm.value = { mode, proposal: p }
}

function closeConfirm(): void {
  if (store.busyId) return
  confirm.value = null
  localError.value = null
}

async function runConfirm(): Promise<void> {
  const current = confirm.value
  if (!current || store.busyId) return
  const id = current.proposal.id
  const editedPayload = current.mode === 'approve' ? (edited[id] ?? null) : null
  const res =
    current.mode === 'approve'
      ? await store.approve(id, editedPayload, note.value.trim())
      : await store.reject(id, note.value.trim())
  if (!res.ok) {
    localError.value = res.message ?? store.actionError ?? t('ai.generation.errorPrefix')
    return
  }
  if (current.mode === 'approve') delete edited[id]
  delete previews[id]
  previewOpen[id] = false
  confirm.value = null
  emit('decided', current.proposal, current.mode === 'approve' ? 'approved' : 'rejected')
}
</script>

<template>
  <div data-ai-proposal-panel class="flex min-w-0 flex-col gap-2">
    <p
      v-if="loading && proposals.length === 0"
      role="status"
      data-ai-proposals-loading
      class="flex items-center gap-2 text-[12px] text-mf-muted"
    >
      <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
      {{ t('common.loading') }}
    </p>
    <p
      v-else-if="error"
      role="alert"
      data-ai-proposals-error
      class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
    >
      {{ error }}
    </p>
    <p
      v-else-if="proposals.length === 0"
      data-ai-proposals-empty
      class="rounded-md border border-dashed border-mf-border px-3 py-3 text-center text-[12px] text-mf-muted"
    >
      {{ emptyText || t('ai.proposal.empty') }}
    </p>

    <p
      v-if="store.actionError"
      role="alert"
      data-ai-action-error
      class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
    >
      {{ store.actionError }}
    </p>

    <article
      v-for="p in proposals"
      :key="p.id"
      :data-ai-proposal-id="p.id"
      :data-proposal-type="p.type"
      class="flex min-w-0 flex-col gap-2 rounded-lg border border-mf-border bg-mf-app p-3"
    >
      <header class="flex flex-wrap items-start justify-between gap-2">
        <div class="flex min-w-0 flex-1 flex-col gap-1">
          <div class="flex flex-wrap items-center gap-1.5">
            <span
              data-proposal-type-badge
              class="rounded-full border border-mf-primary/50 bg-mf-primary/10 px-1.5 py-0.5 text-[10px] font-medium text-mf-primary"
            >
              {{ typeLabel(p.type) }}
            </span>
            <span
              data-proposal-pending-badge
              class="rounded-full border border-mf-inspect/50 bg-mf-inspect/10 px-1.5 py-0.5 text-[10px] font-medium text-mf-inspect"
            >
              {{ t('ai.proposal.pendingBadge') }}
            </span>
            <span
              v-if="edited[p.id]"
              data-proposal-edited-badge
              class="rounded-full border border-mf-border bg-mf-surface px-1.5 py-0.5 text-[10px] font-medium text-mf-muted"
            >
              {{ t('ai.proposal.editedBadge') }}
            </span>
          </div>
          <h4 class="break-words text-[13px] font-semibold text-mf-text">{{ p.title }}</h4>
          <p class="flex flex-wrap gap-x-2 gap-y-0.5 font-mono text-[10px] text-mf-muted">
            <span>{{ t('ai.proposal.source') }}: {{ p.sourceRef || '—' }}</span>
            <span v-if="p.taskId">{{ t('ai.proposal.task') }}: {{ p.taskId.slice(0, 8) }}</span>
            <time :datetime="p.createdAt">{{ formatTime(p.createdAt) }}</time>
          </p>
        </div>
      </header>

      <!-- Mode edit payload JSON -->
      <div v-if="editingId === p.id" data-ai-proposal-edit-form class="flex flex-col gap-1.5">
        <p class="text-[11px] text-mf-muted">{{ t('ai.proposal.editHint') }}</p>
        <textarea
          v-model="editText"
          data-ai-proposal-edit
          rows="10"
          spellcheck="false"
          class="w-full rounded-md border border-mf-border bg-mf-surface px-2.5 py-2 font-mono text-[11px] text-mf-text"
        ></textarea>
        <p
          v-if="editError"
          role="alert"
          data-ai-edit-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[11px] text-mf-danger"
        >
          {{ editError }}
        </p>
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            data-action="ai-edit-save"
            class="rounded-md bg-mf-primary px-2.5 py-1 text-[11px] font-medium text-white hover:opacity-90"
            @click="saveEdit(p)"
          >
            {{ t('ai.proposal.saveEdit') }}
          </button>
          <button
            type="button"
            data-action="ai-edit-cancel"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-surface"
            @click="cancelEdit"
          >
            {{ t('ai.proposal.cancelEdit') }}
          </button>
        </div>
      </div>

      <!-- Isi usulan per jenis -->
      <div v-else data-proposal-body class="flex min-w-0 flex-col gap-2 text-[12px] text-mf-text">
        <!-- The Idea insights -->
        <template v-if="p.type === 'idea_insight'">
          <div v-if="asArray(payloadOf(p).missing).length > 0" data-proposal-missing>
            <h5 class="mb-0.5 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.missing') }}</h5>
            <ul class="flex list-disc flex-col gap-0.5 pl-4">
              <li v-for="(m, idx) in asArray(payloadOf(p).missing)" :key="idx" class="break-words">
                <span class="font-medium">{{ asString(asRecord(m).area) }}</span>: {{ asString(asRecord(m).description) }}
                <span v-if="asString(asRecord(m).suggestion)" class="text-mf-muted"> — {{ asString(asRecord(m).suggestion) }}</span>
              </li>
            </ul>
          </div>
          <div v-if="asArray(payloadOf(p).risks).length > 0" data-proposal-risks>
            <h5 class="mb-0.5 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.risks') }}</h5>
            <ul class="flex list-disc flex-col gap-0.5 pl-4">
              <li v-for="(r, idx) in asArray(payloadOf(p).risks)" :key="idx" class="break-words">
                <span class="font-medium">{{ asString(asRecord(r).title) }}</span>: {{ asString(asRecord(r).description) }}
                <span v-if="asString(asRecord(r).mitigation)" class="text-mf-muted"> — {{ asString(asRecord(r).mitigation) }}</span>
              </li>
            </ul>
          </div>
          <div v-if="asString(payloadOf(p).document)" data-proposal-document>
            <h5 class="mb-0.5 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.document') }}</h5>
            <div
              class="markdown-body max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-md border border-mf-border bg-mf-surface p-2.5 text-[12px]"
              v-html="renderMarkdown(asString(payloadOf(p).document))"
            ></div>
          </div>
          <p
            v-if="
              asArray(payloadOf(p).missing).length === 0 &&
              asArray(payloadOf(p).risks).length === 0 &&
              !asString(payloadOf(p).document)
            "
            class="text-mf-muted"
          >
            {{ t('ai.proposal.noChange') }}
          </p>
        </template>

        <!-- Keputusan arsitektur -->
        <template v-else-if="p.type === 'decision'">
          <dl class="grid grid-cols-[110px_minmax(0,1fr)] gap-x-2 gap-y-1">
            <dt class="text-mf-muted">{{ t('ai.proposal.decisionAction') }}</dt>
            <dd data-proposal-decision-action>{{ decisionActionLabel(asString(payloadOf(p).action)) }}</dd>
            <dt class="text-mf-muted">Title</dt>
            <dd class="break-words">{{ asString(payloadOf(p).title) }}</dd>
            <dt class="text-mf-muted">Description</dt>
            <dd class="break-words">{{ asString(payloadOf(p).description) }}</dd>
            <dt class="text-mf-muted">Rationale</dt>
            <dd class="break-words">{{ asString(payloadOf(p).rationale) }}</dd>
            <template v-if="asArray(payloadOf(p).alternatives).length > 0">
              <dt class="text-mf-muted">{{ t('ai.proposal.alternatives') }}</dt>
              <dd>
                <ul class="list-disc pl-4">
                  <li v-for="(alt, idx) in asArray(payloadOf(p).alternatives)" :key="idx" class="break-words">{{ alt }}</li>
                </ul>
              </dd>
            </template>
            <template v-if="asString(payloadOf(p).target_decision_id)">
              <dt class="text-mf-muted">{{ t('ai.proposal.targetDecision') }}</dt>
              <dd class="font-mono text-[11px]">{{ asString(payloadOf(p).target_decision_id) }}</dd>
            </template>
          </dl>
        </template>

        <!-- Diagram arsitektur -->
        <template v-else-if="p.type === 'architecture_diagram'">
          <p class="break-words font-medium">{{ asString(payloadOf(p).title) }}</p>
          <p class="text-[11px] text-mf-muted">{{ t('ai.proposal.diagramSource') }} ({{ asString(payloadOf(p).kind) || 'mermaid' }})</p>
          <pre
            data-proposal-diagram-source
            class="max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-mf-border bg-mf-surface p-2 font-mono text-[11px] text-mf-text"
          >{{ asString(payloadOf(p).source) }}</pre>
        </template>

        <!-- Patch Design System -->
        <template v-else-if="p.type === 'design_tokens_patch'">
          <div v-if="designPreview(p).tokens.length > 0" data-proposal-token-diff>
            <h5 class="mb-1 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.diffTokens') }}</h5>
            <div class="overflow-x-auto">
              <table class="w-full border-collapse text-left text-[11px]">
                <thead>
                  <tr class="text-mf-muted">
                    <th class="border-b border-mf-border py-1 pr-2 font-medium">{{ t('ai.proposal.tokenAction') }}</th>
                    <th class="border-b border-mf-border py-1 pr-2 font-medium">{{ t('ai.proposal.tokenKey') }}</th>
                    <th class="border-b border-mf-border py-1 pr-2 font-medium">{{ t('ai.proposal.before') }}</th>
                    <th class="border-b border-mf-border py-1 font-medium">{{ t('ai.proposal.after') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="(tok, idx) in designPreview(p).tokens" :key="idx" :data-token-diff="tok.tokenKey">
                    <td class="border-b border-mf-border/60 py-1 pr-2 font-mono">{{ tok.action }}</td>
                    <td class="border-b border-mf-border/60 py-1 pr-2 font-mono break-all">{{ tok.tokenKey }}</td>
                    <td class="border-b border-mf-border/60 py-1 pr-2 break-all" data-diff-before>
                      {{ tok.before ? valueText(tok.before.value) : '—' }}
                    </td>
                    <td class="border-b border-mf-border/60 py-1 break-all" data-diff-after>
                      {{ tok.after ? valueText(tok.after.value) : '—' }}
                      <span v-if="tok.note" class="block text-[10px] text-mf-danger">{{ tok.note }}</span>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
          <div v-if="designPreview(p).components.length > 0" data-proposal-component-diff>
            <h5 class="mb-1 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.diffComponents') }}</h5>
            <ul class="flex flex-col gap-1">
              <li
                v-for="(comp, idx) in designPreview(p).components"
                :key="idx"
                :data-component-diff="comp.componentKey"
                class="rounded-md border border-mf-border bg-mf-surface p-2"
              >
                <p class="font-mono text-[11px] font-medium">{{ comp.componentKey }}</p>
                <p class="text-[11px] text-mf-muted">
                  {{ t('ai.proposal.changedFields') }}:
                  {{ asArray(comp.changed).length ? asArray(comp.changed).join(', ') : t('ai.proposal.noChange') }}
                  · {{ t('ai.proposal.versionAfter') }}: v{{ comp.versionAfter }}
                </p>
                <p v-if="comp.note" class="text-[11px] text-mf-danger">{{ comp.note }}</p>
              </li>
            </ul>
          </div>
          <pre
            v-if="designPreview(p).tokens.length === 0 && designPreview(p).components.length === 0"
            class="max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-mf-border bg-mf-surface p-2 font-mono text-[11px]"
          >{{ pretty(payloadOf(p)) }}</pre>
        </template>

        <!-- Generate / modifikasi halaman UI -->
        <template v-else-if="p.type === 'ui_page_generation'">
          <p class="break-words">
            <span class="text-mf-muted">{{ previewOf(p).isNewPage ? t('ai.proposal.pageNew') : t('ai.proposal.pageExisting') }}:</span>
            <strong>{{ asString(previewOf(p).pageName) || asString(payloadOf(p).name) || '—' }}</strong>
            <span v-if="asString(previewOf(p).route) || asString(payloadOf(p).route)" class="font-mono">
              ({{ asString(previewOf(p).route) || asString(payloadOf(p).route) }})
            </span>
          </p>
          <p v-if="previewOf(p).currentVersion" class="text-[11px] text-mf-muted">
            versi saat ini: {{ previewOf(p).currentVersion }} → versi baru saat disetujui
          </p>
          <p v-if="asString(previewOf(p).notes) || asString(payloadOf(p).notes)" class="break-words text-[11px] text-mf-muted">
            {{ t('ai.proposal.notes') }}: {{ asString(previewOf(p).notes) || asString(payloadOf(p).notes) }}
          </p>
          <p v-if="asArray(previewOf(p).removedNodeKeys).length > 0" class="break-words font-mono text-[11px] text-mf-muted">
            {{ t('ai.proposal.removedKeys', { keys: asArray(previewOf(p).removedNodeKeys).join(', ') }) }}
          </p>
          <p
            v-if="asArray(previewOf(p).lostNodeKeys).length > 0"
            data-proposal-lost-keys
            class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[11px] text-mf-danger"
          >
            {{ t('ai.proposal.lostKeysWarning', { keys: asArray(previewOf(p).lostNodeKeys).join(', ') }) }}
          </p>
          <p class="text-[11px] text-mf-muted">
            {{ asString(payloadOf(p).html).length }} karakter HTML
          </p>
        </template>

        <!-- Usulan UX flow/state -->
        <template v-else-if="p.type === 'ux_suggestion'">
          <div v-if="asArray(payloadOf(p).states).length > 0" data-proposal-ux-states>
            <h5 class="mb-0.5 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.states') }}</h5>
            <ul class="list-disc pl-4 font-mono text-[11px]">
              <li v-for="(st, idx) in asArray(payloadOf(p).states)" :key="idx" class="break-all">
                {{ asString(asRecord(st).node_key) }} · {{ asString(asRecord(st).state) }}
              </li>
            </ul>
          </div>
          <div v-if="asArray(payloadOf(p).interactions).length > 0" data-proposal-ux-interactions>
            <h5 class="mb-0.5 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.interactions') }}</h5>
            <ul class="list-disc pl-4 font-mono text-[11px]">
              <li v-for="(ix, idx) in asArray(payloadOf(p).interactions)" :key="idx" class="break-all">
                {{ asString(asRecord(ix).node_key) }} · {{ asString(asRecord(ix).event) }} → {{ asString(asRecord(ix).effect_type) }}
                {{ asString(asRecord(ix).target) }}
              </li>
            </ul>
          </div>
          <div v-if="asArray(payloadOf(p).flow).length > 0" data-proposal-ux-flow>
            <h5 class="mb-0.5 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.flow') }}</h5>
            <ul class="list-disc pl-4 font-mono text-[11px]">
              <li v-for="(tr, idx) in asArray(payloadOf(p).flow)" :key="idx" class="break-all">
                {{ asString(asRecord(tr).from_node) }} —{{ asString(asRecord(tr).event) }}→ {{ asString(asRecord(tr).to_page) }}
              </li>
            </ul>
          </div>
        </template>

        <!-- Usulan binding backend -->
        <template v-else-if="p.type === 'binding_draft'">
          <p class="font-mono text-[11px]">node: {{ asString(payloadOf(p).node_key) }}</p>
          <p class="font-mono text-[11px]">
            {{ endpointInfo(p).isNew ? t('ai.proposal.endpointNew') : t('ai.proposal.endpointExisting') }}:
            <template v-if="endpointInfo(p).isNew">{{ endpointInfo(p).method }} {{ endpointInfo(p).route }}</template>
            <template v-else>{{ endpointInfo(p).route }}</template>
          </p>
          <div v-for="field in (['request_schema', 'response_schema', 'db_mapping', 'error_handling'] as const)" :key="field" class="flex flex-col gap-0.5">
            <h5 class="text-[11px] font-semibold text-mf-muted">
              {{
                field === 'request_schema'
                  ? t('ai.proposal.requestSchema')
                  : field === 'response_schema'
                    ? t('ai.proposal.responseSchema')
                    : field === 'db_mapping'
                      ? t('ai.proposal.dbMapping')
                      : t('ai.proposal.errorHandling')
              }}
            </h5>
            <pre
              :data-proposal-field="field"
              class="max-h-32 overflow-auto whitespace-pre-wrap break-all rounded-md border border-mf-border bg-mf-surface p-2 font-mono text-[11px]"
            >{{ pretty(bindingPayload(p)[field] ?? {}) }}</pre>
          </div>
          <div v-if="asArray(bindingPayload(p).validation).length > 0" data-proposal-field="validation">
            <h5 class="mb-0.5 text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.validation') }}</h5>
            <ul class="list-disc pl-4 font-mono text-[11px]">
              <li v-for="(r, idx) in asArray(bindingPayload(p).validation)" :key="idx" class="break-all">
                {{ asString(asRecord(r).field) }} · {{ asString(asRecord(r).rule) }}
                {{ asString(asRecord(r).value) }} {{ asString(asRecord(r).message) }}
              </li>
            </ul>
          </div>
        </template>

        <!-- Rencana perbaikan error -->
        <template v-else-if="p.type === 'error_fix'">
          <div>
            <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.analysis') }}</h5>
            <p class="break-words">{{ asString(payloadOf(p).analysis) }}</p>
          </div>
          <div>
            <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.rootCause') }}</h5>
            <p class="break-words">{{ asString(payloadOf(p).root_cause) }}</p>
          </div>
          <div v-if="asArray(payloadOf(p).proposed_changes).length > 0" data-proposal-fix-changes>
            <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.proposedChanges') }}</h5>
            <ul class="flex list-disc flex-col gap-1 pl-4">
              <li v-for="(ch, idx) in asArray(payloadOf(p).proposed_changes)" :key="idx" class="break-words">
                <span class="font-mono text-[11px] font-medium">{{ asString(asRecord(ch).file) }}</span>:
                {{ asString(asRecord(ch).description) }}
                <pre
                  v-if="asString(asRecord(ch).diff)"
                  class="mt-1 max-h-32 overflow-auto whitespace-pre-wrap break-all rounded border border-mf-border bg-mf-surface p-2 font-mono text-[11px]"
                >{{ asString(asRecord(ch).diff) }}</pre>
              </li>
            </ul>
          </div>
          <div v-if="asArray(payloadOf(p).verification_steps).length > 0" data-proposal-fix-steps>
            <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('ai.proposal.verificationSteps') }}</h5>
            <ol class="list-decimal pl-4">
              <li v-for="(step, idx) in asArray(payloadOf(p).verification_steps)" :key="idx" class="break-words">{{ step }}</li>
            </ol>
          </div>
          <p
            data-proposal-fix-note
            class="rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-2.5 py-1.5 text-[11px] text-mf-text"
          >
            {{ t('ai.proposal.fixNotApplied') }}
          </p>
        </template>

        <!-- Fallback PAYLOAD JSON -->
        <pre
          v-else
          class="max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-mf-border bg-mf-surface p-2 font-mono text-[11px]"
        >{{ pretty(payloadOf(p)) }}</pre>
      </div>

      <footer v-if="editingId !== p.id" class="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          data-action="ai-proposal-approve"
          :disabled="store.busyId === p.id"
          class="rounded-md bg-mf-primary px-2.5 py-1 text-[11px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          @click="askDecide('approve', p)"
        >
          {{ store.busyId === p.id ? t('ai.proposal.busy') : t('ai.proposal.approve') }}
        </button>
        <button
          type="button"
          data-action="ai-proposal-reject"
          :disabled="store.busyId === p.id"
          class="rounded-md border border-mf-danger/50 px-2.5 py-1 text-[11px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:cursor-not-allowed disabled:opacity-60"
          @click="askDecide('reject', p)"
        >
          {{ t('ai.proposal.reject') }}
        </button>
        <button
          type="button"
          data-action="ai-proposal-edit"
          :disabled="store.busyId === p.id"
          class="rounded-md border border-mf-border px-2.5 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-surface disabled:cursor-not-allowed disabled:opacity-60"
          @click="startEdit(p)"
        >
          {{ t('ai.proposal.edit') }}
        </button>
        <button
          v-if="p.type === 'ui_page_generation'"
          type="button"
          data-action="ai-proposal-preview"
          class="rounded-md border border-mf-border px-2.5 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-surface"
          @click="togglePreview(p)"
        >
          {{ previewOpen[p.id] ? t('ai.proposal.hidePreview') : t('ai.proposal.preview') }}
        </button>
      </footer>

      <div v-if="previewOpen[p.id] && editingId !== p.id" data-proposal-preview class="flex flex-col gap-1.5">
        <p v-if="previewBusy === p.id" role="status" class="flex items-center gap-2 text-[11px] text-mf-muted">
          <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
          {{ t('ai.proposal.previewLoading') }}
        </p>
        <p
          v-else-if="previewError[p.id]"
          role="alert"
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[11px] text-mf-danger"
        >
          {{ t('ai.proposal.previewError') }} {{ previewError[p.id] }}
        </p>
        <div v-else-if="previews[p.id]" class="h-[320px] overflow-hidden rounded-md border border-mf-border bg-mf-canvas">
          <SandboxFrame :srcdoc="previews[p.id]" :title="t('ai.proposal.preview')" />
        </div>
      </div>
    </article>

    <ModalDialog
      v-if="confirm"
      :title="confirm.mode === 'approve' ? t('ai.proposal.approveTitle') : t('ai.proposal.rejectTitle')"
      @close="closeConfirm"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">
          {{
            confirm.mode === 'approve'
              ? t('ai.proposal.approveBody', { title: confirm.proposal.title })
              : t('ai.proposal.rejectBody', { title: confirm.proposal.title })
          }}
        </p>
        <p
          v-if="localError"
          role="alert"
          data-ai-confirm-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
        >
          {{ localError }}
        </p>
        <div class="flex flex-col gap-1">
          <label for="ai-proposal-note" class="text-[11px] font-medium text-mf-muted">
            {{ t('ai.proposal.noteLabel') }}
          </label>
          <textarea
            id="ai-proposal-note"
            v-model="note"
            rows="2"
            :placeholder="t('ai.proposal.notePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 text-[12px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="ai-proposal-cancel"
            :disabled="store.busyId === confirm.proposal.id"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-60"
            @click="closeConfirm"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            :data-action="confirm.mode === 'approve' ? 'ai-proposal-approve-confirm' : 'ai-proposal-reject-confirm'"
            :disabled="store.busyId === confirm.proposal.id"
            class="rounded-md px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            :class="confirm.mode === 'approve' ? 'bg-mf-primary' : 'bg-mf-danger'"
            @click="runConfirm"
          >
            {{
              store.busyId === confirm.proposal.id
                ? t('ai.proposal.busy')
                : confirm.mode === 'approve'
                  ? t('ai.proposal.confirmApprove')
                  : t('ai.proposal.confirmReject')
            }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </div>
</template>
