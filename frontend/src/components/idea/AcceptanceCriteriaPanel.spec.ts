import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  AcceptanceCriteriaCreate,
  AcceptanceCriteriaDelete,
  AcceptanceCriteriaUpdate,
} from '../../../wailsjs/go/main/App'
import type { idea } from '../../../wailsjs/go/models'
import AcceptanceCriteriaPanel from './AcceptanceCriteriaPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  AcceptanceCriteriaCreate: vi.fn(),
  AcceptanceCriteriaUpdate: vi.fn(),
  AcceptanceCriteriaDelete: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedCreate = vi.mocked(AcceptanceCriteriaCreate)
const mockedUpdate = vi.mocked(AcceptanceCriteriaUpdate)
const mockedDelete = vi.mocked(AcceptanceCriteriaDelete)

function ac(cid: string, over: Partial<Record<string, unknown>> = {}): idea.AcceptanceCriterion {
  return {
    id: cid,
    projectId: 'p1',
    requirementId: '',
    storyId: '',
    given: 'pengguna sudah login',
    when: 'membuka halaman pesanan',
    then: 'daftar pesanan tampil',
    status: 'draft',
    source: 'user',
    version: 1,
    createdAt: '2026-12-24T00:00:00Z',
    updatedAt: '2026-12-24T00:00:00Z',
    ...over,
  } as unknown as idea.AcceptanceCriterion
}

function req(reqId: string, title: string): idea.Requirement {
  return {
    id: reqId,
    projectId: 'p1',
    title,
    description: '',
    kind: 'functional',
    status: 'draft',
    source: 'user',
    version: 1,
    createdAt: '',
    updatedAt: '',
  } as unknown as idea.Requirement
}

