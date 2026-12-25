<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  DesignTokensList,
  UiNodeRelations,
  UiPageGet,
  UiPagePreviewHtml,
  UiPageSave,
  UiPageVersionsList,
  UiPagesCreate,
  UiPagesDelete,
  UiPagesList,
  UiPagesUpdate,
} from '../../wailsjs/go/main/App'
import type { design, features, uiux } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import type { InspectPayload, NavigatePayload, RuntimeErrorPayload } from '../lib/canvasBridge'
import { withCanvasRuntime } from '../lib/canvasRuntime'
import { t } from '../i18n'
import { useAiFeaturesStore } from '../stores/aiFeatures'
import { useProjectStore } from '../stores/project'
import { useCanvasErrors } from '../composables/useCanvasErrors'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import ModalDialog from '../components/common/ModalDialog.vue'
import SandboxFrame from '../components/canvas/SandboxFrame.vue'
import PageSidebar from '../components/uiux/PageSidebar.vue'
import PageFormModal from '../components/uiux/PageFormModal.vue'
import CanvasToolbar from '../components/uiux/CanvasToolbar.vue'
import HtmlEditorPanel from '../components/uiux/HtmlEditorPanel.vue'
import InspectorDrawer from '../components/uiux/InspectorDrawer.vue'
import NodeDefsPanel from '../components/uiux/NodeDefsPanel.vue'
import UxFlowPanel from '../components/uiux/UxFlowPanel.vue'
import VersionHistoryPanel from '../components/uiux/VersionHistoryPanel.vue'
import AiUxPanel from '../components/uiux/AiUxPanel.vue'
import CanvasDebugPanel from '../components/debug/CanvasDebugPanel.vue'
import ErrorHistoryPanel from '../components/debug/ErrorHistoryPanel.vue'
import { BREAKPOINT_WIDTHS, type CanvasBreakpoint, type CanvasMode } from '../components/uiux/types'

type PanelTab = 'inspect' | 'defs' | 'flow' | 'versions' | 'errors' | 'ai'

interface PageFormPayload {
  name: string
  route: string
  description: string
  layoutJson: string
  responsiveRulesJson: string
}

const TABS: Array<{ id: PanelTab; labelKey: string }> = [
  { id: 'inspect', labelKey: 'uiux.tabs.inspect' },
  { id: 'defs', labelKey: 'uiux.tabs.defs' },
  { id: 'flow', labelKey: 'uiux.tabs.flow' },
  { id: 'versions', labelKey: 'uiux.tabs.versions' },
  { id: 'errors', labelKey: 'uiux.tabs.errors' },
  { id: 'ai', labelKey: 'ai.uiux.aiTab' },
]

const store = useProjectStore()
const ai = useAiFeaturesStore()
const project = computed(() => store.activeProject)
const pageLoading = computed(() => !store.loaded && !store.error)

// --- Daftar halaman ---
const pages = ref<uiux.Page[]>([])
const pagesLoading = ref(false)
const pagesError = ref<string | null>(null)
const activePageId = ref<string | null>(null)

// --- Detail halaman aktif ---
const detail = ref<uiux.PageDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref<string | null>(null)
const versions = ref<uiux.Version[]>([])
const versionsLoading = ref(false)
const versionsError = ref<string | null>(null)
const tokens = ref<design.Token[]>([])

// --- Kanvas ---
const mode = ref<CanvasMode>('preview')
const breakpoint = ref<CanvasBreakpoint>('desktop')
const previewHtml = ref('')
const previewLoading = ref(false)
const previewError = ref<string | null>(null)
const navigateNotice = ref('')

// --- Mode DEBUG: error runtime kanvas, overlay & Error History (sesi 10) ---
const {
  liveErrors: canvasLiveErrors,
  selectedErrorId: selectedCanvasErrorId,
  highlightedKeys: debugHighlightedKeys,
  saving: debugSaving,
  saveError: debugSaveError,
  history: debugHistory,
  historyLoading: debugHistoryLoading,
  historyError: debugHistoryError,
  historyFilter: debugHistoryFilter,
  resolvingId: debugResolvingId,
  actionError: debugActionError,
  reportRuntimeError,
  selectError: selectCanvasError,
  loadHistory: loadDebugHistory,
  applyHistoryFilter: applyDebugHistoryFilter,
  setResolution: setDebugResolution,
} = useCanvasErrors({
  projectId: computed(() => store.activeProject?.id ?? null),
  pageId: activePageId,
})
const activeTab = ref<PanelTab>('inspect')

