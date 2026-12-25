import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  DebugErrorSave,
  EndpointMockOutcome,
  EndpointTest,
} from '../../../wailsjs/go/main/App'
import type { backend } from '../../../wailsjs/go/models'
import TesterPanel from './TesterPanel.vue'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  DebugErrorSave: vi.fn(),
  EndpointMockOutcome: vi.fn(),
  EndpointTest: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedTest = vi.mocked(EndpointTest)
const mockedMock = vi.mocked(EndpointMockOutcome)
const mockedSaveDebug = vi.mocked(DebugErrorSave)

function makeResult(over: Partial<Record<string, unknown>> = {}): backend.TestResult {
  return {
    status: 201,
    headers: { 'Content-Type': 'application/json' },
    body: '{"id":1}',
    durationMs: 12,
    sizeBytes: 8,
    truncated: false,
    mock: false,
    ...over,
  } as unknown as backend.TestResult
}

function mountPanel(props: Partial<Record<string, unknown>> = {}) {
  return mount(TesterPanel, {
    props: {
      projectId: 'p1',
      nodeKey: 'produk-btn-simpan-01',
      pageId: 'pg1',
      bindingId: 'b1',
      defaultMethod: 'POST',
      defaultRoute: '/api/v1/products',
      ...props,
    },
  })
}

describe('TesterPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.clearAllMocks()
    mockedTest.mockReset()
    mockedMock.mockReset()
    mockedSaveDebug.mockReset()
  })

  it('mengisi method+URL dari endpoint dan menampilkan hasil Test Endpoint terformat', async () => {
    mockedTest.mockResolvedValueOnce(makeResult() as unknown as backend.TestResult)
    const wrapper = mountPanel()
    expect((wrapper.find('#tester-method').element as HTMLSelectElement).value).toBe('POST')
    expect((wrapper.find('#tester-url').element as HTMLInputElement).value).toBe('http://127.0.0.1/api/v1/products')

    await wrapper.find('#tester-body').setValue('{"name":"Produk"}')
    await wrapper.find('[data-action="test-endpoint"]').trigger('click')
    await flushPromises()

    expect(mockedTest).toHaveBeenCalledWith('p1', {
      method: 'POST',
      url: 'http://127.0.0.1/api/v1/products',
      headers: {},
      body: '{"name":"Produk"}',
      bindingId: 'b1',
    })
    expect(wrapper.find('[data-tester-status]').text()).toContain('201')
    expect(wrapper.find('[data-tester-duration]').text()).toContain('12')
    expect(wrapper.find('[data-tester-body]').text()).toContain('"id": 1')
    expect(wrapper.find('[data-mock-badge]').exists()).toBe(false)

    // Simpan hasil ke Debug Log (source api, node_key & page).
    mockedSaveDebug.mockResolvedValueOnce({ id: 'dbg1' } as never)
    await wrapper.find('[data-action="save-tester-error"]').trigger('click')
    await flushPromises()
    expect(mockedSaveDebug).toHaveBeenCalledWith(
      'p1',
      expect.objectContaining({
        pageId: 'pg1',
        nodeKey: 'produk-btn-simpan-01',
        source: 'api',
        severity: 'error',
      }),
    )
    expect(wrapper.find('[data-debug-save-status]').text()).toContain(id.backend.drawer.testerSaveDebugSaved)
  })

  it('menampilkan mock outcome berlabel MOCK tanpa jaringan', async () => {
    mockedMock.mockResolvedValueOnce(
      makeResult({ status: 200, body: '{"id":0}', mock: true, durationMs: 0 }) as unknown as backend.TestResult,
    )
    const wrapper = mountPanel()
    await wrapper.find('[data-action="mock-success"]').trigger('click')
    await flushPromises()
    expect(mockedMock).toHaveBeenCalledWith('b1', 'success')
    expect(wrapper.find('[data-mock-badge]').text()).toContain('MOCK')
    expect(wrapper.find('[data-tester-status]').text()).toContain('200')
    expect(wrapper.find('[data-action="save-tester-error"]').exists()).toBe(false)

    mockedMock.mockResolvedValueOnce(
      makeResult({ status: 422, body: '{"errors":["name wajib"]}', mock: true }) as unknown as backend.TestResult,
    )
    await wrapper.find('[data-action="mock-error"]').trigger('click')
    await flushPromises()
    expect(mockedMock).toHaveBeenLastCalledWith('b1', 'error')
    expect(wrapper.find('[data-tester-body]').text()).toContain('name wajib')

    // Tanpa binding tersimpan: tombol mock nonaktif + catatan jelas.
    const noBinding = mountPanel({ bindingId: '' })
    expect(noBinding.find('[data-action="mock-success"]').attributes('disabled')).toBeDefined()
    expect(noBinding.text()).toContain(id.backend.drawer.testerMockNeedBinding)
  })

  it('menampilkan error tester & header tidak valid, lalu tombol simpan ke Debug Log', async () => {
    const wrapper = mountPanel()
    mockedTest.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-PERM-NETWORK', message: 'Target tidak diizinkan allowlist endpoint tester.' }),
    )
    await wrapper.find('[data-action="test-endpoint"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-tester-error]').text()).toContain('allowlist')
    expect(wrapper.find('[data-tester-result]').exists()).toBe(false)
    expect(wrapper.find('[data-action="save-tester-error"]').exists()).toBe(true)

    // Headers invalid → tidak memanggil binding.
    mockedTest.mockClear()
    await wrapper.find('#tester-headers').setValue('{"X-A": 1}')
    await wrapper.find('[data-action="test-endpoint"]').trigger('click')
    await flushPromises()
    expect(mockedTest).not.toHaveBeenCalled()
    expect(wrapper.find('[data-tester-error]').text()).toContain(id.backend.drawer.testerHeadersInvalid)
  })
})
