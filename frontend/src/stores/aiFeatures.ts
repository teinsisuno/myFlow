import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  AiFeaturesStatus,
  AiProposalApprove,
  AiProposalReject,
  AiProposalsList,
} from '../../wailsjs/go/main/App'
import type { features } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

/** Filter daftar usulan: panel "Usulan AI" menampilkan pending terbaru. */
const PENDING_FILTER = {
  status: 'pending',
  type: '',
  limit: 100,
} as unknown as features.ProposalFilter

export interface ProposalDecisionResult {
  ok: boolean
  message: string | null
}

export const useAiFeaturesStore = defineStore('aiFeatures', () => {
  const projectId = ref<string | null>(null)
  const status = ref<features.Status | null>(null)
  const statusLoading = ref(false)
  const proposals = ref<features.Proposal[]>([])
  const proposalsLoading = ref(false)
  const error = ref<string | null>(null)
  const actionError = ref<string | null>(null)
  const busyId = ref<string | null>(null)

  // Proyek yang status & usulannya sudah pernah dimuat (mencegah load ulang
  // yang memicu reset saat beberapa komponen memakai store bersamaan).
  let loadedProjectId: string | null = null
  let statusSeq = 0
  let listSeq = 0

  const configured = computed(() => status.value?.configured === true)
  const pendingCount = computed(() => proposals.value.length)

  function resetProjectState(): void {
    status.value = null
    proposals.value = []
    statusLoading.value = false
    proposalsLoading.value = false
    error.value = null
    actionError.value = null
    busyId.value = null
  }

  async function loadStatus(pid: string): Promise<void> {
    const seq = ++statusSeq
    statusLoading.value = true
    try {
      const st = await call(AiFeaturesStatus, pid)
      if (seq !== statusSeq || projectId.value !== pid) return
      status.value = st
    } catch (e) {
      if (seq !== statusSeq || projectId.value !== pid) return
      status.value = null
      error.value = toApiError(e).message
    } finally {
      if (seq === statusSeq && projectId.value === pid) statusLoading.value = false
    }
  }

  async function loadProposals(pid: string): Promise<void> {
    const seq = ++listSeq
    proposalsLoading.value = true
    try {
      const list = await call(AiProposalsList, pid, PENDING_FILTER)
      if (seq !== listSeq || projectId.value !== pid) return
      proposals.value = Array.isArray(list) ? list : []
    } catch (e) {
      if (seq !== listSeq || projectId.value !== pid) return
      proposals.value = []
      error.value = toApiError(e).message
    } finally {
      if (seq === listSeq && projectId.value === pid) proposalsLoading.value = false
    }
  }

  async function refresh(pid?: string): Promise<void> {
    const target = pid ?? projectId.value
    if (!target) return
    await Promise.all([loadStatus(target), loadProposals(target)])
  }

  /** Muat status + usulan proyek. `force` memuat ulang walau proyek sama. */
  async function loadForProject(pid: string | null, force = false): Promise<void> {
    if (pid === projectId.value && loadedProjectId === pid && !force) return
    statusSeq++
    listSeq++
    projectId.value = pid
    error.value = null
    actionError.value = null
    if (!pid) {
      loadedProjectId = null
      resetProjectState()
      return
    }
    const switched = loadedProjectId !== pid
    loadedProjectId = pid
    if (switched) {
      status.value = null
      proposals.value = []
      busyId.value = null
    }
    statusLoading.value = true
    proposalsLoading.value = true
    await Promise.all([loadStatus(pid), loadProposals(pid)])
  }

  async function approve(
    id: string,
    edited: Record<string, unknown> | null,
    note: string,
  ): Promise<ProposalDecisionResult> {
    const pid = projectId.value
    if (!pid || busyId.value) return { ok: false, message: null }
    busyId.value = id
    actionError.value = null
    try {
      // edited nil → backend memakai payload tersimpan; cast null agar Wails
      // mengirim null untuk map Go (menjadi nil).
      await call(
        AiProposalApprove,
        pid,
        id,
        (edited ?? null) as unknown as Record<string, unknown>,
        note,
      )
      if (projectId.value === pid) await refresh(pid)
      return { ok: true, message: null }
    } catch (e) {
      const message = toApiError(e).message
      if (projectId.value === pid) actionError.value = message
      return { ok: false, message }
    } finally {
      if (busyId.value === id) busyId.value = null
    }
  }

  async function reject(id: string, note: string): Promise<ProposalDecisionResult> {
    const pid = projectId.value
    if (!pid || busyId.value) return { ok: false, message: null }
    busyId.value = id
    actionError.value = null
    try {
      await call(AiProposalReject, pid, id, note)
      if (projectId.value === pid) await refresh(pid)
      return { ok: true, message: null }
    } catch (e) {
      const message = toApiError(e).message
      if (projectId.value === pid) actionError.value = message
      return { ok: false, message }
    } finally {
      if (busyId.value === id) busyId.value = null
    }
  }

  function reset(): void {
    statusSeq++
    listSeq++
    projectId.value = null
    loadedProjectId = null
    resetProjectState()
  }

  return {
    projectId,
    status,
    statusLoading,
    proposals,
    proposalsLoading,
    error,
    actionError,
    busyId,
    configured,
    pendingCount,
    loadForProject,
    refresh,
    approve,
    reject,
    reset,
  }
})
