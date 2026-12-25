<script setup lang="ts">
import { ref, watch } from 'vue'
import {
  DebugErrorSave,
  EndpointMockOutcome,
  EndpointTest,
} from '../../../wailsjs/go/main/App'
import type { backend, debugx } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'

const props = defineProps<{
  projectId: string
  nodeKey: string
  pageId: string
  bindingId: string
  defaultMethod: string
  defaultRoute: string
}>()

const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'] as const

const method = ref<string>('GET')
const url = ref('')
const headersText = ref('{}')
const body = ref('')
const running = ref(false)
const savingDebug = ref(false)
const result = ref<backend.TestResult | null>(null)
const errorMessage = ref<string | null>(null)
const debugSaveMessage = ref<string | null>(null)
const debugSaveError = ref<string | null>(null)

function prefillFromEndpoint() {
  if (props.defaultMethod) method.value = props.defaultMethod
  const route = props.defaultRoute || ''
  url.value = route ? `http://127.0.0.1${route}` : ''
}

watch(
  () => [props.defaultMethod, props.defaultRoute],
  () => {
    // Hanya isi otomatis bila user belum mengubah URL secara manual atau route berubah.
    if (!url.value || url.value.startsWith('http://127.0.0.1')) {
      prefillFromEndpoint()
    } else if (props.defaultMethod) {
      method.value = props.defaultMethod
    }
  },
  { immediate: true },
)

watch(
  () => props.bindingId,
  () => {
    result.value = null
    errorMessage.value = null
    debugSaveMessage.value = null
    debugSaveError.value = null
  },
)

function parseHeaders(): Record<string, string> | null {
  const raw = headersText.value.trim()
  if (!raw) return {}
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return null
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null
  const out: Record<string, string> = {}
  for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
    if (typeof v !== 'string') return null
    out[k] = v
  }
  return out
}

function prettyBody(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed || (trimmed[0] !== '{' && trimmed[0] !== '[')) return raw
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2)
  } catch {
    return raw
  }
}

async function runTest() {
  if (running.value) return
  errorMessage.value = null
  debugSaveMessage.value = null
  debugSaveError.value = null
  const headers = parseHeaders()
  if (headers === null) {
    errorMessage.value = t('backend.drawer.testerHeadersInvalid')
    result.value = null
    return
  }
  running.value = true
  try {
    const res = await call(EndpointTest, props.projectId, {
      method: method.value,
      url: url.value.trim(),
      headers,
      body: body.value,
      bindingId: props.bindingId,
    } as unknown as backend.TestRequest)
    result.value = res
  } catch (e) {
    result.value = null
    errorMessage.value = toApiError(e).message
  } finally {
    running.value = false
  }
}

async function runMock(scenario: 'success' | 'error') {
  if (running.value || !props.bindingId) return
  errorMessage.value = null
  debugSaveMessage.value = null
  debugSaveError.value = null
  running.value = true
  try {
    const res = await call(EndpointMockOutcome, props.bindingId, scenario)
    result.value = res
  } catch (e) {
    result.value = null
    errorMessage.value = toApiError(e).message
  } finally {
    running.value = false
  }
}

async function saveToDebugLog() {
  if (savingDebug.value) return
  debugSaveMessage.value = null
  debugSaveError.value = null
  const res = result.value
  const message =
    errorMessage.value ||
    (res ? `HTTP ${res.status} dari ${method.value} ${url.value.trim()}` : '') ||
    'Error endpoint tester.'
  savingDebug.value = true
  try {
    await call(DebugErrorSave, props.projectId, {
      pageId: props.pageId,
      nodeKey: props.nodeKey,
      taskId: '',
      severity: 'error',
      source: 'api',
      message,
      stackTrace: '',
      metaJson: JSON.stringify({
        method: method.value,
        url: url.value.trim(),
        status: res && !res.mock ? res.status : 0,
        durationMs: res ? res.durationMs : 0,
        sizeBytes: res ? res.sizeBytes : 0,
        bindingId: props.bindingId,
        mock: Boolean(res?.mock),
        source: 'tester',
      }),
    } as unknown as debugx.ErrorInput)
    debugSaveMessage.value = t('backend.drawer.testerSaveDebugSaved')
  } catch (e) {
    debugSaveError.value = toApiError(e).message
  } finally {
    savingDebug.value = false
  }
}
</script>

