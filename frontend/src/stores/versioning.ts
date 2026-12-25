import { defineStore } from 'pinia'
import { ref } from 'vue'
import { SnapshotCreate, SnapshotDiff, SnapshotRestore, SnapshotsList } from '../../wailsjs/go/main/App'
import type { versioning } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

export const useVersioningStore = defineStore('versioning', () => {
  const projectId = ref<string | null>(null)
  const snapshots = ref<versioning.Snapshot[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref<string | null>(null)
  const actionError = ref<string | null>(null)
  const busy = ref<string | null>(null)

  const diff = ref<versioning.SnapshotDiff | null>(null)
  const diffLoading = ref(false)
  const diffError = ref<string | null>(null)

  const lastRestore = ref<versioning.RestoreResult | null>(null)
  const waitingApproval = ref(false)

  let loadSeq = 0
  let diffSeq = 0

  async function load(pid: string | null, force = false): Promise<void> {
    if (!pid) {
      loadSeq++
      diffSeq++
      projectId.value = null
      snapshots.value = []
      loading.value = false
      loaded.value = false
      error.value = null
      actionError.value = null
      busy.value = null
      diff.value = null
      diffLoading.value = false
      diffError.value = null
      lastRestore.value = null
      waitingApproval.value = false
      return
    }
    if (pid === projectId.value && loaded.value && !force) return
    const token = ++loadSeq
    const switched = projectId.value !== pid
    projectId.value = pid
    if (switched) {
      snapshots.value = []
      diff.value = null
      diffError.value = null
      actionError.value = null
      lastRestore.value = null
    }
    loading.value = true
    error.value = null
    try {
      const list = await call(SnapshotsList, pid, 50)
      if (token !== loadSeq || projectId.value !== pid) return
      snapshots.value = Array.isArray(list) ? list : []
      loaded.value = true
    } catch (e) {
      if (token !== loadSeq || projectId.value !== pid) return
      snapshots.value = []
      error.value = toApiError(e).message
      loaded.value = false
    } finally {
      if (token === loadSeq && projectId.value === pid) loading.value = false
    }
  }

  async function refresh(): Promise<void> {
    if (projectId.value) await load(projectId.value, true)
  }

  async function create(note: string): Promise<versioning.Snapshot | null> {
    const pid = projectId.value
    if (!pid || busy.value) return null
    busy.value = 'create'
    actionError.value = null
    try {
      const created = await call(SnapshotCreate, pid, note)
      if (projectId.value === pid) await load(pid, true)
      return created
    } catch (e) {
      if (projectId.value === pid) actionError.value = toApiError(e).message
      return null
    } finally {
      if (busy.value === 'create') busy.value = null
    }
  }

  async function compare(fromId: string, toId: string): Promise<void> {
    const pid = projectId.value
    if (!pid) return
    const token = ++diffSeq
    diffLoading.value = true
    diffError.value = null
    try {
      const res = await call(SnapshotDiff, pid, fromId, toId)
      if (token !== diffSeq || projectId.value !== pid) return
      diff.value = res
    } catch (e) {
      if (token !== diffSeq || projectId.value !== pid) return
      diff.value = null
      diffError.value = toApiError(e).message
    } finally {
      if (token === diffSeq) diffLoading.value = false
    }
  }

  function clearDiff(): void {
    diffSeq++
    diff.value = null
    diffError.value = null
    diffLoading.value = false
  }

  async function restore(id: string): Promise<boolean> {
    const pid = projectId.value
    if (!pid || busy.value) return false
    busy.value = 'restore'
    actionError.value = null
    lastRestore.value = null
    waitingApproval.value = true
    try {
      const res = await call(SnapshotRestore, pid, id)
      if (projectId.value !== pid) return false
      lastRestore.value = res
      await load(pid, true)
      return true
    } catch (e) {
      if (projectId.value === pid) actionError.value = toApiError(e).message
      return false
    } finally {
      if (projectId.value === pid) waitingApproval.value = false
      if (busy.value === 'restore') busy.value = null
    }
  }

  function reset(): void {
    loadSeq++
    diffSeq++
    projectId.value = null
    snapshots.value = []
    loading.value = false
    loaded.value = false
    error.value = null
    actionError.value = null
    busy.value = null
    diff.value = null
    diffLoading.value = false
    diffError.value = null
    lastRestore.value = null
    waitingApproval.value = false
  }

  return {
    projectId,
    snapshots,
    loading,
    loaded,
    error,
    actionError,
    busy,
    diff,
    diffLoading,
    diffError,
    lastRestore,
    waitingApproval,
    load,
    refresh,
    create,
    compare,
    clearDiff,
    restore,
    reset,
  }
})