// --- Inspeksi node ---
const selectedNodeKey = ref<string | null>(null)
const unknownNodeKey = ref<string | null>(null)
const relations = ref<uiux.NodeRelation[]>([])
const relationsLoading = ref(false)
const relationsError = ref<string | null>(null)

// --- Editor HTML ---
const editorHtml = ref('')
const editorNote = ref('')
const editorDirty = ref(false)
const saving = ref(false)
const saveStatus = ref<string | null>(null)
const saveError = ref<string | null>(null)
const lostKeys = ref<string[]>([])
const assignedKeys = ref<string[]>([])
const savedVersion = ref(0)

// --- Modal halaman ---
const pageModal = ref<{ mode: 'create' | 'edit'; page: uiux.Page | null } | null>(null)
const pageModalSaving = ref(false)
const pageModalError = ref<string | null>(null)
const deleteTarget = ref<uiux.Page | null>(null)
const deletingPage = ref(false)
const deleteError = ref<string | null>(null)
const pendingAction = ref<(() => void) | null>(null)

let pagesSeq = 0
let pageSeq = 0
let previewSeq = 0
let relationsSeq = 0
let versionsSeq = 0

const currentPage = computed(() => pages.value.find((p) => p.id === activePageId.value) ?? null)
const pageVersion = computed(() => currentPage.value?.version ?? detail.value?.page.version ?? savedVersion.value)
const pageNodes = computed(() => detail.value?.nodes ?? [])
const pageStates = computed(() => detail.value?.states ?? [])
const pageInteractions = computed(() => detail.value?.interactions ?? [])
const selectedNode = computed(
  () => pageNodes.value.find((n) => n.nodeKey === selectedNodeKey.value) ?? null,
)
const nodeStates = computed(() =>
  selectedNode.value ? pageStates.value.filter((s) => s.nodeId === selectedNode.value!.id) : [],
)
const nodeInteractions = computed(() =>
  selectedNode.value ? pageInteractions.value.filter((i) => i.nodeId === selectedNode.value!.id) : [],
)
const nodeKeys = computed(() => pageNodes.value.map((n) => n.nodeKey))
const frameWidth = computed(() => BREAKPOINT_WIDTHS[breakpoint.value])

function resetEditor() {
  editorHtml.value = ''
  editorNote.value = ''
  editorDirty.value = false
  saving.value = false
  saveStatus.value = null
  saveError.value = null
  lostKeys.value = []
  assignedKeys.value = []
  savedVersion.value = 0
}

function resetSelection() {
  selectedNodeKey.value = null
  unknownNodeKey.value = null
  relations.value = []
  relationsError.value = null
  relationsLoading.value = false
}

async function loadTokens(projectId: string) {
  try {
    const list = await call(DesignTokensList, projectId)
    if (projectId !== store.activeProject?.id) return
    tokens.value = Array.isArray(list) ? list : []
  } catch {
    // Token hanya pelengkap Inspector; kegagalan tidak memblokir kanvas.
    if (projectId === store.activeProject?.id) tokens.value = []
  }
}

async function loadPages(projectId: string) {
  const seq = ++pagesSeq
  pagesLoading.value = true
  pagesError.value = null
  try {
    const list = await call(UiPagesList, projectId)
    if (seq !== pagesSeq || projectId !== store.activeProject?.id) return
    const arr = Array.isArray(list) ? list : []
    pages.value = arr
    if (!arr.some((p) => p.id === activePageId.value)) {
      activePageId.value = arr.length > 0 ? arr[0].id : null
    }
  } catch (e) {
    if (seq !== pagesSeq) return
    pagesError.value = toApiError(e).message
  } finally {
    if (seq === pagesSeq) pagesLoading.value = false
  }
}

function wrapResult<T>(p: Promise<T>): Promise<{ value: T | null; err: unknown }> {
  return p.then(
    (value): { value: T | null; err: unknown } => ({ value, err: null }),
    (err): { value: T | null; err: unknown } => ({ value: null, err }),
  )
}

