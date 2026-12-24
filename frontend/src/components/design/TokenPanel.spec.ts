import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  DesignTokensCreate,
  DesignTokensDelete,
  DesignTokensUpdate,
} from '../../../wailsjs/go/main/App'
import type { design } from '../../../wailsjs/go/models'
import TokenPanel from './TokenPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  DesignTokensCreate: vi.fn(),
  DesignTokensDelete: vi.fn(),
  DesignTokensUpdate: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedCreate = vi.mocked(DesignTokensCreate)
const mockedUpdate = vi.mocked(DesignTokensUpdate)
const mockedDelete = vi.mocked(DesignTokensDelete)

function tok(tokenId: string, over: Partial<Record<string, unknown>> = {}): design.Token {
  return {
    id: tokenId,
    projectId: 'p1',
    category: 'color',
    tokenKey: 'color-primary',
    value: '#3b82f6',
    notes: '',
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as design.Token
}

function mountPanel(tokens: design.Token[], extra: Record<string, unknown> = {}) {
  return mount(TokenPanel, {
    props: { projectId: 'p1', tokens, loading: false, error: null, ...extra },
  })
}

describe('TokenPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedCreate.mockReset().mockResolvedValue(tok('baru'))
    mockedUpdate.mockReset().mockResolvedValue(tok('t1'))
    mockedDelete.mockReset().mockResolvedValue(undefined)
  })

  it('menampilkan token dikelompokkan per kategori dengan nilai inline', async () => {
    const wrapper = mountPanel([
      tok('t1', { category: 'color', tokenKey: 'color-primary', value: '#3b82f6', notes: 'utama' }),
      tok('t2', { category: 'spacing', tokenKey: 'spacing-md', value: '16px' }),
    ])
    await flushPromises()

    expect(wrapper.text()).toContain(id.design.tokens.categories.color)
    expect(wrapper.text()).toContain(id.design.tokens.categories.spacing)
    expect(wrapper.find('[data-token-id="t1"]').text()).toContain('color-primary')
    expect(wrapper.find('[data-token-id="t1"]').text()).toContain('utama')
    expect((wrapper.find('[data-token-value="color-primary"]').element as HTMLInputElement).value).toBe('#3b82f6')
    expect((wrapper.find('[data-token-value="spacing-md"]').element as HTMLInputElement).value).toBe('16px')

    const empty = mountPanel([])
    await flushPromises()
    expect(empty.text()).toContain(id.design.tokens.empty)
  })

  it('edit inline value memanggil DesignTokensUpdate saat Simpan', async () => {
    const wrapper = mountPanel([tok('t1', { notes: 'utama' })])
    await flushPromises()
    const row = wrapper.find('[data-token-id="t1"]')

    expect(row.find('[data-action="save-token"]').attributes('disabled')).toBeDefined()
    await wrapper.find('[data-token-value="color-primary"]').setValue('#10b981')
    expect(row.find('[data-action="save-token"]').attributes('disabled')).toBeUndefined()

    await row.find('[data-action="save-token"]').trigger('click')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 't1', {
      category: 'color',
      tokenKey: 'color-primary',
      value: '#10b981',
      notes: 'utama',
    })
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form tambah memvalidasi key/value lalu memanggil DesignTokensCreate', async () => {
    const wrapper = mountPanel([])
    await flushPromises()
    await wrapper.find('[data-action="add-token"]').trigger('click')

    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain(id.design.tokens.keyRequired)
    expect(wrapper.text()).toContain(id.design.tokens.valueRequired)
    expect(mockedCreate).not.toHaveBeenCalled()

    await wrapper.find('#token-category').setValue('spacing')
    await wrapper.find('#token-key').setValue('  spacing-xl  ')
    await wrapper.find('#token-value').setValue('  32px  ')
    await wrapper.find('#token-notes').setValue('  besar  ')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      category: 'spacing',
      tokenKey: 'spacing-xl',
      value: '32px',
      notes: 'besar',
    })
    expect(wrapper.find('#token-key').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('draf nilai yang belum disimpan bertahan saat daftar dimuat ulang tanpa perubahan nilai server', async () => {
    const wrapper = mountPanel([tok('t1', { value: '#3b82f6', notes: 'utama' })])
    await flushPromises()
    await wrapper.find('[data-token-value="color-primary"]').setValue('#10b981')

    // Reload tak terkait (mis. simpan komponen): nilai server sama → draf dipertahankan.
    await wrapper.setProps({ tokens: [tok('t1', { value: '#3b82f6', notes: 'utama' })] })
    await flushPromises()
    expect((wrapper.find('[data-token-value="color-primary"]').element as HTMLInputElement).value).toBe('#10b981')

    // Server mengubah nilai token (mis. setelah simpan): draf mengikuti nilai server.
    await wrapper.setProps({ tokens: [tok('t1', { value: '#ef4444', notes: 'utama' })] })
    await flushPromises()
    expect((wrapper.find('[data-token-value="color-primary"]').element as HTMLInputElement).value).toBe('#ef4444')
  })

  it('hapus token memerlukan konfirmasi sebelum memanggil DesignTokensDelete', async () => {
    const wrapper = mountPanel([tok('t1', { tokenKey: 'color-primary' })])
    await flushPromises()
    const row = wrapper.find('[data-token-id="t1"]')

    await row.find('[data-action="delete-token"]').trigger('click')
    expect(row.text()).toContain('Hapus token color-primary?')
    expect(mockedDelete).not.toHaveBeenCalled()

    await row.find('[data-action="confirm-delete"]').trigger('click')
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('p1', 't1')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('error update ditampilkan; loading/error muat punya state jujur', async () => {
    mockedUpdate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Nilai token tidak valid untuk kategori color.' }),
    )
    const wrapper = mountPanel([tok('t1')])
    await flushPromises()
    await wrapper.find('[data-token-value="color-primary"]').setValue('merah')
    await wrapper.find('[data-token-id="t1"] [data-action="save-token"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Nilai token tidak valid untuk kategori color.')
    expect(wrapper.emitted('changed')).toBeUndefined()

    const loading = mountPanel([], { loading: true })
    await flushPromises()
    expect(loading.text()).toContain(id.design.loading)

    const failed = mountPanel([], { error: 'database sibuk' })
    await flushPromises()
    expect(failed.text()).toContain(id.design.loadError)
    expect(failed.text()).toContain('database sibuk')
    await failed.findAll('button').find((b) => b.text() === id.common.retry)!.trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
