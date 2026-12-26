<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  ArchitectureDocumentApprove,
  ArchitectureDocumentRevise,
  DecisionsUnlock,
} from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'

const props = defineProps<{
  projectId: string
  doc: architecture.Document
  messages: architecture.DocumentMessage[]
  lockedDecisions: architecture.Decision[]
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'retry'): void
}>()

const actionError = ref<string | null>(null)
const busy = ref<'approve' | null>(null)
const unlockBusyId = ref<string | null>(null)
const reviseBusy = ref(false)
const reviseText = ref('')

function contentObject(doc: architecture.Document): Record<string, unknown> {
  const raw: unknown = (doc as unknown as { content?: unknown }).content
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    return raw as Record<string, unknown>
  }
  if (typeof raw === 'string') {
    try {
      const parsed: unknown = JSON.parse(raw)
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        return parsed as Record<string, unknown>
      }
    } catch {
      return {}
    }
  }
  if (Array.isArray(raw)) {
    try {
      const text = new TextDecoder().decode(new Uint8Array(raw as number[]))
      const parsed: unknown = JSON.parse(text)
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        return parsed as Record<string, unknown>
      }
    } catch {
      return {}
    }
  }
  return {}
}

const content = computed<Record<string, unknown>>(() => contentObject(props.doc))

const decisions = computed<Record<string, unknown>[]>(() => {
  if (props.doc.tab !== 'decisions') return []
  const value = content.value.decisions
  return Array.isArray(value) ? (value as Record<string, unknown>[]) : []
})

const entries = computed<Record<string, unknown>[]>(() => {
  if (props.doc.tab !== 'structure') return []
  const value = content.value.entries
  return Array.isArray(value) ? (value as Record<string, unknown>[]) : []
})

const modules = computed<Record<string, unknown>[]>(() => {
  if (props.doc.tab !== 'structure') return []
  const value = content.value.modules
  return Array.isArray(value) ? (value as Record<string, unknown>[]) : []
})

const dbTitle = computed(() => (typeof content.value.title === 'string' ? content.value.title : ''))
const dbSource = computed(() => (typeof content.value.source === 'string' ? content.value.source : ''))
const dbNotes = computed(() => (typeof content.value.notes === 'string' ? content.value.notes : ''))
const structureSummary = computed(() =>
  typeof content.value.summary === 'string' ? content.value.summary : '',
)

function isDocEmpty(doc: architecture.Document): boolean {
  const obj = contentObject(doc)
  switch (doc.tab) {
    case 'decisions':
      return !Array.isArray(obj.decisions) || (obj.decisions as unknown[]).length < 1
    case 'structure': {
      const entriesValue = Array.isArray(obj.entries) ? obj.entries : []
      const modulesValue = Array.isArray(obj.modules) ? obj.modules : []
      return entriesValue.length < 1 || modulesValue.length < 1
    }
    case 'db_diagram': {
      const title = typeof obj.title === 'string' ? obj.title.trim() : ''
      const source = typeof obj.source === 'string' ? obj.source.trim() : ''
      return title === '' || source === '' || !source.startsWith('erDiagram')
    }
    default:
      return true
  }
}

const tabTitle = computed(() => {
  switch (props.doc.tab) {
    case 'decisions':
      return t('architecture.tabs.decisions')
    case 'structure':
      return t('architecture.tabs.structure')
    case 'db_diagram':
      return t('architecture.tabs.dbDiagram')
    default:
      return props.doc.tab
  }
})

const statusLabel = computed(() =>
  props.doc.status === 'final'
    ? t('architecture.doc.final', { version: props.doc.version })
    : t('architecture.doc.draft', { version: props.doc.version }),
)
const approveDisabled = computed(
  () =>
    props.loading ||
    busy.value !== null ||
    reviseBusy.value ||
    props.doc.status === 'final' ||
    isDocEmpty(props.doc),
)
const reviseDisabled = computed(
  () => props.loading || busy.value !== null || reviseBusy.value || reviseText.value.trim() === '',
)
const lockedCodes = computed(() =>
  props.lockedDecisions.map((d) => d.decisionCode || d.title).join(', '),
)