function finalizePreview(html: unknown, requestedMode: CanvasMode): string {
  if (typeof html !== 'string') return ''
  return requestedMode === 'debug' ? withCanvasRuntime(html) : html
}

async function loadPageData(
  projectId: string,
  pageId: string,
  opts: { keepEditor?: boolean } = {},
) {
  const seq = ++pageSeq
  const previewToken = ++previewSeq
  const requestedMode = mode.value
  detailLoading.value = true
  previewLoading.value = true
  versionsLoading.value = true
  detailError.value = null
  previewError.value = null
  versionsError.value = null
  // Detail, versi, dan preview dimuat terpisah agar perubahan mode kanvas
  // (yang memuat ulang preview) tidak membatalkan pemuatan detail halaman.
  const [detRes, verRes, preRes] = await Promise.all([
    wrapResult(call(UiPageGet, projectId, pageId)),
    wrapResult(call(UiPageVersionsList, projectId, pageId)),
    wrapResult(call(UiPagePreviewHtml, projectId, pageId, requestedMode)),
  ])
  const samePage =
    seq === pageSeq && projectId === store.activeProject?.id && pageId === activePageId.value
  if (samePage) {
    if (detRes.err === null && detRes.value !== null) {
      const det = detRes.value
      detail.value = det
      if (!opts.keepEditor) {
        resetEditor()
        resetSelection()
        navigateNotice.value = ''
        editorHtml.value = det.page.html
        savedVersion.value = det.page.version
      } else if (
        selectedNodeKey.value &&
        !det.nodes.some((n) => n.nodeKey === selectedNodeKey.value)
      ) {
        resetSelection()
      }
    } else if (detRes.err !== null) {
      detailError.value = toApiError(detRes.err).message
    }
    if (verRes.err === null && verRes.value !== null) {
      versions.value = Array.isArray(verRes.value) ? verRes.value : []
    } else if (verRes.err !== null) {
      versionsError.value = toApiError(verRes.err).message
    }
    detailLoading.value = false
    versionsLoading.value = false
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
    if (seq !== previewSeq) return
    previewError.value = toApiError(e).message
  } finally {
    if (seq === previewSeq) previewLoading.value = false
  }
}

async function reloadVersions() {
  const projectId = store.activeProject?.id
  const pageId = activePageId.value
  if (!projectId || !pageId) return
  const seq = ++versionsSeq
  versionsLoading.value = true
  versionsError.value = null
  try {
    const list = await call(UiPageVersionsList, projectId, pageId)
    if (seq !== versionsSeq || pageId !== activePageId.value) return
    versions.value = Array.isArray(list) ? list : []
  } catch (e) {
    if (seq !== versionsSeq) return
    versionsError.value = toApiError(e).message
  } finally {
    if (seq === versionsSeq) versionsLoading.value = false
  }
}

// Muat ulang halaman saat proyek aktif berubah.
watch(
  () => store.activeProject?.id ?? null,
  (projectId) => {
    pagesSeq++
    pageSeq++
    previewSeq++
    relationsSeq++
    versionsSeq++
    pages.value = []
    pagesLoading.value = false
    pagesError.value = null
    activePageId.value = null
    detail.value = null
    detailLoading.value = false
    detailError.value = null
    versions.value = []
    versionsLoading.value = false
    versionsError.value = null
    previewHtml.value = ''
    previewLoading.value = false
    previewError.value = null
    tokens.value = []
    mode.value = 'preview'
    breakpoint.value = 'desktop'
    activeTab.value = 'inspect'
    navigateNotice.value = ''
    resetEditor()
    resetSelection()
    pageModal.value = null
    deleteTarget.value = null
    pendingAction.value = null
    void ai.loadForProject(projectId ?? null, true)
    if (projectId) {
      void loadPages(projectId)
      void loadTokens(projectId)
    }
  },
  { immediate: true },
)

