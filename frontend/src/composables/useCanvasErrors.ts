import { computed, ref, watch, type Ref } from 'vue'
import { DebugErrorResolve, DebugErrorSave, DebugErrorsList } from '../../wailsjs/go/main/App'
import type { debugx } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import type { RuntimeErrorPayload } from '../lib/canvasBridge'

/** Batas daftar error langsung (overlay kanvas) yang disimpan di memori. */
export const MAX_LIVE_ERRORS = 50

export interface CanvasHistoryFilter {
  status: string
  severity: string
}

export interface UseCanvasErrorsOptions {
  projectId: Ref<string | null>
  pageId: Ref<string | null>
  /** Sumber error yang dicatat (default 'canvas'); dipakai ulang sesi_11 (backend). */
  source?: string
}

/**
 * Composable bersama untuk menangkap error runtime kanvas (mode DEBUG),
 * menyimpannya lewat DebugErrorSave, memelihara daftar error sesi + Error
 * History, highlight node, dan resolusi eksplisit. Dipakai ulang oleh Backend
 * Wiring (sesi 11).
 */
export function useCanvasErrors(options: UseCanvasErrorsOptions) {
  const source = options.source ?? 'canvas'

  const liveErrors = ref<debugx.DebugLog[]>([])
  const selectedErrorId = ref<string | null>(null)
  const saving = ref(false)
  const saveError = ref<string | null>(null)

  const history = ref<debugx.DebugLog[]>([])
  const historyLoading = ref(false)
  const historyError = ref<string | null>(null)
  const historyFilter = ref<CanvasHistoryFilter>({ status: '', severity: '' })

  const resolvingId = ref<string | null>(null)
  const actionError = ref<string | null>(null)

  /** Hook untuk workflow "Perbaiki dengan AI" (sesi 14); belum dipakai UI. */
  const fixRequest = ref<debugx.DebugLog | null>(null)

  let historySeq = 0
  let pendingSaves = 0
  let livePageToken = 0

  const selectedError = computed(
    () => liveErrors.value.find((e) => e.id === selectedErrorId.value) ?? null,
  )
  const highlightedKeys = computed(() => {
    const current = selectedError.value
    if (!current || current.resolutionStatus !== 'open') return []
    return current.nodeKey ? [current.nodeKey] : []
  })

  function upsertLive(saved: debugx.DebugLog): void {
    const index = liveErrors.value.findIndex((e) => e.id === saved.id)
    if (index >= 0) {
      const next = [...liveErrors.value]
      next[index] = saved
      liveErrors.value = next
      return
    }
    liveErrors.value = [saved, ...liveErrors.value].slice(0, MAX_LIVE_ERRORS)
  }

  function resetLive(): void {
    livePageToken++
    pendingSaves = 0
    saving.value = false
    liveErrors.value = []
    selectedErrorId.value = null
    saveError.value = null
    actionError.value = null
    resolvingId.value = null
  }

  async function reportRuntimeError(
    payload: RuntimeErrorPayload,
    extraMeta: Record<string, unknown> = {},
  ): Promise<debugx.DebugLog | null> {
    const projectId = options.projectId.value
    const pageId = options.pageId.value
    if (!projectId || !pageId) return null
    const token = livePageToken
    const meta = {
      timestamp: payload.timestamp,
      level: payload.level,
      ...extraMeta,
    }
    const input = {
      pageId,
      nodeKey: payload.nodeKey ?? '',
      severity: payload.level === 'warning' ? 'warning' : 'error',
      source,
      message: payload.message,
      stackTrace: payload.stack,
      metaJson: JSON.stringify(meta),
    }
    pendingSaves++
    saving.value = true
    saveError.value = null
    try {
      const saved = await call(DebugErrorSave, projectId, input as unknown as debugx.ErrorInput)
      if (
        token !== livePageToken ||
        projectId !== options.projectId.value ||
        pageId !== options.pageId.value
      ) {
        return saved
      }
      upsertLive(saved)
      // Error terbaru otomatis dipilih agar node langsung tersorot & detail tampil.
      selectedErrorId.value = saved.id
      void loadHistory()
      return saved
    } catch (e) {
      if (token === livePageToken && projectId === options.projectId.value) {
        saveError.value = toApiError(e).message
      }
      return null
    } finally {
      pendingSaves = Math.max(0, pendingSaves - 1)
      if (token === livePageToken) saving.value = pendingSaves > 0
    }
  }

  function selectError(id: string | null): void {
    selectedErrorId.value = id
  }

  async function loadHistory(): Promise<void> {
    const projectId = options.projectId.value
    if (!projectId) {
      history.value = []
      historyError.value = null
      historyLoading.value = false
      return
    }
    const seq = ++historySeq
    historyLoading.value = true
    historyError.value = null
    try {
      const filter = {
        status: historyFilter.value.status,
        severity: historyFilter.value.severity,
        pageId: '',
        nodeKey: '',
      } as unknown as debugx.ErrorFilter
      const list = await call(DebugErrorsList, projectId, filter)
      if (seq !== historySeq) return
      history.value = Array.isArray(list) ? list : []
    } catch (e) {
      if (seq !== historySeq) return
      historyError.value = toApiError(e).message
    } finally {
      if (seq === historySeq) historyLoading.value = false
    }
  }

  async function applyHistoryFilter(patch: Partial<CanvasHistoryFilter>): Promise<void> {
    historyFilter.value = { ...historyFilter.value, ...patch }
    await loadHistory()
  }

  async function setResolution(
    id: string,
    status: 'resolved' | 'ignored' | 'open',
  ): Promise<debugx.DebugLog | null> {
    const projectId = options.projectId.value
    if (!projectId || resolvingId.value) return null
    resolvingId.value = id
    actionError.value = null
    try {
      const updated = await call(DebugErrorResolve, projectId, id, status)
      if (projectId !== options.projectId.value) return updated
      history.value = history.value.map((e) => (e.id === updated.id ? updated : e))
      liveErrors.value = liveErrors.value.map((e) => (e.id === updated.id ? updated : e))
      void loadHistory()
      return updated
    } catch (e) {
      actionError.value = toApiError(e).message
      return null
    } finally {
      if (projectId === options.projectId.value) resolvingId.value = null
    }
  }

  /** Hook AI fix (sesi 14) — sengaja belum dihubungkan ke UI. */
  function onFixRequest(error: debugx.DebugLog): void {
    fixRequest.value = error
  }

  watch(
    () => options.pageId.value,
    () => {
      resetLive()
    },
  )

  watch(
    () => options.projectId.value,
    (projectId) => {
      historySeq++
      resetLive()
      history.value = []
      historyError.value = null
      historyLoading.value = false
      historyFilter.value = { status: '', severity: '' }
      if (projectId) void loadHistory()
    },
    { immediate: true },
  )

  return {
    liveErrors,
    selectedErrorId,
    selectedError,
    highlightedKeys,
    saving,
    saveError,
    history,
    historyLoading,
    historyError,
    historyFilter,
    resolvingId,
    actionError,
    fixRequest,
    reportRuntimeError,
    selectError,
    loadHistory,
    applyHistoryFilter,
    setResolution,
    onFixRequest,
  }
}
