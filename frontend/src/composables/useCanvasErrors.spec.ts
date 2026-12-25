import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref, type EffectScope } from 'vue'
import { DebugErrorResolve, DebugErrorSave, DebugErrorsList } from '../../wailsjs/go/main/App'
import type { debugx } from '../../wailsjs/go/models'
import { useCanvasErrors } from './useCanvasErrors'
import type { RuntimeErrorPayload } from '../lib/canvasBridge'

vi.mock('../../wailsjs/go/main/App', () => ({
  DebugErrorResolve: vi.fn(),
  DebugErrorSave: vi.fn(),
  DebugErrorsList: vi.fn(),
}))

const mockedList = vi.mocked(DebugErrorsList)
const mockedSave = vi.mocked(DebugErrorSave)
const mockedResolve = vi.mocked(DebugErrorResolve)

function makeLog(over: Partial<Record<string, unknown>> = {}): debugx.DebugLog {
  return {
    id: 'dbg1',
    projectId: 'p1',
    pageId: 'pg1',
    nodeKey: 'btn-bad-01',
    taskId: '',
    severity: 'error',
    source: 'canvas',
    message: 'TypeError: boom',
    stackTrace: 'at onclick',
    metaJson: '{}',
    resolutionStatus: 'open',
    occurrences: 1,
    createdAt: '2026-12-25T00:00:00Z',
    updatedAt: '2026-12-25T00:00:00Z',
    resolvedAt: '',
    ...over,
  } as unknown as debugx.DebugLog
}

function runtimeError(over: Partial<RuntimeErrorPayload> = {}): RuntimeErrorPayload {
  return {
    message: 'TypeError: boom',
    stack: 'at onclick',
    level: 'error',
    nodeKey: 'btn-bad-01',
    timestamp: '2026-12-25T00:00:00Z',
    ...over,
  }
}

let scope: EffectScope | null = null

function setup(projectId: string | null = 'p1', pageId: string | null = 'pg1') {
  const projectRef = ref(projectId)
  const pageRef = ref(pageId)
  scope = effectScope()
  const api = scope.run(() =>
    useCanvasErrors({ projectId: projectRef, pageId: pageRef }),
  )!
  return { api, projectRef, pageRef }
}

