import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { UiPagesUpdate } from '../../../wailsjs/go/main/App'
import type { uiux } from '../../../wailsjs/go/models'
import UxFlowPanel from './UxFlowPanel.vue'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  UiPagesUpdate: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedUpdate = vi.mocked(UiPagesUpdate)

function makePage(over: Partial<Record<string, unknown>> = {}): uiux.Page {
  return {
    id: 'pg1',
    projectId: 'p1',
    name: 'Daftar Produk',
    route: '/produk',
    description: 'Katalog',
    layoutJson: '{}',
    responsiveRulesJson: '{}',
    uxFlow: [{ from_node: 'produk-btn-beli-01', event: 'click', to_page: '/keranjang' }],
    html: '<main></main>',
    version: 2,
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as uiux.Page
}

describe('UxFlowPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedUpdate.mockReset()
  })

  it('menampilkan transisi tersimpan, menambah/menghapus baris, dan menyimpan alur lewat UiPagesUpdate', async () => {
    const page = makePage()
    const other = makePage({ id: 'pg2', name: 'Keranjang', route: '/keranjang', uxFlow: [] })
    const wrapper = mount(UxFlowPanel, {
      props: { projectId: 'p1', page, pages: [page, other], nodeKeys: ['produk-btn-beli-01'] },
    })

    const fromInputs = wrapper.findAll('input[id^="flow-from-"]')
    expect(fromInputs).toHaveLength(1)
    expect((fromInputs[0].element as HTMLInputElement).value).toBe('produk-btn-beli-01')

    await wrapper.find('[data-action="add-transition"]').trigger('click')
    expect(wrapper.findAll('[data-transition]')).toHaveLength(2)
    await wrapper.find('#flow-from-1').setValue('produk-btn-beli-01')
    await wrapper.find('#flow-event-1').setValue('submit')
    await wrapper.find('#flow-to-1').setValue('/sukses')

    const updated = makePage({
      version: 2,
      uxFlow: [
        { from_node: 'produk-btn-beli-01', event: 'click', to_page: '/keranjang' },
        { from_node: 'produk-btn-beli-01', event: 'submit', to_page: '/sukses' },
      ],
    })
    mockedUpdate.mockResolvedValueOnce(updated)
    await wrapper.find('[data-action="save-flow"]').trigger('click')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 'pg1', {
      name: 'Daftar Produk',
      route: '/produk',
      description: 'Katalog',
      layoutJson: '{}',
      responsiveRulesJson: '{}',
      uxFlow: [
        { from_node: 'produk-btn-beli-01', event: 'click', to_page: '/keranjang' },
        { from_node: 'produk-btn-beli-01', event: 'submit', to_page: '/sukses' },
      ],
    })
    expect(wrapper.emitted('saved')![0][0]).toMatchObject({ id: 'pg1' })
    expect(wrapper.find('[data-flow-status]').exists()).toBe(true)

    await wrapper.findAll('[data-action="remove-transition"]')[0].trigger('click')
    expect(wrapper.findAll('[data-transition]')).toHaveLength(1)
  })

  it('menampilkan error validasi dari backend saat simpan gagal', async () => {
    const page = makePage({ uxFlow: [{ from_node: 'BURUK', event: 'click', to_page: '/x' }] })
    const wrapper = mount(UxFlowPanel, {
      props: { projectId: 'p1', page, pages: [page], nodeKeys: [] },
    })
    mockedUpdate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'from_node harus node_key valid.', details: { field: 'uxFlow' } }),
    )
    await wrapper.find('[data-action="save-flow"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-flow-error]').text()).toContain('from_node harus node_key valid.')
    expect(wrapper.emitted('saved')).toBeUndefined()
  })

  it('respons simpan yang terlambat tidak menimpa baris halaman baru', async () => {
    const pageA = makePage()
    const pageB = makePage({ id: 'pg2', name: 'Keranjang', route: '/keranjang', uxFlow: [] })
    const wrapper = mount(UxFlowPanel, {
      props: { projectId: 'p1', page: pageA, pages: [pageA, pageB], nodeKeys: [] },
    })
    let resolveUpdate: (v: uiux.Page) => void = () => {}
    const pending = new Promise<uiux.Page>((resolve) => {
      resolveUpdate = resolve
    })
    mockedUpdate.mockReturnValueOnce(pending)
    await wrapper.find('[data-action="save-flow"]').trigger('click')
    await wrapper.setProps({ page: pageB })
    expect(wrapper.findAll('[data-transition]')).toHaveLength(0)

    resolveUpdate(pageA)
    await flushPromises()
    expect(wrapper.findAll('[data-transition]')).toHaveLength(0)
    expect(wrapper.find('[data-flow-status]').exists()).toBe(false)
    expect(wrapper.emitted('saved')).toHaveLength(1)
    expect((wrapper.emitted('saved')![0][0] as uiux.Page).id).toBe('pg1')
  })

  it('mereset baris saat halaman aktif berganti', async () => {
    const page = makePage()
    const other = makePage({
      id: 'pg2',
      name: 'Keranjang',
      route: '/keranjang',
      uxFlow: [{ from_node: 'keranjang-btn-01', event: 'load', to_page: '/produk' }],
    })
    const wrapper = mount(UxFlowPanel, {
      props: { projectId: 'p1', page, pages: [page, other], nodeKeys: [] },
    })
    await wrapper.setProps({ page: other })
    expect((wrapper.find('#flow-from-0').element as HTMLInputElement).value).toBe('keranjang-btn-01')
    expect((wrapper.find('#flow-to-0').element as HTMLInputElement).value).toBe('/produk')
  })
})
