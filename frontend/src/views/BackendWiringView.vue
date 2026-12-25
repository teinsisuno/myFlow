<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  ProjectAllowlistGet,
  ProjectAllowlistUpdate,
  UiPageGet,
  UiPagePreviewHtml,
  UiPagesList,
} from '../../wailsjs/go/main/App'
import type { uiux } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import type { InspectPayload, RuntimeErrorPayload } from '../lib/canvasBridge'
import { withCanvasRuntime } from '../lib/canvasRuntime'
import { t } from '../i18n'
import { useAiFeaturesStore } from '../stores/aiFeatures'
import { useProjectStore } from '../stores/project'
import { useCanvasErrors } from '../composables/useCanvasErrors'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import ModalDialog from '../components/common/ModalDialog.vue'
import SandboxFrame from '../components/canvas/SandboxFrame.vue'
import CanvasDebugPanel from '../components/debug/CanvasDebugPanel.vue'
import SpecDrawer from '../components/backend/SpecDrawer.vue'
import { BREAKPOINT_WIDTHS, type CanvasBreakpoint } from '../components/uiux/types'

type WireMode = 'inspect' | 'debug'

interface NodeEntry {
  pageId: string
  pageName: string
  node: uiux.Node
}

interface SelectedNode {
  node: uiux.Node
  pageId: string
  pageName: string
}

const BREAKPOINTS: Array<{ value: CanvasBreakpoint; labelKey: string }> = [
  { value: 'desktop', labelKey: 'backend.breakpoint.desktop' },
  { value: 'tablet', labelKey: 'backend.breakpoint.tablet' },
  { value: 'mobile', labelKey: 'backend.breakpoint.mobile' },
]

const store = useProjectStore()
const ai = useAiFeaturesStore()
const project = computed(() => store.activeProject)
const pageLoading = computed(() => !store.loaded && !store.error)

const pages = ref<uiux.Page[]>([])
const pagesLoading = ref(false)
const pagesError = ref<string | null>(null)
const activePageId = ref<string | null>(null)

const allNodes = ref<NodeEntry[]>([])
const nodesLoading = ref(false)
const nodesError = ref<string | null>(null)

const detail = ref<uiux.PageDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref<string | null>(null)
const previewHtml = ref('')
const previewLoading = ref(false)
const previewError = ref<string | null>(null)

const mode = ref<WireMode>('inspect')
const breakpoint = ref<CanvasBreakpoint>('desktop')
const selectedNode = ref<SelectedNode | null>(null)

// Modal allowlist endpoint tester.
const allowlistOpen = ref(false)
const allowlistText = ref('')
const allowlistLoading = ref(false)
const allowlistSaving = ref(false)
const allowlistError = ref<string | null>(null)
const allowlistSaved = ref<string | null>(null)

// Mode DEBUG kanvas (reuse useCanvasErrors + CanvasDebugPanel).
const {
  liveErrors: debugLiveErrors,
  selectedErrorId: debugSelectedErrorId,
  highlightedKeys: debugHighlightedKeys,
  saving: debugSaving,
  saveError: debugSaveError,
  resolvingId: debugResolvingId,
  actionError: debugActionError,
  reportRuntimeError,
  selectError: selectCanvasError,
  setResolution: setDebugResolution,
} = useCanvasErrors({
  projectId: computed(() => store.activeProject?.id ?? null),
  pageId: activePageId,
})

let pagesSeq = 0
let pageSeq = 0
let previewSeq = 0

const currentPage = computed(() => pages.value.find((p) => p.id === activePageId.value) ?? null)
const frameWidth = computed(() => BREAKPOINT_WIDTHS[breakpoint.value])

function wrapResult<T>(p: Promise<T>): Promise<{ value: T | null; err: unknown }> {
  return p.then(
    (value): { value: T | null; err: unknown } => ({ value, err: null }),
    (err): { value: T | null; err: unknown } => ({ value: null, err }),
  )
}

function finalizePreview(html: unknown, requestedMode: WireMode): string {
  if (typeof html !== 'string') return ''
  return requestedMode === 'debug' ? withCanvasRuntime(html) : html
}

