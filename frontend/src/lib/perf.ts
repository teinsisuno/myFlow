import type { Router } from 'vue-router'

/**
 * Instrumentasi ringan navigasi halaman (PRD §15.1, sesi 19).
 *
 * Pengukuran hanya disimpan saat dev/test atau bila `window.__myflowPerfEnabled`
 * diset true (mis. oleh E2E Playwright), sehingga tidak membebani build rilis.
 * Hasil tersedia di `window.__myflowNavTimings` dan event `myflow:nav-timing`.
 */
export interface NavTiming {
  from: string
  to: string
  durationMs: number
  at: number
}

declare global {
  interface Window {
    __myflowPerfEnabled?: boolean
    __myflowNavTimings?: NavTiming[]
  }
}

const MAX_TIMINGS = 100

function perfWindow(): Window | null {
  return typeof window !== 'undefined' ? window : null
}

function perfEnabled(): boolean {
  const w = perfWindow()
  if (!w) return false
  if (w.__myflowPerfEnabled) return true
  return Boolean(import.meta.env.DEV) || import.meta.env.MODE === 'test'
}

function now(): number {
  return typeof performance !== 'undefined' && typeof performance.now === 'function' ? performance.now() : 0
}

let navStart = 0
let navFrom = ''

export function beginNavigation(from: string): void {
  navStart = now()
  navFrom = from
}

export function endNavigation(to: string): NavTiming | null {
  if (!navStart) return null
  const durationMs = Math.round(Math.max(0, now() - navStart) * 100) / 100
  navStart = 0
  const entry: NavTiming = { from: navFrom, to, durationMs, at: Date.now() }
  if (perfEnabled()) {
    const w = perfWindow()
    if (w) {
      const list = (w.__myflowNavTimings ??= [])
      list.push(entry)
      if (list.length > MAX_TIMINGS) list.shift()
      try {
        w.dispatchEvent(new CustomEvent<NavTiming>('myflow:nav-timing', { detail: entry }))
      } catch {
        // CustomEvent tidak tersedia di lingkungan tertentu — abaikan.
      }
    }
  }
  return entry
}

/** Memasang hook pengukuran durasi navigasi router (guard + resolve route). */
export function installNavigationTiming(router: Router): void {
  router.beforeEach((_to, from) => {
    beginNavigation(from.fullPath)
  })
  router.afterEach((to, _from, failure) => {
    if (!failure) endNavigation(to.fullPath)
  })
}