function story(storyId: string, over: Partial<Record<string, unknown>> = {}): idea.UserStory {
  return {
    id: storyId,
    projectId: 'p1',
    requirementId: '',
    title: 'Login pelanggan',
    asA: 'pelanggan',
    iWant: 'masuk',
    soThat: 'pesanan tersimpan',
    priority: 'medium',
    status: 'draft',
    source: 'user',
    version: 1,
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as idea.UserStory
}

function mountPanel(
  items: idea.AcceptanceCriterion[],
  requirements: idea.Requirement[] = [],
  stories: idea.UserStory[] = [],
  extra: Record<string, unknown> = {},
) {
  return mount(AcceptanceCriteriaPanel, {
    props: { projectId: 'p1', items, requirements, stories, loading: false, error: null, ...extra },
  })
}

describe('AcceptanceCriteriaPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedCreate.mockReset().mockResolvedValue(ac('baru'))
    mockedUpdate.mockReset().mockResolvedValue(ac('a1'))
    mockedDelete.mockReset().mockResolvedValue(undefined)
  })

  it('menampilkan Given/When/Then, badge, dan relasi requirement/story', async () => {
    const wrapper = mountPanel(
      [
        ac('a1', {
          requirementId: 'r1',
          storyId: 's1',
          status: 'approved',
          source: 'ai',
          version: 2,
        }),
      ],
      [req('r1', 'Pengguna dapat login')],
      [story('s1', { title: 'Login pelanggan' })],
    )
    await flushPromises()

    const row = wrapper.find('[data-criterion-id="a1"]')
    expect(row.text()).toContain(id.idea.criteria.givenLabel)
    expect(row.text()).toContain('pengguna sudah login')
    expect(row.text()).toContain(id.idea.criteria.whenLabel)
    expect(row.text()).toContain('membuka halaman pesanan')
    expect(row.text()).toContain(id.idea.criteria.thenLabel)
    expect(row.text()).toContain('daftar pesanan tampil')
    expect(row.find('[data-badge="status"]').text()).toBe(id.idea.status.approved)
    expect(row.find('[data-badge="source"]').text()).toBe(id.idea.source.ai)
    expect(row.text()).toContain('Pengguna dapat login')
    expect(row.text()).toContain('Login pelanggan')
    expect(row.text()).toContain('Versi 2')
  })

  it('Setujui pada draft memanggil AcceptanceCriteriaUpdate dengan relasi dan status approved', async () => {
    const wrapper = mountPanel([ac('a1', { requirementId: 'r1', storyId: 's1' })])
    await flushPromises()

    await wrapper.find('[data-criterion-id="a1"] [data-action="approve"]').trigger('click')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 'a1', {
      requirementId: 'r1',
      storyId: 's1',
      given: 'pengguna sudah login',
      when: 'membuka halaman pesanan',
      then: 'daftar pesanan tampil',
      status: 'approved',
    })
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form tambah mendukung AC berdiri sendiri tanpa relasi', async () => {
    const wrapper = mountPanel([], [req('r1', 'Login')], [story('s1')])
    await flushPromises()
    await wrapper.find('[data-action="add"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.idea.criteria.createTitle)

    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.text()).toContain(id.idea.criteria.required)
    expect(mockedCreate).not.toHaveBeenCalled()

    await dialog.find('#criterion-given').setValue('keranjang berisi barang')
    await dialog.find('#criterion-when').setValue('pengguna menekan checkout')
    await dialog.find('#criterion-then').setValue('pesanan dibuat')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      requirementId: '',
      storyId: '',
      given: 'keranjang berisi barang',
      when: 'pengguna menekan checkout',
      then: 'pesanan dibuat',
      source: 'user',
    })
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form tambah mengirim relasi requirement dan story yang dipilih', async () => {
    const wrapper = mountPanel([], [req('r1', 'Login')], [story('s1')])
    await flushPromises()
    await wrapper.find('[data-action="add"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    await dialog.find('#criterion-requirement').setValue('r1')
    await dialog.find('#criterion-story').setValue('s1')
    await dialog.find('#criterion-given').setValue('g')
    await dialog.find('#criterion-when').setValue('w')
    await dialog.find('#criterion-then').setValue('t')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      requirementId: 'r1',
      storyId: 's1',
      given: 'g',
      when: 'w',
      then: 't',
      source: 'user',
    })
  })

  it('form ubah terisi data AC lalu memanggil AcceptanceCriteriaUpdate dengan status dipertahankan', async () => {
    const wrapper = mountPanel([ac('a1', { status: 'rejected', storyId: 's1' })])
    await flushPromises()
    await wrapper.find('[data-criterion-id="a1"] [data-action="edit"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.idea.criteria.editTitle)
    expect((dialog.find('#criterion-given').element as HTMLTextAreaElement).value).toBe('pengguna sudah login')

    await dialog.find('#criterion-then').setValue('pesanan masuk keranjang')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 'a1', {
      requirementId: '',
      storyId: 's1',
      given: 'pengguna sudah login',
      when: 'membuka halaman pesanan',
      then: 'pesanan masuk keranjang',
      status: 'rejected',
    })
    expect(mockedCreate).not.toHaveBeenCalled()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('Kembalikan ke Draft pada status rejected memanggil Update dengan status draft', async () => {
    const wrapper = mountPanel([ac('a1', { status: 'rejected' })])
    await flushPromises()
    await wrapper.find('[data-criterion-id="a1"] [data-action="restoreDraft"]').trigger('click')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenLastCalledWith('p1', 'a1', expect.objectContaining({ status: 'draft' }))
  })

  it('hapus dengan konfirmasi memanggil AcceptanceCriteriaDelete', async () => {
    const wrapper = mountPanel([ac('a1')])
    await flushPromises()
    const row = wrapper.find('[data-criterion-id="a1"]')

    await row.find('[data-action="delete"]').trigger('click')
    expect(wrapper.text()).toContain(id.idea.criteria.deleteConfirm)
    expect(mockedDelete).not.toHaveBeenCalled()

    await row.find('[data-action="confirm-delete"]').trigger('click')
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('p1', 'a1')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('error aksi ditampilkan, daftar kosong menampilkan empty state, error muat menawarkan Coba lagi', async () => {
    mockedUpdate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Transisi tidak diizinkan.' }),
    )
    const wrapper = mountPanel([ac('a1')])
    await flushPromises()
    await wrapper.find('[data-criterion-id="a1"] [data-action="approve"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Transisi tidak diizinkan.')
    expect(wrapper.emitted('changed')).toBeUndefined()

    const empty = mountPanel([])
    await flushPromises()
    expect(empty.text()).toContain(id.idea.criteria.empty)

    const failed = mountPanel([], [], [], { error: 'gagal memuat' })
    await flushPromises()
    expect(failed.text()).toContain('gagal memuat')
    const retry = failed.findAll('button').find((b) => b.text() === id.common.retry)!
    await retry.trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
