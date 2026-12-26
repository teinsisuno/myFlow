import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  ConvertCancel,
  ConvertGet,
  ConvertPointersList,
  ConvertRetryStep,
  ConvertStart,
  ConvertStartAnalysis,
} from '../../wailsjs/go/main/App'
import { EventsOff, EventsOn } from '../../wailsjs/runtime/runtime'
import type { convert } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

const NOT_FOUND_CODE = 'MF-DB-404'
const CONVERT_EVENT = 'convert:progress'

type RuntimeBus = {
  EventsOn?: (eventName: string, callback: (...args: unknown[]) => void) => void
  EventsOff?: (eventName: string, ...additional: string[]) => void
}

function runtimeAvailable(): boolean {
  if (typeof window === 'undefined') return false
  const rt = (window as unknown as { runtime?: RuntimeBus }).runtime
  return Boolean(rt && typeof rt.EventsOn === 'function')
}

export const useConvertStore = defineStore('convert', () => {
  const projectId = ref<string | null>(null)
  const current = ref<convert.Conversion | null>(null)
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref<string | null>(null)
  const actionError = ref<string | null>(null)
  const starting = ref(false)
  const busyAction = ref<string | null>(null)
  const pointers = ref<Record<string, convert.Pointer[]>>({})
  const pointersLoading = ref<Record<string, boolean>>({})

  let loadSeq = 0
  let subscribed = false

  const steps = computed(() => current.value?.steps ?? [])
  const running = computed(
    () => current.value?.status === 'preparing' || current.value?.status === 'analyzing',
  )

  async function fetchQuiet(): Promise<void> {
    if (!projectId.value) return
    try {
      const conv = await call(ConvertGet, projectId.value)
      current.value = conv
    } catch (e) {
      if (toApiError(e).code === NOT_FOUND_CODE) {
        current.value = null
      }
    }
  }

  async function load(id: string | null): Promise<void> {
    const token = ++loadSeq
    projectId.value = id
    actionError.value = null
    pointers.value = {}
    pointersLoading.value = {}
    if (!id) {
      current.value = null
      loading.value = false
      loaded.value = true
      error.value = null
      return
    }
    loading.value = true
    error.value = null
    try {
      const conv = await call(ConvertGet, id)
      if (token !== loadSeq) return
      current.value = conv
    } catch (e) {
      if (token !== loadSeq) return
      const ae = toApiError(e)
      current.value = null
      if (ae.code !== NOT_FOUND_CODE) error.value = ae.message
    } finally {
      if (token === loadSeq) {
        loading.value = false
        loaded.value = true
      }
    }
  }

  async function start(input: convert.StartInput): Promise<convert.StartResult> {
    starting.value = true
    actionError.value = null
    try {
      const res = await call(ConvertStart, input)
      projectId.value = res.project.id
      current.value = res.conversion
      loaded.value = true
      pointers.value = {}
      return res
    } catch (e) {
      const ae = toApiError(e)
      actionError.value = ae.message
      throw ae
    } finally {
      starting.value = false
    }
  }

  async function runAction(name: string, fn: (id: string) => Promise<convert.Conversion>): Promise<void> {
    if (!projectId.value) return
    busyAction.value = name
    actionError.value = null
    try {
      current.value = await fn(projectId.value)
    } catch (e) {
      actionError.value = toApiError(e).message
    } finally {
      busyAction.value = null
    }
  }

  function startAnalysis(): Promise<void> {
    return runAction('startAnalysis', (id) => call(ConvertStartAnalysis, id))
  }

  function retryStep(step: string): Promise<void> {
    return runAction('retry:' + step, (id) => call(ConvertRetryStep, id, step))
  }

  function cancel(): Promise<void> {
    return runAction('cancel', (id) => call(ConvertCancel, id))
  }

  async function loadPointers(module: string): Promise<void> {
    if (!projectId.value) return
    pointersLoading.value = { ...pointersLoading.value, [module]: true }
    try {
      const list = await call(ConvertPointersList, projectId.value, module)
      pointers.value = { ...pointers.value, [module]: Array.isArray(list) ? list : [] }
    } catch (e) {
      actionError.value = toApiError(e).message
    } finally {
      pointersLoading.value = { ...pointersLoading.value, [module]: false }
    }
  }

  function onProgress(payload: unknown): void {
    const ev = payload as { projectId?: string } | undefined
    if (!ev || ev.projectId !== projectId.value) return
    void fetchQuiet()
  }

  function subscribe(): void {
    if (subscribed || !runtimeAvailable()) return
    EventsOn(CONVERT_EVENT, onProgress)
    subscribed = true
  }

  function unsubscribe(): void {
    if (!subscribed) return
    try {
      EventsOff(CONVERT_EVENT)
    } catch {
      // runtime test tanpa event bus: abaikan.
    }
    subscribed = false
  }

  return {
    projectId,
    current,
    loading,
    loaded,
    error,
    actionError,
    starting,
    busyAction,
    pointers,
    pointersLoading,
    steps,
    running,
    load,
    fetchQuiet,
    start,
    startAnalysis,
    retryStep,
    cancel,
    loadPointers,
    subscribe,
    unsubscribe,
  }
})