async function loadPages(projectId: string) {
  const seq = ++pagesSeq
  pagesLoading.value = true
  pagesError.value = null
  nodesLoading.value = true
  nodesError.value = null
  try {
    const list = await call(UiPagesList, projectId)
    if (seq !== pagesSeq || projectId !== store.activeProject?.id) return
    pages.value = Array.isArray(list) ? list : []
    if (!pages.value.some((p) => p.id === activePageId.value)) {
      activePageId.value = pages.value[0]?.id ?? null
    }
    const details = await Promise.all(
      pages.value.map(async (p) => {
        try {
          return await call(UiPageGet, projectId, p.id)
        } catch {
          return null
        }
      }),
    )
    if (seq !== pagesSeq || projectId !== store.activeProject?.id) return
    const entries: NodeEntry[] = []
    for (let i = 0; i < pages.value.length; i++) {
      const det = details[i]
      if (!det) continue
      for (const node of det.nodes ?? []) {
        entries.push({ pageId: pages.value[i].id, pageName: pages.value[i].name, node })
      }
    }
    allNodes.value = entries
  } catch (e) {
    if (seq !== pagesSeq) return
    pagesError.value = toApiError(e).message
    pages.value = []
    allNodes.value = []
  } finally {
    if (seq === pagesSeq) {
      pagesLoading.value = false
      nodesLoading.value = false
    }
  }
}

async function loadPageData(projectId: string, pageId: string) {
  const seq = ++pageSeq
  const previewToken = ++previewSeq
  const requestedMode = mode.value
  detailLoading.value = true
  previewLoading.value = true
  detailError.value = null
  previewError.value = null
  const [detRes, preRes] = await Promise.all([
    wrapResult(call(UiPageGet, projectId, pageId)),
    wrapResult(call(UiPagePreviewHtml, projectId, pageId, requestedMode)),
  ])
  const samePage =
    seq === pageSeq && projectId === store.activeProject?.id && pageId === activePageId.value
  if (samePage) {
    if (detRes.err === null && detRes.value !== null) {
      detail.value = detRes.value
    } else if (detRes.err !== null) {
      detailError.value = toApiError(detRes.err).message
    }
    detailLoading.value = false
  }
  if (previewToken === previewSeq && seq === pageSeq && pageId === activePageId.value) {
    if (preRes.err === null && typeof preRes.value === 'string') {
      previewHtml.value = finalizePreview(preRes.value, requestedMode)
    } else if (preRes.err !== null) {
      previewError.value = toApiError(preRes.err).message
    }
    previewLoading.value = false
  }
}

async function reloadPreview() {
  const projectId = store.activeProject?.id
  const pageId = activePageId.value
  if (!projectId || !pageId) return
  const seq = ++previewSeq
  const requestedMode = mode.value
  previewLoading.value = true
  previewError.value = null
  try {
    const html = await call(UiPagePreviewHtml, projectId, pageId, requestedMode)
    if (seq !== previewSeq || pageId !== activePageId.value) return
    previewHtml.value = finalizePreview(html, requestedMode)
  } catch (e) {
    if (seq === previewSeq) previewError.value = toApiError(e).message
  } finally {
    if (seq === previewSeq) previewLoading.value = false
  }
}

watch(
  () => store.activeProject?.id ?? null,
  (projectId) => {
    pagesSeq++
    pageSeq++
    previewSeq++
    pages.value = []
    pagesLoading.value = false
    pagesError.value = null
    activePageId.value = null
    allNodes.value = []
    nodesLoading.value = false
    nodesError.value = null
    detail.value = null
    detailLoading.value = false
    detailError.value = null
    previewHtml.value = ''
    previewLoading.value = false
    previewError.value = null
    mode.value = 'inspect'
    breakpoint.value = 'desktop'
    selectedNode.value = null
    allowlistOpen.value = false
    void ai.loadForProject(projectId ?? null, true)
    if (projectId) void loadPages(projectId)
  },
  { immediate: true },
)

watch(activePageId, (pageId) => {
  const projectId = store.activeProject?.id
  if (!projectId || !pageId) {
    pageSeq++
    previewSeq++
    detail.value = null
    detailLoading.value = false
    detailError.value = null
    previewHtml.value = ''
    previewLoading.value = false
    previewError.value = null
    return
  }
  detail.value = null
  detailError.value = null
  previewHtml.value = ''
  previewError.value = null
  detailLoading.value = true
  previewLoading.value = true
  void loadPageData(projectId, pageId)
})

function setMode(value: WireMode) {
  if (value === mode.value) return
  mode.value = value
  void reloadPreview()
}

function onPageSelect(event: Event) {
  activePageId.value = (event.target as HTMLSelectElement).value || null
}

function onInspect(payload: InspectPayload) {
  if (mode.value !== 'inspect') return
  const det = detail.value
  if (!det || det.page.id !== activePageId.value) return
  const node = (det.nodes ?? []).find((n) => n.nodeKey === payload.id)
  if (!node) return
  selectedNode.value = { node, pageId: det.page.id, pageName: det.page.name }
}