describe('useCanvasErrors', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedList.mockReset().mockResolvedValue([makeLog()] as unknown as debugx.DebugLog[])
    mockedSave.mockReset()
    mockedResolve.mockReset()
  })

  afterEach(() => {
    scope?.stop()
    scope = null
  })

  it('memuat Error History saat proyek aktif tersedia', async () => {
    const { api } = setup()
    await nextTick()
    await Promise.resolve()
    expect(mockedList).toHaveBeenCalledWith('p1', {
      status: '',
      severity: '',
      pageId: '',
      nodeKey: '',
    })
    expect(api.history.value).toHaveLength(1)
    expect(api.historyError.value).toBeNull()
  })

  it('mencatat runtime error, memilih error terbaru, dan menyorot node-nya', async () => {
    mockedSave.mockResolvedValueOnce(makeLog())
    const { api } = setup()
    const saved = await api.reportRuntimeError(runtimeError(), { kind: 'runtime' })
    expect(saved?.id).toBe('dbg1')
    expect(mockedSave).toHaveBeenCalledWith('p1', {
      pageId: 'pg1',
      nodeKey: 'btn-bad-01',
      severity: 'error',
      source: 'canvas',
      message: 'TypeError: boom',
      stackTrace: 'at onclick',
      metaJson: JSON.stringify({ timestamp: '2026-12-25T00:00:00Z', level: 'error', kind: 'runtime' }),
    })
    expect(api.liveErrors.value).toHaveLength(1)
    expect(api.selectedErrorId.value).toBe('dbg1')
    expect(api.highlightedKeys.value).toEqual(['btn-bad-01'])

    // Kejadian berulang (id sama, occurrences naik) → satu entri, counter naik.
    mockedSave.mockResolvedValueOnce(makeLog({ occurrences: 2 }))
    await api.reportRuntimeError(runtimeError())
    expect(api.liveErrors.value).toHaveLength(1)
    expect(api.liveErrors.value[0].occurrences).toBe(2)

    // Error lain (id berbeda) ditambahkan di atas & dipilih.
    mockedSave.mockResolvedValueOnce(makeLog({ id: 'dbg2', message: 'Error lain', nodeKey: '' }))
    await api.reportRuntimeError(runtimeError({ message: 'Error lain', nodeKey: null }))
    expect(api.liveErrors.value).toHaveLength(2)
    expect(api.liveErrors.value[0].id).toBe('dbg2')
    expect(api.selectedErrorId.value).toBe('dbg2')
    // Tanpa node_key → tidak ada highlight (tidak menebak).
    expect(api.highlightedKeys.value).toEqual([])

    api.selectError('dbg1')
    expect(api.highlightedKeys.value).toEqual(['btn-bad-01'])

    // Setelah error di-resolve, node tidak lagi disorot sebagai bermasalah.
    mockedResolve.mockResolvedValueOnce(
      makeLog({ resolutionStatus: 'resolved', resolvedAt: '2026-12-25T01:00:00Z' }),
    )
    await api.setResolution('dbg1', 'resolved')
    expect(api.highlightedKeys.value).toEqual([])
  })

  it('memetakan level warning ke severity warning dan menahan error simpan', async () => {
    mockedSave.mockRejectedValueOnce(JSON.stringify({ code: 'MF-VAL-400', message: 'Node tidak ditemukan.' }))
    const { api } = setup()
    const failed = await api.reportRuntimeError(runtimeError({ level: 'warning' }))
    expect(failed).toBeNull()
    expect(api.saveError.value).toBe('Node tidak ditemukan.')
    expect(api.liveErrors.value).toHaveLength(0)
    expect(api.saving.value).toBe(false)

    mockedSave.mockResolvedValueOnce(makeLog({ severity: 'warning' }))
    await api.reportRuntimeError(runtimeError({ level: 'warning' }))
    expect(mockedSave).toHaveBeenLastCalledWith(
      'p1',
      expect.objectContaining({ severity: 'warning' }),
    )
    expect(api.saveError.value).toBeNull()
  })

  it('mengabaikan error yang selesai setelah halaman/proyek berganti', async () => {
    let resolveSave: (v: debugx.DebugLog) => void = () => {}
    mockedSave.mockReturnValueOnce(
      new Promise<debugx.DebugLog>((resolve) => {
        resolveSave = resolve
      }),
    )
    const { api, pageRef } = setup()
    const pending = api.reportRuntimeError(runtimeError())
    expect(api.saving.value).toBe(true)

    pageRef.value = 'pg2'
    await nextTick()
    expect(api.liveErrors.value).toHaveLength(0)
    expect(api.selectedErrorId.value).toBeNull()
    expect(api.highlightedKeys.value).toEqual([])

    resolveSave(makeLog())
    await pending
    expect(api.liveErrors.value).toHaveLength(0)
  })

  it('menerapkan filter history, resolusikan error, dan mengelola error aksi', async () => {
    const { api } = setup()
    await api.applyHistoryFilter({ status: 'open', severity: 'error' })
    expect(mockedList).toHaveBeenLastCalledWith('p1', {
      status: 'open',
      severity: 'error',
      pageId: '',
      nodeKey: '',
    })

    mockedResolve.mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-404', message: 'Log error tidak ditemukan.' }))
    expect(await api.setResolution('dbg1', 'resolved')).toBeNull()
    expect(api.actionError.value).toBe('Log error tidak ditemukan.')
    expect(api.resolvingId.value).toBeNull()

    mockedResolve.mockResolvedValueOnce(makeLog({ resolutionStatus: 'resolved', resolvedAt: '2026-12-25T01:00:00Z' }))
    const updated = await api.setResolution('dbg1', 'resolved')
    expect(mockedResolve).toHaveBeenCalledWith('p1', 'dbg1', 'resolved')
    expect(updated?.resolutionStatus).toBe('resolved')
    expect(api.actionError.value).toBeNull()
    expect(api.history.value[0].resolutionStatus).toBe('resolved')
  })

  it('mengosongkan history & memuat ulang saat proyek berganti; hook onFixRequest tersedia', async () => {
    const { api, projectRef } = setup()
    await nextTick()
    expect(mockedList).toHaveBeenCalledTimes(1)

    mockedList.mockResolvedValueOnce([] as unknown as debugx.DebugLog[])
    projectRef.value = 'p2'
    await nextTick()
    await Promise.resolve()
    expect(mockedList).toHaveBeenLastCalledWith('p2', {
      status: '',
      severity: '',
      pageId: '',
      nodeKey: '',
    })
    expect(api.history.value).toHaveLength(0)

    const log = makeLog()
    expect(api.fixRequest.value).toBeNull()
    api.onFixRequest(log)
    expect(api.fixRequest.value?.id).toBe('dbg1')
  })
})
