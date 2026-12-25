import { expect, test } from '@playwright/test'
import { installWailsMock } from './wails-mock'

/**
 * Performance gate (PRD §15.1, AC-015, sesi 19):
 * - navigasi halaman internal <= 300 ms (klik link sidebar → konten halaman tampil)
 * - klik INSPECT node kanvas <= 100 ms (klik di iframe → Inspector menampilkan node)
 *
 * Diukur di dalam halaman (performance.now) agar overhead protokol Playwright
 * tidak ikut terhitung; data mock membuat hasil deterministik.
 */
test('performance: navigasi internal <= 300 ms & klik INSPECT <= 100 ms', async ({ page }) => {
  await installWailsMock(page, {
    projects: [{ id: 'p1', name: 'Proyek Perf' }],
    settings: { 'ui.last_project_id': 'p1' },
  })
  await page.addInitScript(() => {
    ;(window as unknown as { __myflowPerfEnabled: boolean }).__myflowPerfEnabled = true
  })
  await page.goto('/#/dashboard')
  await expect(page.locator('header h1')).toHaveText('Dashboard')

  // --- 1. Navigasi halaman internal ---
  const navTargets: Array<{ hash: string; heading: string }> = [
    { hash: '#/idea', heading: 'The Idea' },
    { hash: '#/architecture', heading: 'Diskusi Arsitektur' },
    { hash: '#/design-system', heading: 'Design System' },
    { hash: '#/ui-ux', heading: 'Desain UI/UX' },
    { hash: '#/backend-wiring', heading: 'Integrasi Backend' },
    { hash: '#/dashboard', heading: 'Dashboard' },
  ]
  const navResults: Array<{ to: string; renderMs: number; routerMs: number }> = []
  for (const target of navTargets) {
    await page.evaluate(() => {
      ;(window as unknown as { __myflowNavTimings?: unknown[] }).__myflowNavTimings = []
    })
    await page.evaluate((hash) => {
      const w = window as unknown as { __navStart?: number }
      w.__navStart = performance.now()
      const link = document.querySelector<HTMLAnchorElement>(`a[href="${hash}"]`)
      if (!link) throw new Error(`link sidebar tidak ditemukan: ${hash}`)
      link.click()
    }, target.hash)
    await page.waitForFunction(
      (heading) => document.querySelector('header h1')?.textContent?.trim() === heading,
      target.heading,
      { polling: 'raf' },
    )
    const measured = await page.evaluate(() => {
      const w = window as unknown as {
        __navStart?: number
        __myflowNavTimings?: Array<{ to: string; durationMs: number }>
      }
      return {
        renderMs: performance.now() - (w.__navStart ?? performance.now()),
        routerMs: w.__myflowNavTimings?.[w.__myflowNavTimings.length - 1]?.durationMs ?? 0,
        routerCount: w.__myflowNavTimings?.length ?? 0,
      }
    })
    expect(measured.routerCount).toBeGreaterThan(0)
    navResults.push({ to: target.heading, renderMs: measured.renderMs, routerMs: measured.routerMs })
  }
  for (const r of navResults) {
    console.log(`[perf] navigasi ${r.to}: render=${r.renderMs.toFixed(1)} ms router=${r.routerMs.toFixed(1)} ms`)
    expect(r.renderMs, `navigasi render ${r.to} melebihi 300 ms`).toBeLessThanOrEqual(300)
    expect(r.routerMs, `navigasi router ${r.to} melebihi 300 ms`).toBeLessThanOrEqual(300)
  }

  // --- 2. INSPECT klik node kanvas ---
  await page.evaluate(() => {
    document.querySelector<HTMLAnchorElement>('a[href="#/ui-ux"]')?.click()
  })
  await expect(page.locator('header h1')).toHaveText('Desain UI/UX')
  await page.locator('[data-action="new-page"]').click()
  await page.locator('#page-name').fill('Halaman Perf')
  await page.locator('#page-route').fill('/perf')
  await page.locator('[data-action="submit-page"]').click()
  await expect(page.locator('[data-page-id]')).toHaveCount(1)

  const html = `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><title>Halaman Perf</title></head>
<body>
  <main data-myflow-id="perf-main-01">
    <button id="node-a" data-myflow-id="perf-btn-a-01">Tombol A</button>
    <button id="node-b" data-myflow-id="perf-btn-b-01">Tombol B</button>
    <button id="node-c" data-myflow-id="perf-btn-c-01">Tombol C</button>
  </main>
</body></html>`
  await page.locator('#ui-html-editor').fill(html)
  await page.locator('[data-action="apply-html"]').click()
  await expect(page.locator('[data-save-status]')).toContainText('versi 2')

  await page.locator('[data-mode="inspect"]').click()
  await expect(page.locator('[data-mode="inspect"]')).toHaveAttribute('aria-pressed', 'true')

  const frame = page.frameLocator('iframe[data-sandbox-frame]')
  await expect(frame.locator('#node-a')).toBeVisible()

  const nodes: Array<{ selector: string; key: string }> = [
    { selector: '#node-a', key: 'perf-btn-a-01' },
    { selector: '#node-b', key: 'perf-btn-b-01' },
    { selector: '#node-c', key: 'perf-btn-c-01' },
    { selector: '#node-a', key: 'perf-btn-a-01' },
    { selector: '#node-b', key: 'perf-btn-b-01' },
  ]
  const inspectResults: number[] = []
  for (const node of nodes) {
    await page.evaluate(() => {
      ;(window as unknown as { __inspectStart?: number }).__inspectStart = performance.now()
    })
    await frame.locator(node.selector).evaluate((el) => (el as HTMLElement).click())
    await page.waitForFunction(
      (expected) => {
        const field = document.querySelector('[data-panel-content="inspect"] [data-inspector-field="nodeKey"]')
        return Boolean(field && field.textContent?.includes(expected))
      },
      node.key,
      { polling: 'raf' },
    )
    const ms = await page.evaluate(() => {
      const w = window as unknown as { __inspectStart?: number }
      return performance.now() - (w.__inspectStart ?? performance.now())
    })
    inspectResults.push(ms)
  }
  const sorted = [...inspectResults].sort((a, b) => a - b)
  const median = sorted[Math.floor(sorted.length / 2)]
  console.log(
    `[perf] INSPECT klik: ${inspectResults.map((v) => v.toFixed(1)).join(', ')} ms (median=${median.toFixed(1)} ms)`,
  )
  expect(median, 'median klik INSPECT melebihi 100 ms').toBeLessThanOrEqual(100)
  for (const ms of inspectResults) {
    expect(ms, 'klik INSPECT melebihi 100 ms').toBeLessThanOrEqual(100)
  }
})