function selectNodeEntry(entry: NodeEntry) {
  if (entry.pageId !== activePageId.value && pages.value.some((p) => p.id === entry.pageId)) {
    activePageId.value = entry.pageId
  }
  selectedNode.value = { node: entry.node, pageId: entry.pageId, pageName: entry.pageName }
}

function onRuntimeError(payload: RuntimeErrorPayload) {
  if (mode.value !== 'debug') return
  void reportRuntimeError(payload, { kind: 'runtime' })
}

async function openAllowlist() {
  const projectId = store.activeProject?.id
  if (!projectId) return
  allowlistOpen.value = true
  allowlistLoading.value = true
  allowlistError.value = null
  allowlistSaved.value = null
  try {
    const list = await call(ProjectAllowlistGet, projectId)
    allowlistText.value = (Array.isArray(list) ? list : []).join('\n')
  } catch (e) {
    allowlistError.value = toApiError(e).message
  } finally {
    allowlistLoading.value = false
  }
}

function closeAllowlist() {
  if (allowlistSaving.value) return
  allowlistOpen.value = false
  allowlistError.value = null
  allowlistSaved.value = null
}

async function saveAllowlist() {
  const projectId = store.activeProject?.id
  if (!projectId || allowlistSaving.value) return
  const entries = allowlistText.value
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line !== '')
  allowlistSaving.value = true
  allowlistError.value = null
  allowlistSaved.value = null
  try {
    const saved = await call(ProjectAllowlistUpdate, projectId, entries)
    allowlistText.value = (Array.isArray(saved) ? saved : []).join('\n')
    allowlistSaved.value = t('backend.allowlist.saved')
  } catch (e) {
    allowlistError.value = toApiError(e).message
  } finally {
    allowlistSaving.value = false
  }
}
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.backendWiring.title')" :description="t('pages.backendWiring.description')" />

    <div v-if="pageLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('backend.loading') }}
    </div>

    <div v-else-if="store.error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('backend.loadError') }}</p>
      <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ store.error }}</p>
      <button
        type="button"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="store.loadProjects()"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <EmptyState
      v-else-if="!project"
      icon="bx-plug"
      :title="t('backend.noProjectTitle')"
      :description="t('backend.noProjectBody')"
    />

    <div
      v-else
      data-backend-wiring
      class="grid grid-cols-1 gap-4 lg:grid-cols-[230px_minmax(0,1fr)]"
    >
      <!-- Daftar node dari semua halaman -->
      <aside
        data-node-list
        class="flex min-w-0 flex-col gap-2 rounded-lg border border-mf-border bg-mf-surface p-3"
      >
        <h3 class="text-[13px] font-semibold text-mf-text">{{ t('backend.nodesTitle') }}</h3>
        <p v-if="nodesLoading" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
          <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
          {{ t('backend.nodesLoading') }}
        </p>
        <p
          v-else-if="nodesError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[12px] text-mf-danger"
        >
          {{ nodesError }}
        </p>
        <p v-else-if="allNodes.length === 0" class="text-[12px] text-mf-muted">
          {{ t('backend.nodesEmpty') }}
        </p>
        <ul v-else class="flex max-h-[620px] flex-col gap-1.5 overflow-y-auto">
          <li v-for="entry in allNodes" :key="entry.pageId + ':' + entry.node.id">
            <button
              type="button"
              :data-node-key="entry.node.nodeKey"
              :data-node-page="entry.pageId"
              :aria-label="t('backend.nodeItemAria', { key: entry.node.nodeKey })"
              :aria-pressed="selectedNode?.node.id === entry.node.id ? 'true' : 'false'"
              class="flex w-full min-w-0 flex-col items-start gap-0.5 rounded-md border px-2 py-1.5 text-left transition-colors"
              :class="
                selectedNode?.node.id === entry.node.id
                  ? 'border-mf-primary bg-mf-primary/10'
                  : 'border-mf-border bg-mf-app hover:bg-mf-surface'
              "
              @click="selectNodeEntry(entry)"
            >
              <span class="max-w-full break-all font-mono text-[11px] font-medium text-mf-text">
                {{ entry.node.nodeKey }}
              </span>
              <span class="max-w-full truncate text-[10px] text-mf-muted">
                {{ entry.node.tag }}{{ entry.node.label ? ' · ' + entry.node.label : '' }} · {{ entry.pageName }}
              </span>
            </button>
          </li>
        </ul>
      </aside>

      <!-- Kanvas + toolbar -->
      <div class="flex min-w-0 flex-col gap-3">
        <section class="flex min-w-0 flex-col rounded-lg border border-mf-border bg-mf-surface">
          <div
            data-bw-toolbar
            class="flex flex-wrap items-center justify-between gap-2 border-b border-mf-border px-3 py-2"
          >
            <div class="flex flex-wrap items-center gap-2">
              <div
                role="group"
                :aria-label="t('backend.mode.label')"
                class="inline-flex overflow-hidden rounded-md border border-mf-border"
              >
                <button
                  type="button"
                  data-mode="inspect"
                  :aria-pressed="mode === 'inspect' ? 'true' : 'false'"
                  class="px-2.5 py-1 text-[11px] font-semibold tracking-wide transition-colors"
                  :class="
                    mode === 'inspect'
                      ? 'bg-mf-inspect text-mf-app'
                      : 'bg-mf-app text-mf-muted hover:text-mf-text'
                  "
                  @click="setMode('inspect')"
                >
                  {{ t('backend.mode.inspect') }}
                </button>
                <button
                  type="button"
                  data-mode="debug"
                  :aria-pressed="mode === 'debug' ? 'true' : 'false'"
                  class="px-2.5 py-1 text-[11px] font-semibold tracking-wide transition-colors"
                  :class="
                    mode === 'debug'
                      ? 'bg-mf-danger text-white'
                      : 'bg-mf-app text-mf-muted hover:text-mf-text'
                  "
                  @click="setMode('debug')"
                >
                  {{ t('backend.mode.debug') }}
                </button>
              </div>

              <div
                role="group"
                :aria-label="t('backend.breakpoint.label')"
                class="inline-flex overflow-hidden rounded-md border border-mf-border"
              >
                <button
                  v-for="bp in BREAKPOINTS"
                  :key="bp.value"
                  type="button"
                  :data-breakpoint="bp.value"
                  :aria-pressed="breakpoint === bp.value ? 'true' : 'false'"
                  class="px-2.5 py-1 text-[11px] font-medium transition-colors"
                  :class="
                    breakpoint === bp.value
                      ? 'bg-mf-primary/20 text-mf-text'
                      : 'bg-mf-app text-mf-muted hover:text-mf-text'
                  "
                  @click="breakpoint = bp.value"
                >
                  {{ t(bp.labelKey) }}
                </button>
              </div>

              <label for="bw-page-select" class="sr-only">{{ t('backend.pageLabel') }}</label>
              <select
                id="bw-page-select"
                :value="activePageId ?? ''"
                :disabled="pagesLoading || pages.length === 0"
                class="max-w-[220px] rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[12px] text-mf-text disabled:opacity-60"
                @change="onPageSelect"
              >
                <option v-if="pages.length === 0" value="">—</option>
                <option v-for="p in pages" :key="p.id" :value="p.id">
                  {{ p.name }}{{ p.route ? ` (${p.route})` : '' }}
                </option>
              </select>
            </div>

            <button
              type="button"
              data-action="open-allowlist"
              class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-2.5 py-1.5 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app"
              @click="openAllowlist"
            >
              <i class="bx bx-shield-quarter" aria-hidden="true"></i>
              {{ t('backend.allowlist.button') }}
            </button>
          </div>

          <div class="flex min-w-0 flex-col gap-2 p-3">
            <p class="text-[11px] text-mf-muted">
              {{ mode === 'debug' ? t('backend.mode.debugHint') : t('backend.mode.inspectHint') }}
            </p>

            <p
              v-if="pagesError"
              role="alert"
              class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
            >
              {{ pagesError }}
            </p>

            <div
              v-if="!currentPage"
              class="flex h-64 items-center justify-center rounded-md border border-dashed border-mf-border bg-mf-canvas p-4 text-center text-[13px] text-mf-muted"
            >
              {{ pagesLoading ? t('backend.pagesLoading') : t('backend.canvas.noPages') }}
            </div>
            <template v-else>
              <div
                v-if="detailError"
                role="alert"
                data-detail-error
                class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
              >
                {{ detailError }}
              </div>
              <div
                v-if="previewError && previewError !== detailError"
                role="alert"
                data-preview-error
                class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
              >
                {{ t('backend.canvas.error') }} {{ previewError }}
              </div>

              <div
                data-canvas-host
                class="relative h-[480px] overflow-auto rounded-md border border-mf-border bg-mf-canvas"
              >
                <div
                  v-if="(detailLoading || previewLoading) && !previewHtml"
                  role="status"
                  class="flex h-full items-center justify-center gap-2 text-[13px] text-mf-muted"
                >
                  <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
                  {{ t('backend.canvas.loading') }}
                </div>
                <div
                  v-else-if="previewHtml"
                  data-frame-viewport
                  class="mx-auto h-full"
                  :data-frame-width="frameWidth"
                  :style="{ width: frameWidth + 'px' }"
                >
                  <SandboxFrame
                    :srcdoc="previewHtml"
                    :title="t('backend.canvas.frameTitle', { name: currentPage.name })"
                    :highlight-keys="mode === 'debug' ? debugHighlightedKeys : undefined"
                    @inspect="onInspect"
                    @runtime-error="onRuntimeError"
                  />
                </div>
                <div
                  v-else
                  class="flex h-full items-center justify-center p-4 text-center text-[13px] text-mf-muted"
                >
                  {{ t('backend.canvas.noPreview') }}
                </div>
              </div>

              <div
                v-if="mode === 'debug'"
                data-debug-overlay
                class="flex flex-col gap-2 rounded-md border border-mf-danger/40 bg-mf-surface p-3"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <h3 class="flex items-center gap-1.5 text-[13px] font-semibold text-mf-text">
                    <i class="bx bx-bug text-mf-danger" aria-hidden="true"></i>
                    {{ t('debug.overlayTitle') }}
                  </h3>
                  <span v-if="debugSaving" role="status" class="flex items-center gap-1.5 text-[11px] text-mf-muted">
                    <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
                    {{ t('debug.loading') }}
                  </span>
                </div>
                <p
                  v-if="debugSaveError"
                  role="alert"
                  data-debug-save-error
                  class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
                >
                  {{ t('debug.saveErrorPrefix', { message: debugSaveError }) }}
                </p>
                <CanvasDebugPanel
                  :project-id="project.id"
                  :errors="debugLiveErrors"
                  :selected-id="debugSelectedErrorId"
                  :empty-text="t('debug.overlayEmpty')"
                  :action-error="debugActionError"
                  :busy-id="debugResolvingId"
                  @select="selectCanvasError"
                  @resolve="setDebugResolution"
                />
              </div>
            </template>
          </div>
        </section>
      </div>
    </div>

    <SpecDrawer
      v-if="selectedNode && project"
      :key="selectedNode.node.id + ':' + selectedNode.pageId"
      :project-id="project.id"
      :node="selectedNode.node"
      :page-id="selectedNode.pageId"
      :page-name="selectedNode.pageName"
      @close="selectedNode = null"
    />

    <ModalDialog
      v-if="allowlistOpen"
      :title="t('backend.allowlist.title')"
      @close="closeAllowlist"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[12px] text-mf-muted">{{ t('backend.allowlist.description') }}</p>
        <p
          role="note"
          data-allowlist-warning
          class="rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-3 py-2 text-[12px] text-mf-text"
        >
          {{ t('backend.allowlist.warning') }}
        </p>
        <div class="flex flex-col gap-1">
          <label for="allowlist-input" class="text-[11px] font-medium text-mf-muted">
            {{ t('backend.allowlist.label') }}
          </label>
          <textarea
            id="allowlist-input"
            v-model="allowlistText"
            rows="6"
            spellcheck="false"
            :disabled="allowlistLoading || allowlistSaving"
            :placeholder="t('backend.allowlist.placeholder')"
            class="rounded-md border border-mf-border bg-mf-app px-2.5 py-2 font-mono text-[12px] text-mf-text"
          ></textarea>
        </div>
        <p v-if="allowlistLoading" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
          <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
          {{ t('common.loading') }}
        </p>
        <p
          v-if="allowlistError"
          role="alert"
          data-allowlist-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
        >
          {{ allowlistError }}
        </p>
        <p v-if="allowlistSaved" role="status" data-allowlist-status class="text-[12px] text-mf-success">
          {{ allowlistSaved }}
        </p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="cancel-allowlist"
            :disabled="allowlistSaving"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-60"
            @click="closeAllowlist"
          >
            {{ t('backend.allowlist.cancel') }}
          </button>
          <button
            type="button"
            data-action="save-allowlist"
            :disabled="allowlistLoading || allowlistSaving"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="saveAllowlist"
          >
            {{ allowlistSaving ? t('backend.allowlist.saving') : t('backend.allowlist.save') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </section>
</template>
