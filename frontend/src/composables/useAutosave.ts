import { getCurrentScope, onScopeDispose, ref, type Ref } from 'vue'
import { toApiError } from '../lib/api'

/** Debounce autosave default (PRD §4.3). */
export const AUTOSAVE_DELAY_MS = 800

export type AutosaveStatus = 'idle' | 'saving' | 'saved' | 'error'

export interface AutosaveOptions<T> {
  /** Menyimpan nilai ke backend; error dilempar agar status menjadi `error`. */
  save: (value: T) => Promise<void>
  /** Debounce dalam ms; default 800. */
  delay?: number
}

export interface UseAutosave<T> {
  status: Ref<AutosaveStatus>
  error: Ref<string | null>
  /** Menjadwalkan penyimpanan (debounce). Panggilan beruntun hanya menyimpan nilai terakhir. */
  schedule: (value: T) => void
  /** Menyimpan sekarang juga (dipakai tombol Simpan / saat unmount). */
  flush: () => Promise<void>
  hasPending: () => boolean
  cancel: () => void
}

/**
 * Autosave dengan debounce. Status: idle → saving → saved | error.
 * Saat scope/component di-unmount, perubahan tertunda di-flush otomatis.
 */
export function useAutosave<T>(options: AutosaveOptions<T>): UseAutosave<T> {
  const delay = options.delay ?? AUTOSAVE_DELAY_MS
  const status = ref<AutosaveStatus>('idle')
  const error = ref<string | null>(null)

  let timer: ReturnType<typeof setTimeout> | null = null
  let pending = false
  let latest: T | undefined
  let runToken = 0

  function clearTimer() {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  async function runSave(): Promise<void> {
    if (!pending) return
    const token = ++runToken
    const value = latest as T
    pending = false
    status.value = 'saving'
    error.value = null
    try {
      await options.save(value)
      if (token === runToken) {
        status.value = pending ? 'saving' : 'saved'
      }
    } catch (e) {
      if (token === runToken) {
        // Pertahankan nilai agar flush saat unmount (pindah tab/proyek) mencoba
        // lagi; jangan menimpa nilai lebih baru bila pengguna sudah mengetik lagi.
        if (!pending) {
          latest = value
          pending = true
        }
        status.value = 'error'
        error.value = toApiError(e).message
      }
    }
  }

  function schedule(value: T) {
    latest = value
    pending = true
    clearTimer()
    timer = setTimeout(() => {
      timer = null
      void runSave()
    }, delay)
  }

  async function flush(): Promise<void> {
    clearTimer()
    await runSave()
  }

  function cancel() {
    clearTimer()
    pending = false
    latest = undefined
  }

  function hasPending(): boolean {
    return pending || timer !== null
  }

  if (getCurrentScope()) {
    onScopeDispose(() => {
      if (pending) {
        void flush()
      } else {
        clearTimer()
      }
    })
  }

  return { status, error, schedule, flush, hasPending, cancel }
}