watch(activePageId, (pageId) => {
  const projectId = store.activeProject?.id
  if (!projectId || !pageId) {
    pageSeq++
    previewSeq++
    relationsSeq++
    versionsSeq++
    detail.value = null
    detailLoading.value = false
    detailError.value = null
    previewHtml.value = ''
    previewError.value = null
    previewLoading.value = false
    versions.value = []
    versionsLoading.value = false
    versionsError.value = null
    navigateNotice.value = ''
    resetEditor()
    resetSelection()
    return
  }
  // Kosongkan state halaman sebelumnya sebelum memuat halaman baru agar data
  // atau aksi halaman lama tidak tampil/tersimpan ke halaman yang baru dipilih.
  detail.value = null
  detailError.value = null
  versions.value = []
  versionsError.value = null
  previewHtml.value = ''
  previewError.value = null
  navigateNotice.value = ''
  detailLoading.value = true
  previewLoading.value = true
  versionsLoading.value = true
  resetEditor()
  resetSelection()
  void loadPageData(projectId, pageId)
})

function withDirtyGuard(action: () => void) {
  if (editorDirty.value) {
    pendingAction.value = action
    return
  }
  action()
}

function confirmDiscard() {
  const action = pendingAction.value
  pendingAction.value = null
  if (action) action()
}

function cancelDiscard() {
  pendingAction.value = null
}

function selectPage(pageId: string) {
  if (pageId === activePageId.value) return
  withDirtyGuard(() => {
    activePageId.value = pageId
  })
}

function setMode(value: CanvasMode) {
  if (value === mode.value) return
  mode.value = value
  resetSelection()
  navigateNotice.value = ''
  void reloadPreview()
}

function setBreakpoint(value: CanvasBreakpoint) {
  breakpoint.value = value
}

function onToolbarHistory() {
  activeTab.value = 'versions'
}

function onEditorInput(value: string) {
  editorHtml.value = value
  editorDirty.value = value !== (detail.value?.page.html ?? '')
  if (lostKeys.value.length > 0) lostKeys.value = []
  assignedKeys.value = []
  saveError.value = null
  saveStatus.value = null
}

function onNoteInput(value: string) {
  editorNote.value = value
}

async function savePage(allowRemove: string[] = []) {
  const projectId = store.activeProject?.id
  const pageId = activePageId.value
  if (
    !projectId ||
    !pageId ||
    saving.value ||
    detailLoading.value ||
    !detail.value ||
    detail.value.page.id !== pageId
  ) {
    return
  }
  saving.value = true
  saveError.value = null
  saveStatus.value = null
  const htmlToSave = editorHtml.value
  const note = editorNote.value
  try {
    const res = await call(UiPageSave, projectId, pageId, htmlToSave, note, allowRemove)
    if (projectId !== store.activeProject?.id || pageId !== activePageId.value) return
    editorHtml.value = res.html
    editorNote.value = ''
    editorDirty.value = false
    lostKeys.value = []
    assignedKeys.value = Array.isArray(res.assignedKeys) ? res.assignedKeys : []
    savedVersion.value = res.version
    saveStatus.value = t('uiux.editor.saved', { version: res.version })
    pages.value = pages.value.map((p) => (p.id === res.page.id ? res.page : p))
    await loadPageData(projectId, pageId, { keepEditor: true })
  } catch (e) {
    const err = toApiError(e)
    if (err.code === 'MF-VAL-NODE_ID_LOST') {
      const rawKeys = err.details?.nodeKeys
      lostKeys.value = Array.isArray(rawKeys)
        ? rawKeys.filter((k): k is string => typeof k === 'string')
        : []
    }
    saveError.value = err.message
  } finally {
    saving.value = false
  }
}

function allowRemoveLostKeys() {
  void savePage([...lostKeys.value])
}

// --- Kanvas: pesan dari iframe ---

function onInspect(payload: InspectPayload) {
  if (mode.value !== 'inspect') return
  activeTab.value = 'inspect'
  const node = pageNodes.value.find((n) => n.nodeKey === payload.id)
  if (!node) {
    selectedNodeKey.value = null
    unknownNodeKey.value = payload.id
    relations.value = []
    relationsError.value = null
    return
  }
  unknownNodeKey.value = null
  selectedNodeKey.value = node.nodeKey
  void loadRelations(node.id)
}

