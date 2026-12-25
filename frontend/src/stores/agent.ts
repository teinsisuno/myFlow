import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { AgentEnginesList, AgentTaskStart, TaskGet } from '../../wailsjs/go/main/App'
import { EventsOff, EventsOn } from '../../wailsjs/runtime/runtime'
import type { agent, tasks } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

type RuntimeBus = {
  EventsOnMultiple?: (eventName: string, callback: (...args: unknown[]) => void, max: number) => () => void
}

function runtimeAvailable(): boolean {
  if (typeof window === 'undefined') return false
  const rt = (window as unknown as { runtime?: RuntimeBus }).runtime
  return Boolean(rt && typeof rt.EventsOnMultiple === 'function')
}

export const useAgentStore = defineStore('agent', () => {
  const projectId = ref<string | null>(null)
  const engines = ref<agent.Capabilities[]>([])
  const enginesLoading = ref(false)
  const enginesLoaded = ref(false)
  const enginesError = ref<string | null>(null)

  const selectedTaskId = ref<string | null>(null)
  const detail = ref<tasks.TaskDetail | null>(null)
  const detailLoading = ref(false)
  const detailError = ref<string | null>(null)
  const starting = ref(false)
  const actionError = ref<string | null>(null)

  let enginesSeq = 0
  let detailSeq = 0
  let refreshTimer: ReturnType<typeof setTimeout> | null = null
  let subscribed = false
  let offTaskUpdate: (() => void) | null = null

  const selectedTask = computed(() => detail.value?.task ?? null)
  const isActive = computed(() => {
    const st = selectedTask.value?.status
    return st === 'queued' || st === 'running' || st === 'waiting_approval'
  })

  async function loadEngines(force = false): Promise<void> {
    if (enginesLoading.value || (enginesLoaded.value && !force)) return
    const seq = ++enginesSeq
    enginesLoading.value = true
    enginesError.value = null
    try {
      const list = await call(AgentEnginesList)
      if (seq !== enginesSeq) return
      engines.value = Array.isArray(list) ? list : []
      enginesLoaded.value = true
    } catch (e) {
      if (seq !== enginesSeq) return
      engines.value = []
      enginesError.value = toApiError(e).message
    } finally {
      if (seq === enginesSeq) enginesLoading.value = false
    }
  }

  async function loadDetail(pid: string, taskId: string): Promise<void> {
    const seq = ++detailSeq
    detailLoading.value = true
    detailError.value = null
    try {
      const res = await call(TaskGet, pid, taskId)
      if (seq !== detailSeq || projectId.value !== pid || selectedTaskId.value !== taskId) return
      detail.value = res
    } catch (e) {
      if (seq !== detailSeq || projectId.value !== pid) return
      detail.value = null
      detailError.value = toApiError(e).message
    } finally {
      if (seq === detailSeq) detailLoading.value = false
    }
  }

  async function load(pid: string | null): Promise<void> {
    if (pid !== projectId.value) {
      detailSeq++
      projectId.value = pid
      selectedTaskId.value = null
      detail.value = null
      detailError.value = null
      detailLoading.value = false
      starting.value = false
      actionError.value = null
    }
    if (!pid) return
    await loadEngines()
  }

  async function selectTask(pid: string, taskId: string): Promise<void> {
    if (!pid || !taskId) return
    projectId.value = pid
    selectedTaskId.value = taskId
    actionError.value = null
    await loadDetail(pid, taskId)
  }

  async function refreshDetail(): Promise<void> {
    const pid = projectId.value
    const taskId = selectedTaskId.value
    if (!pid || !taskId) return
    await loadDetail(pid, taskId)
  }

  function scheduleRefresh(): void {
    if (refreshTimer) return
    refreshTimer = setTimeout(() => {
      refreshTimer = null
      void refreshDetail()
    }, 60)
  }

  function onTaskUpdate(data: unknown): void {
    const payload = (data ?? {}) as { projectId?: string; taskId?: string }
    if (!projectId.value || payload.projectId !== projectId.value) return
    if (selectedTaskId.value && payload.taskId && payload.taskId !== selectedTaskId.value) return
    if (!selectedTaskId.value) return
    scheduleRefresh()
  }

  function subscribe(): void {
    if (subscribed || !runtimeAvailable()) return
    try {
      const off = EventsOn('task:update', onTaskUpdate)
      offTaskUpdate = typeof off === 'function' ? off : null
    } catch {
      offTaskUpdate = null
    }
    subscribed = true
  }

  function unsubscribe(): void {
    if (refreshTimer) {
      clearTimeout(refreshTimer)
      refreshTimer = null
    }
    if (offTaskUpdate) {
      try {
        offTaskUpdate()
      } catch {
        // abaikan kegagalan unsubscribe runtime
      }
      offTaskUpdate = null
      subscribed = false
      return
    }
    if (subscribed && runtimeAvailable()) {
      try {
        EventsOff('task:update')
      } catch {
        // abaikan kegagalan runtime
      }
    }
    subscribed = false
  }

  async function startTask(pid: string, input: agent.AgentTaskInput): Promise<tasks.Task | null> {
    if (!pid || starting.value) return null
    starting.value = true
    actionError.value = null
    try {
      const task = await call(AgentTaskStart, pid, input)
      if (projectId.value !== pid) return task
      if (task && task.id) {
        selectedTaskId.value = task.id
        await loadDetail(pid, task.id)
      }
      return task
    } catch (e) {
      if (projectId.value === pid || projectId.value === null) actionError.value = toApiError(e).message
      return null
    } finally {
      starting.value = false
    }
  }

  function reset(): void {
    unsubscribe()
    enginesSeq++
    detailSeq++
    projectId.value = null
    engines.value = []
    enginesLoading.value = false
    enginesLoaded.value = false
    enginesError.value = null
    selectedTaskId.value = null
    detail.value = null
    detailLoading.value = false
    detailError.value = null
    starting.value = false
    actionError.value = null
  }

  return {
    projectId,
    engines,
    enginesLoading,
    enginesLoaded,
    enginesError,
    selectedTaskId,
    detail,
    detailLoading,
    detailError,
    starting,
    actionError,
    selectedTask,
    isActive,
    loadEngines,
    load,
    selectTask,
    refreshDetail,
    subscribe,
    unsubscribe,
    startTask,
    reset,
  }
})