function errorMessage(e: unknown): string {
  return toApiError(e).message
}

async function approve() {
  if (approveDisabled.value) return
  actionError.value = null
  busy.value = 'approve'
  try {
    await call(ArchitectureDocumentApprove, props.projectId, props.doc.tab)
    emit('changed')
  } catch (e) {
    actionError.value = errorMessage(e)
  } finally {
    busy.value = null
  }
}

async function sendRevision() {
  const text = reviseText.value.trim()
  if (!text || reviseBusy.value || busy.value !== null) return
  actionError.value = null
  reviseBusy.value = true
  try {
    await call(ArchitectureDocumentRevise, props.projectId, props.doc.tab, text)
    reviseText.value = ''
    emit('changed')
  } catch (e) {
    actionError.value = errorMessage(e)
  } finally {
    reviseBusy.value = false
  }
}

async function unlock(decisionId: string) {
  if (unlockBusyId.value) return
  actionError.value = null
  unlockBusyId.value = decisionId
  try {
    await call(DecisionsUnlock, props.projectId, decisionId)
    emit('changed')
  } catch (e) {
    actionError.value = errorMessage(e)
  } finally {
    unlockBusyId.value = null
  }
}

function asText(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

function asList(value: unknown): string[] {
  return Array.isArray(value) ? (value as unknown[]).map((v) => String(v)) : []
}
</script>

<template>
  <div data-doc-panel class="flex flex-col gap-3">
    <p v-if="loading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('architecture.loading') }}
    </p>
    <div v-else-if="error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p role="alert" class="text-[13px] text-mf-danger">{{ error }}</p>
      <button
        type="button"
        data-action="retry-doc"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="emit('retry')"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else>
      <div
        v-if="doc.tab === 'decisions' && lockedDecisions.length > 0"
        data-locked-banner
        class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app p-3"
      >
        <p class="text-[12px] text-mf-muted">
          {{ t('architecture.doc.lockedBanner', { codes: lockedCodes }) }}
        </p>
        <div
          v-for="item in lockedDecisions"
          :key="item.id"
          class="flex flex-wrap items-center justify-between gap-2 text-[12px]"
        >
          <span class="text-mf-text">
            <span class="font-mono">{{ item.decisionCode }}</span> — {{ item.title }}
          </span>
          <button
            type="button"
            data-action="unlock-decision"
            :disabled="unlockBusyId !== null"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-surface disabled:opacity-60"
            @click="unlock(item.id)"
          >
            {{ unlockBusyId === item.id ? t('architecture.doc.unlocking') : t('architecture.doc.unlock') }}
          </button>
        </div>
      </div>

      <div class="flex flex-wrap items-start justify-between gap-2">
        <div class="min-w-0">
          <h3 class="text-[15px] font-semibold text-mf-text">{{ tabTitle }}</h3>
          <p class="mt-0.5 flex flex-wrap items-center gap-2 text-[12px] text-mf-muted">
            <span
              :data-doc-status="doc.status"
              class="inline-flex items-center rounded-full border border-mf-border bg-mf-app px-2 py-0.5 text-[11px] font-medium"
            >
              {{ statusLabel }}
            </span>
            <span>v<span data-doc-version>{{ doc.version }}</span></span>
            <span v-if="doc.approvedAt">{{ t('architecture.doc.approvedAt', { time: doc.approvedAt }) }}</span>
          </p>
        </div>
        <button
          type="button"
          data-action="approve-doc"
          :disabled="approveDisabled"
          :title="isDocEmpty(doc) ? t('architecture.doc.emptyApproveHint') : t('architecture.doc.approveHint')"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          @click="approve"
        >
          <i class="bx bx-check-shield" aria-hidden="true"></i>
          {{ busy === 'approve' ? t('architecture.doc.approveWorking') : t('architecture.doc.approve') }}
        </button>
      </div>

      <p v-if="doc.status === 'final'" class="text-[12px] text-mf-muted">
        {{ t('architecture.doc.finalHint', { version: doc.version + 1 }) }}
      </p>

      <p
        v-if="actionError"
        role="alert"
        class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ actionError }}
      </p>

      <!-- Isi dokumen keputusan -->
      <div v-if="doc.tab === 'decisions'" class="flex flex-col gap-2">
        <p v-if="decisions.length === 0" class="text-[13px] text-mf-muted">
          {{ t('architecture.doc.emptyDecisions') }}
        </p>
        <article
          v-for="(item, idx) in decisions"
          :key="asText(item.key) || String(idx)"
          class="rounded-md border border-mf-border bg-mf-app p-3"
        >
          <h4 class="text-[13px] font-semibold text-mf-text">
            <span v-if="asText(item.code)" class="mr-1 font-mono text-[11px] text-mf-muted">{{ asText(item.code) }}</span>
            {{ asText(item.title) }}
          </h4>
          <p class="mt-1 text-[11px] text-mf-muted">Key: <span class="font-mono">{{ asText(item.key) }}</span></p>
          <p v-if="asText(item.description)" class="mt-1.5 whitespace-pre-wrap text-[12px] text-mf-text">
            {{ asText(item.description) }}
          </p>
          <p v-if="asText(item.rationale)" class="mt-1 whitespace-pre-wrap text-[12px] text-mf-text">
            <span class="font-medium">{{ t('architecture.doc.rationale') }}:</span> {{ asText(item.rationale) }}
          </p>
          <div v-if="asList(item.alternatives).length > 0" class="mt-1.5">
            <p class="text-[11px] font-medium text-mf-muted">{{ t('architecture.doc.alternatives') }}</p>
            <ul class="list-disc pl-4 text-[12px] text-mf-text">
              <li v-for="alt in asList(item.alternatives)" :key="alt">{{ alt }}</li>
            </ul>
          </div>
        </article>
      </div>

      <!-- Isi dokumen struktur folder & modul -->
      <div v-else-if="doc.tab === 'structure'" class="flex flex-col gap-3">
        <p v-if="structureSummary" class="whitespace-pre-wrap text-[12px] text-mf-text">{{ structureSummary }}</p>
        <div>
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('architecture.doc.folderEntries') }}</h4>
          <p v-if="entries.length === 0" class="mt-1 text-[13px] text-mf-muted">
            {{ t('architecture.doc.emptyStructure') }}
          </p>
          <ul v-else class="mt-1 flex flex-col gap-1 text-[12px] text-mf-text">
            <li v-for="entry in entries" :key="asText(entry.path)">
              <span class="font-mono">{{ asText(entry.path) }}</span>
              <span class="text-mf-muted"> ({{ asText(entry.type) }})</span>
              <span v-if="asText(entry.description)" class="text-mf-muted"> — {{ asText(entry.description) }}</span>
            </li>
          </ul>
        </div>
        <div>
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('architecture.doc.modulesLabel') }}</h4>
          <p v-if="modules.length === 0" class="mt-1 text-[13px] text-mf-muted">
            {{ t('architecture.doc.emptyModules') }}
          </p>
          <div v-else class="mt-1 flex flex-col gap-2">
            <article
              v-for="mod in modules"
              :key="asText(mod.key) || asText(mod.name)"
              class="rounded-md border border-mf-border bg-mf-app p-3"
            >
              <h5 class="text-[13px] font-semibold text-mf-text">
                {{ asText(mod.name) }}
                <span class="ml-1 font-mono text-[11px] font-normal text-mf-muted">({{ asText(mod.key) }})</span>
              </h5>
              <p v-if="asText(mod.folder)" class="mt-1 text-[11px] text-mf-muted">
                {{ t('architecture.doc.folder') }}: <span class="font-mono">{{ asText(mod.folder) }}</span>
              </p>
              <p v-if="asText(mod.responsibility)" class="mt-1 text-[12px] text-mf-text">
                {{ asText(mod.responsibility) }}
              </p>
              <p v-if="asText(mod.description)" class="mt-1 whitespace-pre-wrap text-[12px] text-mf-text">
                {{ asText(mod.description) }}
              </p>
              <p v-if="asList(mod.dependsOn).length > 0" class="mt-1 text-[11px] text-mf-muted">
                {{ t('architecture.doc.dependsOn') }}: {{ asList(mod.dependsOn).join(', ') }}
              </p>
            </article>
          </div>
        </div>
      </div>

      <!-- Isi dokumen Diagram DB -->
      <div v-else-if="doc.tab === 'db_diagram'" class="flex flex-col gap-2">
        <p v-if="!dbSource.trim()" class="text-[13px] text-mf-muted">
          {{ t('architecture.doc.emptyDB') }}
        </p>
        <template v-else>
          <h4 class="text-[13px] font-semibold text-mf-text">{{ dbTitle }}</h4>
          <p v-if="dbNotes" class="whitespace-pre-wrap text-[12px] text-mf-text">{{ dbNotes }}</p>
          <pre
            data-doc-mermaid
            class="max-h-64 overflow-auto rounded-md border border-mf-border bg-mf-app p-3 font-mono text-[12px] text-mf-text"
          >{{ dbSource }}</pre>
        </template>
      </div>

      <!-- Chat revisi tab -->
      <section class="flex flex-col gap-2 border-t border-mf-border pt-3">
        <h4 class="text-[12px] font-semibold text-mf-text">{{ t('architecture.doc.revisionTitle') }}</h4>
        <div v-if="messages.length > 0" class="flex max-h-52 flex-col gap-2 overflow-y-auto">
          <article
            v-for="m in messages"
            :key="m.id"
            data-doc-message
            :data-role="m.role"
            class="rounded-md border px-3 py-2 text-[12px]"
            :class="m.role === 'user' ? 'border-mf-primary/30 bg-mf-primary/10' : 'border-mf-border bg-mf-app'"
          >
            <p class="mb-1 text-[11px] font-medium text-mf-muted">
              {{ m.role === 'user' ? t('architecture.you') : t('architecture.assistant') }}
            </p>
            <p class="whitespace-pre-wrap break-words text-mf-text">{{ m.content }}</p>
          </article>
        </div>
        <p v-if="reviseBusy" role="status" class="flex items-center gap-1.5 text-[12px] text-mf-muted">
          <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
          {{ t('architecture.doc.revising') }}
        </p>
        <label for="arch-doc-revise" class="sr-only">{{ t('architecture.doc.revisionTitle') }}</label>
        <textarea
          id="arch-doc-revise"
          v-model="reviseText"
          data-doc-revise-input
          :disabled="loading || busy !== null || reviseBusy"
          rows="2"
          maxlength="8000"
          :placeholder="t('architecture.doc.revisionPlaceholder')"
          class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[12px] text-mf-text placeholder:text-mf-muted"
        ></textarea>
        <div class="flex items-center justify-between gap-2">
          <span v-if="reviseText.trim() === ''" class="text-[11px] text-mf-muted">
            {{ t('architecture.doc.revisionEmpty') }}
          </span>
          <button
            type="button"
            data-action="revise-doc"
            :disabled="reviseDisabled"
            class="ml-auto inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
            @click="sendRevision"
          >
            <i class="bx bx-send" aria-hidden="true"></i>
            {{ reviseBusy ? t('architecture.doc.revisionSendWorking') : t('architecture.doc.revisionSend') }}
          </button>
        </div>
      </section>
    </template>
  </div>
</template>