async function loadRelations(nodeId: string) {
  const seq = ++relationsSeq
  relationsLoading.value = true
  relationsError.value = null
  try {
    const list = await call(UiNodeRelations, nodeId)
    if (seq !== relationsSeq) return
    relations.value = Array.isArray(list) ? list : []
  } catch (e) {
    if (seq !== relationsSeq) return
    relations.value = []
    relationsError.value = toApiError(e).message
  } finally {
    if (seq === relationsSeq) relationsLoading.value = false
  }
}

function normalizeTarget(value: string): string {
  let v = value.trim()
  if (v.startsWith('#')) v = v.slice(1).trim()
  if (v.length > 1 && v.endsWith('/')) v = v.slice(0, -1)
  return v.toLowerCase()
}

function onNavigate(payload: NavigatePayload) {
  // Navigasi hanya untuk interaksi PREVIEW; di INSPECT klik hanya memeriksa node.
  if (mode.value !== 'preview') return
  const target = payload.target
  const norm = normalizeTarget(target)
  if (!norm) return
  const match =
    pages.value.find((p) => p.id === target || p.id.toLowerCase() === norm) ??
    pages.value.find((p) => p.route.trim() !== '' && normalizeTarget(p.route) === norm)
  if (!match) {
    navigateNotice.value = t('uiux.canvas.navigateUnknown', { target })
    return
  }
  navigateNotice.value = ''
  if (match.id === activePageId.value) return
  withDirtyGuard(() => {
    activePageId.value = match.id
  })
}

function onRuntimeError(payload: RuntimeErrorPayload) {
  if (mode.value !== 'debug') return
  if (!detail.value || detail.value.page.id !== activePageId.value) return
  void reportRuntimeError(payload, { kind: 'runtime' })
}

function onDebugStatusFilter(value: string) {
  void applyDebugHistoryFilter({ status: value })
}

function onDebugSeverityFilter(value: string) {
  void applyDebugHistoryFilter({ severity: value })
}

// --- Aksi panel ---

function onDefsChanged() {
  const projectId = store.activeProject?.id
  const pageId = activePageId.value
  if (projectId && pageId) void loadPageData(projectId, pageId, { keepEditor: true })
}

function onFlowSaved(updated: uiux.Page) {
  pages.value = pages.value.map((p) => (p.id === updated.id ? updated : p))
  if (detail.value && detail.value.page.id === updated.id) {
    detail.value = {
      ...detail.value,
      page: { ...detail.value.page, uxFlow: updated.uxFlow, updatedAt: updated.updatedAt },
    }
  }
}

async function onAiDecided(
  proposal: features.Proposal,
  action: 'approved' | 'rejected',
): Promise<void> {
  const projectId = store.activeProject?.id
  if (!projectId || action !== 'approved') return
  if (proposal.type !== 'ui_page_generation' && proposal.type !== 'ux_suggestion') return
  const payload = (proposal.payload ?? {}) as Record<string, unknown>
  const payloadPageId = typeof payload.page_id === 'string' ? payload.page_id : ''
  const isNewPage = proposal.type === 'ui_page_generation' && payloadPageId === ''
  await loadPages(projectId)
  if (!projectId || projectId !== store.activeProject?.id) return
  let nextId = payloadPageId
  if (isNewPage) {
    // Halaman baru dibuat backend saat approve; cari berdasarkan route/nama.
    const route = typeof payload.route === 'string' ? payload.route : ''
    const name = typeof payload.name === 'string' ? payload.name : ''
    const match = pages.value.find(
      (pg) => (route !== '' && pg.route === route) || (name !== '' && pg.name === name),
    )
    if (match) nextId = match.id
  }
  if (nextId && pages.value.some((p) => p.id === nextId)) {
    if (activePageId.value === nextId) {
      await loadPageData(projectId, nextId, { keepEditor: editorDirty.value })
    } else {
      activePageId.value = nextId
    }
  } else if (activePageId.value) {
    await loadPageData(projectId, activePageId.value, { keepEditor: editorDirty.value })
  }
}

