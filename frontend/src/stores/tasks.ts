import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  AgentPolicyGet,
  AgentPolicySet,
  ApprovalDecide,
  ApprovalsHistoryList,
  ApprovalsPendingList,
  TaskCancel,
  TasksList,
  TerminalAllowlistGet,
  TerminalAllowlistSet,
} from '../../wailsjs/go/main/App'
import { EventsOff, EventsOn } from '../../wailsjs/runtime/runtime'
import type { permissions, tasks } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

const TASK_FILTER: tasks.TaskFilter = { status: '', taskType: '', engine: '', limit: 100 } as unknown as tasks.TaskFilter
const APPROVAL_FILTER: permissions.ApprovalFilter = { status: '', limit: 50, excludePending: true } as unknown as permissions.ApprovalFilter

type RuntimeBus = {
  EventsOnMultiple?: (eventName: string, callback: (...args: unknown[]) => void, max: number) => () => void
  EventsOff?: (eventName: string, ...additional: string[]) => void
}

function runtimeAvailable(): boolean {
  if (typeof window === 'undefined') return false
  const rt = (window as unknown as { runtime?: RuntimeBus }).runtime
  return Boolean(rt && typeof rt.EventsOnMultiple === 'function')
}

export const useTasksStore = defineStore('tasks', () => {
  const currentProjectId = ref<string | null>(null)
  const taskItems = ref<tasks.Task[]>([])
  const pendingApprovals = ref<permissions.Approval[]>([])
  const approvalHistory = ref<permissions.Approval[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref<string | null>(null)
  const actionError = ref<string | null>(null)
  const cancellingId = ref<string | null>(null)
  const decidingId = ref<string | null>(null)

  const policy = ref<permissions.Policy | null>(null)
  const policyLoading = ref(false)
  const policyLoaded = ref(false)
  const policySaving = ref(false)
  const policyError = ref<string | null>(null)
  const policySaved = ref(false)

  const allowlist = ref<string[]>([])
  const allowlistLoading = ref(false)
  const allowlistLoaded = ref(false)
  const allowlistSaving = ref(false)
  const allowlistError = ref<string | null>(null)

  const agentProjectId = ref<string | null>(null)
  let loadSeq = 0
  let policySeq = 0
  let allowlistSeq = 0
  let subscribed = false
  let offHandlers: Array<() => void> = []

  const runningCount = computed(() => taskItems.value.filter((t) => t.status === 'running').length)
  const pendingCount = computed(() => pendingApprovals.value.length)
  const badgeCount = computed(() => runningCount.value + pendingCount.value)

  async function loadProject(projectId: string | null): Promise<void> {
    const token = ++loadSeq
    const switched = currentProjectId.value !== projectId
    currentProjectId.value = projectId
    if (!projectId) {
      taskItems.value = []
      pendingApprovals.value = []
      approvalHistory.value = []
      loading.value = false
      loaded.value = false
      error.value = null
      return
    }
    if (switched) {
      // Jangan biarkan data proyek sebelumnya tampil/salah badge saat memuat proyek baru.
      taskItems.value = []
      pendingApprovals.value = []
      approvalHistory.value = []
    }
    loading.value = true
    error.value = null
    try {
      const [tasksRes, pendingRes, historyRes] = await Promise.all([
        call(TasksList, projectId, TASK_FILTER),
        call(ApprovalsPendingList, projectId),
        call(ApprovalsHistoryList, projectId, APPROVAL_FILTER),
      ])
      if (token !== loadSeq) return
      taskItems.value = Array.isArray(tasksRes) ? tasksRes : []
      pendingApprovals.value = Array.isArray(pendingRes) ? pendingRes : []
      approvalHistory.value = Array.isArray(historyRes) ? historyRes : []
      loaded.value = true
    } catch (e) {
      if (token !== loadSeq) return
      error.value = toApiError(e).message
      taskItems.value = []
      pendingApprovals.value = []
      approvalHistory.value = []
      loaded.value = false
    } finally {
      if (token === loadSeq) loading.value = false
    }
  }

  async function reload(): Promise<void> {
    if (currentProjectId.value) await loadProject(currentProjectId.value)
  }

  function subscribe(): void {
    if (subscribed || !runtimeAvailable()) return
    const reloadCurrent = () => {
      void reload()
    }
    try {
      offHandlers = [
        EventsOn('task:update', reloadCurrent),
        EventsOn('approval:new', reloadCurrent),
        EventsOn('approval:update', reloadCurrent),
      ].filter((fn): fn is () => void => typeof fn === 'function')
    } catch {
      offHandlers = []
    }
    subscribed = true
  }

  function unsubscribe(): void {
    if (!subscribed && offHandlers.length === 0) return
    for (const off of offHandlers) {
      try {
        off()
      } catch {
        // mengabaikan kegagalan unsubscribe runtime
      }
    }
    if (runtimeAvailable()) {
      try {
        EventsOff('task:update', 'approval:new', 'approval:update')
      } catch {
        // mengabaikan kegagalan runtime
      }
    }
    offHandlers = []
    subscribed = false
  }

  async function cancelTask(taskId: string): Promise<boolean> {
    const projectId = currentProjectId.value
    if (!projectId || cancellingId.value) return false
    cancellingId.value = taskId
    actionError.value = null
    try {
      await call(TaskCancel, projectId, taskId)
      if (currentProjectId.value === projectId) await loadProject(projectId)
      return true
    } catch (e) {
      if (currentProjectId.value === projectId) {
        actionError.value = toApiError(e).message
        await loadProject(projectId)
      }
      return false
    } finally {
      if (cancellingId.value === taskId) cancellingId.value = null
    }
  }

  async function decideApproval(approvalId: string, approve: boolean, note: string): Promise<boolean> {
    const projectId = currentProjectId.value
    if (!projectId || decidingId.value) return false
    decidingId.value = approvalId
    actionError.value = null
    try {
      await call(ApprovalDecide, projectId, approvalId, approve, note)
      if (currentProjectId.value === projectId) await loadProject(projectId)
      return true
    } catch (e) {
      if (currentProjectId.value === projectId) {
        actionError.value = toApiError(e).message
        await loadProject(projectId)
      }
      return false
    } finally {
      if (decidingId.value === approvalId) decidingId.value = null
    }
  }

  // --- Agent policy & terminal allowlist ---
  async function loadPolicy(projectId: string | null): Promise<void> {
    const token = ++policySeq
    policySaved.value = false
    policyError.value = null
    if (!projectId) {
      policy.value = null
      policyLoading.value = false
      policyLoaded.value = false
      return
    }
    agentProjectId.value = projectId
    policyLoading.value = true
    policyLoaded.value = false
    policy.value = null
    try {
      const res = await call(AgentPolicyGet, projectId)
      if (token !== policySeq) return
      policy.value = res
      policyLoaded.value = true
    } catch (e) {
      if (token !== policySeq) return
      policy.value = null
      policyError.value = toApiError(e).message
    } finally {
      if (token === policySeq) policyLoading.value = false
    }
  }

  async function savePolicy(projectId: string, maxAutoLevel: number): Promise<boolean> {
    if (policySaving.value || agentProjectId.value !== projectId) return false
    policySaving.value = true
    policyError.value = null
    policySaved.value = false
    try {
      const res = await call(AgentPolicySet, projectId, { maxAutoLevel } as unknown as permissions.Policy)
      if (agentProjectId.value !== projectId) return false
      policy.value = res
      policyLoaded.value = true
      policySaved.value = true
      return true
    } catch (e) {
      if (agentProjectId.value === projectId) policyError.value = toApiError(e).message
      return false
    } finally {
      policySaving.value = false
    }
  }

  async function loadAllowlist(projectId: string | null): Promise<void> {
    const token = ++allowlistSeq
    allowlistError.value = null
    if (!projectId) {
      allowlist.value = []
      allowlistLoading.value = false
      allowlistLoaded.value = false
      return
    }
    agentProjectId.value = projectId
    allowlistLoading.value = true
    allowlistLoaded.value = false
    allowlist.value = []
    try {
      const res = await call(TerminalAllowlistGet, projectId)
      if (token !== allowlistSeq) return
      allowlist.value = Array.isArray(res) ? res : []
      allowlistLoaded.value = true
    } catch (e) {
      if (token !== allowlistSeq) return
      allowlist.value = []
      allowlistError.value = toApiError(e).message
    } finally {
      if (token === allowlistSeq) allowlistLoading.value = false
    }
  }

  async function saveAllowlist(projectId: string, entries: string[]): Promise<boolean> {
    if (allowlistSaving.value || agentProjectId.value !== projectId) return false
    allowlistSaving.value = true
    allowlistError.value = null
    try {
      const res = await call(TerminalAllowlistSet, projectId, entries)
      if (agentProjectId.value !== projectId) return false
      allowlist.value = Array.isArray(res) ? res : []
      allowlistLoaded.value = true
      return true
    } catch (e) {
      if (agentProjectId.value === projectId) allowlistError.value = toApiError(e).message
      return false
    } finally {
      allowlistSaving.value = false
    }
  }

  function reset(): void {
    unsubscribe()
    loadSeq++
    currentProjectId.value = null
    taskItems.value = []
    pendingApprovals.value = []
    approvalHistory.value = []
    loading.value = false
    loaded.value = false
    error.value = null
    actionError.value = null
    cancellingId.value = null
    decidingId.value = null
    policy.value = null
    policyLoading.value = false
    policyLoaded.value = false
    policySaving.value = false
    policyError.value = null
    policySaved.value = false
    allowlist.value = []
    allowlistLoading.value = false
    allowlistLoaded.value = false
    allowlistSaving.value = false
    allowlistError.value = null
    agentProjectId.value = null
    policySeq++
    allowlistSeq++
  }

  return {
    currentProjectId,
    tasks: taskItems,
    pendingApprovals,
    approvalHistory,
    loading,
    loaded,
    error,
    actionError,
    cancellingId,
    decidingId,
    policy,
    policyLoading,
    policyLoaded,
    policySaving,
    policyError,
    policySaved,
    allowlist,
    allowlistLoading,
    allowlistLoaded,
    allowlistSaving,
    allowlistError,
    agentProjectId,
    runningCount,
    pendingCount,
    badgeCount,
    loadProject,
    reload,
    subscribe,
    unsubscribe,
    cancelTask,
    decideApproval,
    loadPolicy,
    savePolicy,
    loadAllowlist,
    saveAllowlist,
    reset,
  }
})
