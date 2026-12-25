import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import type { debugx } from '../../../wailsjs/go/models'
import CanvasDebugPanel from './CanvasDebugPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

enableAutoUnmount(afterEach)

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
    stackTrace: 'at onclick (about:srcdoc:3:1)',
    metaJson: '{"kind":"runtime"}',
    resolutionStatus: 'open',
    occurrences: 2,
    createdAt: '2026-12-25T00:00:00Z',
    updatedAt: '2026-12-25T00:00:01Z',
    resolvedAt: '',
    ...over,
  } as unknown as debugx.DebugLog
}

function mountPanel(errors: debugx.DebugLog[], over: Partial<Record<string, unknown>> = {}) {
  return mount(CanvasDebugPanel, {
    props: {
      projectId: 'p1',
      errors,
      selectedId: null,
      emptyText: 'Kosong',
      ...over,
    },
  })
}

describe('CanvasDebugPanel', () => {
  beforeEach(() => setActivePinia(createPinia()))
  afterEach(() => setI18nLocale('id'))

  it('menampilkan empty state dan error list/aksi untuk error terbuka', async () => {
    setI18nLocale('id')
    const empty = mountPanel([])
    expect(empty.text()).toContain('Kosong')

    const wrapper = mountPanel([makeLog()])
    const item = wrapper.find('[data-debug-error-id="dbg1"]')
    expect(item.exists()).toBe(true)
    expect(item.text()).toContain('TypeError: boom')
    expect(item.find('[data-debug-occurrence]').text()).toContain('×2')
    expect(item.find('[data-debug-node]').text()).toBe('btn-bad-01')
    expect(item.find('[data-debug-status]').text()).toBe(id.debug.status.open)

    await item.find('[data-action="select-error"]').trigger('click')
    expect(wrapper.emitted('select')![0][0]).toBe('dbg1')

    await item.find('[data-action="resolve-error"]').trigger('click')
    expect(wrapper.emitted('resolve')![0]).toEqual(['dbg1', 'resolved'])
    await item.find('[data-action="ignore-error"]').trigger('click')
    expect(wrapper.emitted('resolve')![1]).toEqual(['dbg1', 'ignored'])
    expect(wrapper.find('[data-action="reopen-error"]').exists()).toBe(false)
  })

  it('menampilkan detail stack & metadata error terpilih serta aksi buka lagi untuk error tertutup', async () => {
    setI18nLocale('en')
    const resolved = makeLog({ resolutionStatus: 'resolved', resolvedAt: '2026-12-25T01:00:00Z' })
    const wrapper = mountPanel([resolved], { selectedId: 'dbg1' })
    expect(wrapper.find('[data-debug-detail]').text()).toContain('at onclick (about:srcdoc:3:1)')
    expect(wrapper.find('[data-debug-meta]').text()).toContain('"kind":"runtime"')
    expect(wrapper.find('[data-debug-detail-field="nodeKey"]').text()).toContain('btn-bad-01')
    expect(wrapper.find('[data-debug-detail-field="occurrences"]').text()).toBe('2')
    expect(wrapper.find('[data-debug-ai-fix]').exists()).toBe(true)
    expect(wrapper.find('[data-action="resolve-error"]').exists()).toBe(false)

    await wrapper.find('[data-action="reopen-error"]').trigger('click')
    expect(wrapper.emitted('resolve')![0]).toEqual(['dbg1', 'open'])
  })

  it('menampilkan loading, error dengan retry, dan actionError', async () => {
    const loading = mountPanel([], { loading: true })
    expect(loading.find('[data-debug-loading]').exists()).toBe(true)
    expect(loading.text()).not.toContain('Kosong')

    const wrapper = mountPanel([], {
      errorMessage: 'Gagal memuat log.',
      actionError: 'Gagal mengubah status.',
    })
    expect(wrapper.find('[data-debug-panel-error]').text()).toContain('Gagal memuat log.')
    expect(wrapper.find('[data-debug-action-error]').text()).toContain('Gagal mengubah status.')
    await wrapper.find('[data-action="retry-debug"]').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('menonaktifkan tombol saat baris sedang diproses', () => {
    const wrapper = mountPanel([makeLog()], { busyId: 'dbg1' })
    expect(wrapper.find('[data-action="resolve-error"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-action="ignore-error"]').attributes('disabled')).toBeDefined()
  })
})