async function onRestored(pageId: string, fromVersion: number, result: uiux.SaveResult) {
  pages.value = pages.value.map((p) => (p.id === result.page.id ? result.page : p))
  // Abaikan bila pengguna sudah pindah halaman/proyek saat restore berjalan.
  if (pageId !== activePageId.value || result.page.id !== activePageId.value) return
  editorHtml.value = result.html
  editorNote.value = ''
  editorDirty.value = false
  lostKeys.value = []
  assignedKeys.value = []
  saveError.value = null
  savedVersion.value = result.version
  saveStatus.value = t('uiux.versions.restored', { version: fromVersion, newVersion: result.version })
  const projectId = store.activeProject?.id
  if (projectId) await loadPageData(projectId, pageId, { keepEditor: true })
}

// --- CRUD halaman ---

function openCreatePage() {
  pageModalError.value = null
  pageModal.value = { mode: 'create', page: null }
}

function openEditPage(page: uiux.Page) {
  pageModalError.value = null
  pageModal.value = { mode: 'edit', page }
}

function closePageModal() {
  if (pageModalSaving.value) return
  pageModal.value = null
  pageModalError.value = null
}

async function submitPageModal(payload: PageFormPayload) {
  const modal = pageModal.value
  const projectId = store.activeProject?.id
  if (!modal || !projectId || pageModalSaving.value) return
  pageModalSaving.value = true
  pageModalError.value = null
  try {
    if (modal.mode === 'edit' && modal.page) {
      const input = { ...payload, uxFlow: modal.page.uxFlow ?? [] } as unknown as uiux.PageInput
      const updated = await call(UiPagesUpdate, projectId, modal.page.id, input)
      if (projectId !== store.activeProject?.id) return
      pages.value = pages.value.map((p) => (p.id === updated.id ? updated : p))
      if (detail.value && detail.value.page.id === updated.id) {
        detail.value = {
          ...detail.value,
          page: { ...detail.value.page, ...updated },
        } as uiux.PageDetail
      }
      pageModal.value = null
    } else {
      const input = { ...payload, uxFlow: [] } as unknown as uiux.PageInput
      const created = await call(UiPagesCreate, projectId, input)
      if (projectId !== store.activeProject?.id) return
      pages.value = [...pages.value, created]
      pageModal.value = null
      activePageId.value = created.id
    }
  } catch (e) {
    pageModalError.value = toApiError(e).message
  } finally {
    pageModalSaving.value = false
  }
}

function askDeletePage(page: uiux.Page) {
  deleteError.value = null
  deleteTarget.value = page
}

function closeDeleteModal() {
  if (deletingPage.value) return
  deleteTarget.value = null
  deleteError.value = null
}