<template>
  <section data-tester-panel class="flex min-w-0 flex-col gap-2">
    <h4 class="text-[12px] font-semibold text-mf-text">{{ t('backend.drawer.testerTitle') }}</h4>

    <div class="grid grid-cols-[96px_minmax(0,1fr)] gap-1.5">
      <select
        id="tester-method"
        v-model="method"
        class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[12px] text-mf-text"
      >
        <option v-for="m in METHODS" :key="m" :value="m">{{ m }}</option>
      </select>
      <input
        id="tester-url"
        v-model="url"
        type="text"
        spellcheck="false"
        :placeholder="t('backend.drawer.testerUrlPlaceholder')"
        class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[11px] text-mf-text"
      />
    </div>

    <details class="rounded-md border border-mf-border p-2">
      <summary class="cursor-pointer text-[11px] font-medium text-mf-muted">
        {{ t('backend.drawer.testerHeaders') }} / {{ t('backend.drawer.testerBody') }}
      </summary>
      <div class="mt-2 flex flex-col gap-1.5">
        <label for="tester-headers" class="text-[10px] font-medium text-mf-muted">
          {{ t('backend.drawer.testerHeaders') }}
        </label>
        <textarea
          id="tester-headers"
          v-model="headersText"
          rows="2"
          spellcheck="false"
          class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[11px] text-mf-text"
        ></textarea>
        <label for="tester-body" class="text-[10px] font-medium text-mf-muted">
          {{ t('backend.drawer.testerBody') }}
        </label>
        <textarea
          id="tester-body"
          v-model="body"
          rows="3"
          spellcheck="false"
          class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[11px] text-mf-text"
        ></textarea>
      </div>
    </details>

    <div class="flex flex-wrap items-center gap-1.5">
      <button
        type="button"
        data-action="test-endpoint"
        :disabled="running || !url.trim()"
        class="inline-flex items-center gap-1 rounded-md bg-mf-primary px-2.5 py-1 text-[11px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
        @click="runTest"
      >
        <i class="bx bx-play" aria-hidden="true"></i>
        {{ running ? t('backend.drawer.testerRunning') : t('backend.drawer.testerRun') }}
      </button>
      <button
        type="button"
        data-action="mock-success"
        :disabled="running || !bindingId"
        class="rounded-md border border-mf-border px-2.5 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
        @click="runMock('success')"
      >
        {{ t('backend.drawer.testerMockSuccess') }}
      </button>
      <button
        type="button"
        data-action="mock-error"
        :disabled="running || !bindingId"
        class="rounded-md border border-mf-border px-2.5 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
        @click="runMock('error')"
      >
        {{ t('backend.drawer.testerMockError') }}
      </button>
    </div>
    <p v-if="!bindingId" class="text-[10px] text-mf-muted">{{ t('backend.drawer.testerMockNeedBinding') }}</p>
    <p v-else class="text-[10px] text-mf-muted">{{ t('backend.drawer.testerAutoSavedNote') }}</p>

    <p
      v-if="errorMessage"
      role="alert"
      data-tester-error
      class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[11px] text-mf-danger"
    >
      {{ errorMessage }}
    </p>

    <div
      v-if="result"
      data-tester-result
      class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2 text-[11px]"
    >
      <div class="flex flex-wrap items-center gap-2">
        <span data-tester-status class="rounded-full border border-mf-border bg-mf-surface px-2 py-0.5 font-mono font-semibold text-mf-text">
          {{ t('backend.drawer.testerStatus') }}: {{ result.status }}
        </span>
        <span data-tester-duration class="font-mono text-mf-muted">
          {{ t('backend.drawer.testerDuration') }}: {{ result.durationMs }} ms
        </span>
        <span data-tester-size class="font-mono text-mf-muted">
          {{ t('backend.drawer.testerSize') }}: {{ result.sizeBytes }} B
        </span>
        <span
          v-if="result.mock"
          data-mock-badge
          class="rounded-full border border-mf-inspect/60 bg-mf-inspect/10 px-2 py-0.5 text-[10px] font-semibold text-mf-inspect"
        >
          {{ t('backend.drawer.testerMockBadge') }}
        </span>
      </div>
      <details class="rounded border border-mf-border bg-mf-surface p-1.5">
        <summary class="cursor-pointer text-[10px] font-medium text-mf-muted">
          {{ t('backend.drawer.testerHeadersResult') }}
        </summary>
        <pre class="mt-1 max-h-28 overflow-auto whitespace-pre-wrap break-all font-mono text-[10px] text-mf-text">{{ JSON.stringify(result.headers, null, 2) }}</pre>
      </details>
      <div class="flex flex-col gap-0.5">
        <span class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('backend.drawer.testerBodyResult') }}
        </span>
        <pre
          data-tester-body
          class="max-h-48 overflow-auto whitespace-pre-wrap break-all rounded bg-mf-surface p-2 font-mono text-[11px] text-mf-text"
        >{{ prettyBody(result.body) }}</pre>
      </div>
      <button
        v-if="!result.mock"
        type="button"
        data-action="save-tester-error"
        :disabled="savingDebug"
        class="inline-flex self-start items-center gap-1 rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-surface disabled:opacity-60"
        @click="saveToDebugLog"
      >
        <i class="bx bx-bug" aria-hidden="true"></i>
        {{ t('backend.drawer.testerSaveDebug') }}
      </button>
    </div>

    <button
      v-if="errorMessage && !result"
      type="button"
      data-action="save-tester-error"
      :disabled="savingDebug"
      class="inline-flex self-start items-center gap-1 rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-60"
      @click="saveToDebugLog"
    >
      <i class="bx bx-bug" aria-hidden="true"></i>
      {{ t('backend.drawer.testerSaveDebug') }}
    </button>
    <p v-if="debugSaveMessage" role="status" data-debug-save-status class="text-[11px] text-mf-success">
      {{ debugSaveMessage }}
    </p>
    <p v-if="debugSaveError" role="alert" data-debug-save-error class="text-[11px] text-mf-danger">
      {{ debugSaveError }}
    </p>
  </section>
</template>
