import { beforeEach, describe, expect, it } from 'vitest'
import { beginNavigation, endNavigation, installNavigationTiming } from './perf'

describe('perf instrumentation', () => {
  beforeEach(() => {
    window.__myflowNavTimings = []
    window.__myflowPerfEnabled = true
  })

  it('mencatat durasi navigasi di window.__myflowNavTimings', () => {
    beginNavigation('/dashboard')
    const entry = endNavigation('/idea')
    expect(entry).not.toBeNull()
    expect(entry?.from).toBe('/dashboard')
    expect(entry?.to).toBe('/idea')
    expect(entry?.durationMs).toBeGreaterThanOrEqual(0)
    expect(window.__myflowNavTimings?.length).toBe(1)
    expect(window.__myflowNavTimings?.[0].to).toBe('/idea')
  })

  it('endNavigation tanpa begin mengembalikan null', () => {
    expect(endNavigation('/tanpa-begin')).toBeNull()
  })

  it('membatasi riwayat timings menjadi 100 entri terakhir', () => {
    for (let i = 0; i < 130; i++) {
      beginNavigation('/a')
      endNavigation(`/b-${i}`)
    }
    expect(window.__myflowNavTimings?.length).toBe(100)
    expect(window.__myflowNavTimings?.[99].to).toBe('/b-129')
    expect(window.__myflowNavTimings?.[0].to).toBe('/b-30')
  })

  it('installNavigationTiming memasang hook beforeEach/afterEach', async () => {
    const before: Array<(...args: unknown[]) => unknown> = []
    const after: Array<(...args: unknown[]) => unknown> = []
    const fakeRouter = {
      beforeEach: (fn: (...args: unknown[]) => unknown) => before.push(fn),
      afterEach: (fn: (...args: unknown[]) => unknown) => after.push(fn),
    }
    installNavigationTiming(fakeRouter as never)
    expect(before.length).toBe(1)
    expect(after.length).toBe(1)
    before[0]({ fullPath: '/idea' }, { fullPath: '/dashboard' })
    after[0]({ fullPath: '/idea' }, { fullPath: '/dashboard' }, undefined)
    expect(window.__myflowNavTimings?.length).toBe(1)
    expect(window.__myflowNavTimings?.[0]).toMatchObject({ from: '/dashboard', to: '/idea' })
    // Kegagalan navigasi tidak dicatat.
    before[0]({ fullPath: '/x' }, { fullPath: '/idea' })
    after[0]({ fullPath: '/x' }, { fullPath: '/idea' }, new Error('aborted'))
    expect(window.__myflowNavTimings?.length).toBe(1)
  })
})