async function confirmDeletePage() {
  const target = deleteTarget.value
  const projectId = store.activeProject?.id
  if (!target || !projectId || deletingPage.value) return
  deletingPage.value = true
  deleteError.value = null
  try {
    await call(UiPagesDelete, projectId, target.id)
    if (projectId !== store.activeProject?.id) return
    deleteTarget.value = null
    pages.value = pages.value.filter((p) => p.id !== target.id)
    if (activePageId.value === target.id) {
      activePageId.value = pages.value[0]?.id ?? null
    }
  } catch (e) {
    deleteError.value = toApiError(e).message
  } finally {
    deletingPage.value = false
  }
}
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.uiUx.title')" :description="t('pages.uiUx.description')" />

    <div v-if="pageLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('uiux.loading') }}
    </div>

    <div v-else-if="store.error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('uiux.loadError') }}</p>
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
      icon="bx-layout"
      :title="t('uiux.noProjectTitle')"
      :description="t('uiux.noProjectBody')"
    />

    <div
      v-else
      data-uiux-grid
      class="grid grid-cols-1 gap-4 lg:grid-cols-[220px_minmax(0,1fr)] xl:grid-cols-[220px_minmax(0,1fr)_350px]"
    >
      <!-- Sidebar halaman -->
      <PageSidebar
        :pages="pages"
        :active-page-id="activePageId"
        :loading="pagesLoading"
        :error="pagesError"
        @select="selectPage"
        @create="openCreatePage"
        @edit="openEditPage"
        @delete="askDeletePage"
        @retry="loadPages(project.id)"
      />

      <!-- Kanvas + editor HTML -->
      <div class="flex min-w-0 flex-col gap-3">
        <section class="flex min-w-0 flex-col rounded-lg border border-mf-border bg-mf-surface">
          <CanvasToolbar
            :mode="mode"
            :breakpoint="breakpoint"
            :page-version="pageVersion"
            :saving="saving"
            :disabled="detailLoading || !detail"
            :history-open="activeTab === 'versions'"
            @update:mode="setMode"
            @update:breakpoint="setBreakpoint"
            @save="savePage()"
            @history="onToolbarHistory"
          />

          <div class="flex min-w-0 flex-col gap-2 p-3">
            <p class="text-[11px] text-mf-muted">
              {{
                mode === 'inspect'
                  ? t('uiux.mode.inspectHint')
                  : mode === 'debug'
                    ? t('uiux.mode.debugHint')
                    : t('uiux.mode.previewHint')
              }}
            </p>

            <div
              v-if="!currentPage"
              class="flex h-64 items-center justify-center rounded-md border border-dashed border-mf-border bg-mf-canvas p-4 text-center text-[13px] text-mf-muted"
            >
              {{ t('uiux.canvas.emptyPage') }}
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
                {{ t('uiux.canvas.previewError') }} {{ previewError }}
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
                  {{ t('uiux.canvas.loading') }}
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
                    :title="t('uiux.canvas.frameTitle', { name: currentPage.name })"
                    :highlight-keys="mode === 'debug' ? debugHighlightedKeys : undefined"
                    @inspect="onInspect"
                    @navigate="onNavigate"
                    @runtime-error="onRuntimeError"
                  />
                </div>
                <div
                  v-else
                  class="flex h-full items-center justify-center p-4 text-center text-[13px] text-mf-muted"
                >
                  {{ t('uiux.canvas.noPreview') }}
                </div>
              </div>

              <div
                v-if="mode === 'debug' && detail"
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
                  :errors="canvasLiveErrors"
                  :selected-id="selectedCanvasErrorId"
                  :empty-text="t('debug.overlayEmpty')"
                  :action-error="debugActionError"
                  :busy-id="debugResolvingId"
                  @select="selectCanvasError"
                  @resolve="setDebugResolution"
                />
              </div>

              <p
                v-if="navigateNotice"
                data-navigate-notice
                role="status"
                class="rounded-md border border-mf-inspect/40 bg-mf-inspect/10 px-3 py-1.5 text-[12px] text-mf-text"
              >
                {{ navigateNotice }}
              </p>
            </template>
          </div>
        </section>

        <HtmlEditorPanel
          v-if="currentPage"
          :model-value="editorHtml"
          :note="editorNote"
          :saving="saving"
          :dirty="editorDirty"
          :status-message="saveStatus"
          :error-message="saveError"
          :lost-keys="lostKeys"
          :assigned-keys="assignedKeys"
          @update:model-value="onEditorInput"
          @update:note="onNoteInput"
          @apply="savePage()"
          @allow-remove="allowRemoveLostKeys"
        />
      </div>

      <!-- Panel inspeksi / definisi / alur / riwayat -->
      <aside
        data-uiux-panel
        class="min-w-0 rounded-lg border border-mf-border bg-mf-surface p-3 lg:col-span-2 xl:col-span-1"
      >
        <div
          role="tablist"
          :aria-label="t('uiux.tabs.label')"
          class="mb-3 flex flex-wrap gap-1 border-b border-mf-border pb-2"
        >
          <button
            v-for="tab in TABS"
            :key="tab.id"
            type="button"
            role="tab"
            :data-tab="tab.id"
            :aria-selected="activeTab === tab.id ? 'true' : 'false'"
            class="rounded-md px-2 py-1 text-[12px] font-medium transition-colors"
            :class="
              activeTab === tab.id
                ? 'bg-mf-primary/20 text-mf-text'
                : 'text-mf-muted hover:bg-mf-app hover:text-mf-text'
            "
            @click="activeTab = tab.id"
          >
            {{ t(tab.labelKey) }}
          </button>
        </div>

        <p v-if="!currentPage && activeTab !== 'ai'" class="text-[12px] text-mf-muted">
          {{ t('uiux.canvas.emptyPage') }}
        </p>
        <template v-else>
          <div v-if="activeTab === 'inspect'" data-panel-content="inspect">
            <h3 class="mb-2 text-[13px] font-semibold text-mf-text">{{ t('uiux.inspector.title') }}</h3>
            <InspectorDrawer
              :mode="mode"
              :node="selectedNode"
              :nodes="pageNodes"
              :relations="relations"
              :relations-loading="relationsLoading"
              :relations-error="relationsError"
              :states="pageStates"
              :interactions="pageInteractions"
              :tokens="tokens"
              :unknown-key="unknownNodeKey"
            />
          </div>

          <div v-else-if="activeTab === 'defs'" data-panel-content="defs">
            <h3 class="mb-2 text-[13px] font-semibold text-mf-text">{{ t('uiux.defs.title') }}</h3>
            <NodeDefsPanel
              :project-id="project.id"
              :node="selectedNode"
              :states="nodeStates"
              :interactions="nodeInteractions"
              @changed="onDefsChanged"
            />
          </div>

          <div v-else-if="activeTab === 'flow' && currentPage" data-panel-content="flow">
            <h3 class="mb-2 text-[13px] font-semibold text-mf-text">{{ t('uiux.flow.title') }}</h3>
            <UxFlowPanel
              :project-id="project.id"
              :page="currentPage"
              :pages="pages"
              :node-keys="nodeKeys"
              @saved="onFlowSaved"
            />
          </div>

          <div v-else-if="activeTab === 'versions' && currentPage" data-panel-content="versions">
            <h3 class="mb-2 text-[13px] font-semibold text-mf-text">{{ t('uiux.versions.title') }}</h3>
            <VersionHistoryPanel
              :project-id="project.id"
              :page-id="currentPage.id"
              :versions="versions"
              :loading="versionsLoading"
              :error="versionsError"
              @restored="onRestored"
              @retry="reloadVersions"
            />
          </div>

          <div v-else-if="activeTab === 'errors'" data-panel-content="errors">
            <h3 class="mb-2 text-[13px] font-semibold text-mf-text">{{ t('debug.history.title') }}</h3>
            <ErrorHistoryPanel
              :project-id="project.id"
              :errors="debugHistory"
              :loading="debugHistoryLoading"
              :error="debugHistoryError"
              :action-error="debugActionError"
              :status-filter="debugHistoryFilter.status"
              :severity-filter="debugHistoryFilter.severity"
              :busy-id="debugResolvingId"
              @update:status-filter="onDebugStatusFilter"
              @update:severity-filter="onDebugSeverityFilter"
              @resolve="setDebugResolution"
              @retry="loadDebugHistory"
            />
          </div>

          <div v-else data-panel-content="ai">
            <AiUxPanel
              :project-id="project.id"
              :page-id="currentPage?.id ?? activePageId"
              :page-name="currentPage?.name ?? ''"
              :node-keys="nodeKeys"
              @decided="onAiDecided"
            />
          </div>
        </template>
      </aside>
    </div>

    <!-- Modal buat/ubah halaman -->
    <PageFormModal
      v-if="pageModal"
      :page="pageModal.page"
      :saving="pageModalSaving"
      :error="pageModalError"
      @close="closePageModal"
      @submit="submitPageModal"
    />

    <!-- Konfirmasi hapus halaman -->
    <ModalDialog
      v-if="deleteTarget"
      :title="t('uiux.pages.deleteTitle')"
      @close="closeDeleteModal"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">
          {{ t('uiux.pages.deleteConfirm', { name: deleteTarget.name }) }}
        </p>
        <p
          v-if="deleteError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ deleteError }}
        </p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="cancel-delete-page"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
            @click="closeDeleteModal"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-action="confirm-delete-page"
            :disabled="deletingPage"
            class="rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="confirmDeletePage"
          >
            {{ deletingPage ? t('uiux.pages.deleting') : t('uiux.pages.deleteSubmit') }}
          </button>
        </div>
      </div>
    </ModalDialog>

    <!-- Konfirmasi buang perubahan HTML -->
    <ModalDialog
      v-if="pendingAction"
      :title="t('uiux.discard.title')"
      @close="cancelDiscard"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">{{ t('uiux.discard.body') }}</p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="keep-editing"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
            @click="cancelDiscard"
          >
            {{ t('uiux.discard.keep') }}
          </button>
          <button
            type="button"
            data-action="discard-edits"
            class="rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90"
            @click="confirmDiscard"
          >
            {{ t('uiux.discard.discard') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </section>
</template>
