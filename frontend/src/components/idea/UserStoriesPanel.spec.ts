import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { UserStoriesCreate, UserStoriesDelete, UserStoriesUpdate } from '../../../wailsjs/go/main/App'
import type { idea } from '../../../wailsjs/go/models'
import UserStoriesPanel from './UserStoriesPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  UserStoriesCreate: vi.fn(),
  UserStoriesUpdate: vi.fn(),
  UserStoriesDelete: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedCreate = vi.mocked(UserStoriesCreate)
const mockedUpdate = vi.mocked(UserStoriesUpdate)
const mockedDelete = vi.mocked(UserStoriesDelete)

function story(storyId: string, over: Partial<Record<string, unknown>> = {}): idea.UserStory {
  return {
    id: storyId,
    projectId: 'p1',
    requirementId: '',
    title: '',
    asA: 'pelanggan',
    iWant: 'masuk',
    soThat: 'pesanan tersimpan',
    priority: 'medium',
    status: 'draft',
    source: 'user',
    version: 1,
    createdAt: '2026-12-24T00:00:00Z',
    updatedAt: '2026-12-24T00:00:00Z',
    ...over,
  } as unknown as idea.UserStory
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

function mountPanel(
  items: idea.UserStory[],
  requirements: idea.Requirement[] = [],
  extra: Record<string, unknown> = {},
) {
  return mount(UserStoriesPanel, {
    props: { projectId: 'p1', items, requirements, loading: false, error: null, ...extra },
  })
}

describe('UserStoriesPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedCreate.mockReset().mockResolvedValue(story('baru'))
    mockedUpdate.mockReset().mockResolvedValue(story('s1'))
    mockedDelete.mockReset().mockResolvedValue(undefined)
  })

  it('menampilkan user story dengan format kalimat, badge, dan requirement terkait', async () => {
    const wrapper = mountPanel(
      [
        story('s1', {
          title: 'Login pelanggan',
          requirementId: 'r1',
          priority: 'high',
          status: 'approved',
          source: 'ai',
          version: 2,
        }),
      ],
      [req('r1', 'Pengguna dapat login')],
    )
    await flushPromises()

    const row = wrapper.find('[data-story-id="s1"]')
    expect(row.text()).toContain('Login pelanggan')
    expect(row.text()).toContain('Sebagai pelanggan, saya ingin masuk, sehingga pesanan tersimpan.')
    expect(row.find('[data-badge="status"]').text()).toBe(id.idea.status.approved)
    expect(row.find('[data-badge="source"]').text()).toBe(id.idea.source.ai)
    expect(row.find('[data-badge="priority"]').text()).toBe(id.idea.priority.high)
    expect(row.text()).toContain('Pengguna dapat login')
    expect(row.text()).toContain('Versi 2')
  })

  it('Setujui pada draft memanggil UserStoriesUpdate dengan data lengkap dan status approved', async () => {
    const wrapper = mountPanel([
      story('s1', { requirementId: 'r1', title: 'Login', priority: 'high' }),
    ])
    await flushPromises()

    await wrapper.find('[data-story-id="s1"] [data-action="approve"]').trigger('click')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 's1', {
      requirementId: 'r1',
      title: 'Login',
      asA: 'pelanggan',
      iWant: 'masuk',
      soThat: 'pesanan tersimpan',
      priority: 'high',
      status: 'approved',
    })
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('Tolak dan Kembalikan ke Draft memakai transisi yang benar', async () => {
    const wrapper = mountPanel([
      story('s1'),
      story('s2', { status: 'rejected' }),
      story('s3', { status: 'approved' }),
    ])
    await flushPromises()

    await wrapper.find('[data-story-id="s1"] [data-action="reject"]').trigger('click')
    await flushPromises()
    expect(mockedUpdate).toHaveBeenLastCalledWith('p1', 's1', expect.objectContaining({ status: 'rejected' }))

    await wrapper.find('[data-story-id="s2"] [data-action="restoreDraft"]').trigger('click')
    await flushPromises()
    expect(mockedUpdate).toHaveBeenLastCalledWith('p1', 's2', expect.objectContaining({ status: 'draft' }))

    await wrapper.find('[data-story-id="s3"] [data-action="supersede"]').trigger('click')
    await flushPromises()
    expect(mockedUpdate).toHaveBeenLastCalledWith('p1', 's3', expect.objectContaining({ status: 'superseded' }))
  })

  it('form tambah memvalidasi field wajib lalu memanggil UserStoriesCreate dengan relasi', async () => {
    const wrapper = mountPanel([], [req('r1', 'Login')])
    await flushPromises()
    await wrapper.find('[data-action="add"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.idea.stories.createTitle)

    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.text()).toContain(id.idea.stories.required)
    expect(mockedCreate).not.toHaveBeenCalled()

    await dialog.find('#story-requirement').setValue('r1')
    await dialog.find('#story-title').setValue('Login pelanggan')
    await dialog.find('#story-as-a').setValue('pelanggan')
    await dialog.find('#story-i-want').setValue('masuk dengan email')
    await dialog.find('#story-so-that').setValue('pesanan tersimpan')
    await dialog.find('#story-priority').setValue('high')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      requirementId: 'r1',
      title: 'Login pelanggan',
      asA: 'pelanggan',
      iWant: 'masuk dengan email',
      soThat: 'pesanan tersimpan',
      priority: 'high',
      source: 'user',
    })
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form ubah terisi data story lalu memanggil UserStoriesUpdate dengan status dipertahankan', async () => {
    const wrapper = mountPanel([story('s1', { title: 'Login', status: 'rejected', priority: 'low' })])
    await flushPromises()
    await wrapper.find('[data-story-id="s1"] [data-action="edit"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.idea.stories.editTitle)
    expect((dialog.find('#story-title').element as HTMLInputElement).value).toBe('Login')
    expect((dialog.find('#story-i-want').element as HTMLInputElement).value).toBe('masuk')

    await dialog.find('#story-i-want').setValue('masuk cepat')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 's1', {
      requirementId: '',
      title: 'Login',
      asA: 'pelanggan',
      iWant: 'masuk cepat',
      soThat: 'pesanan tersimpan',
      priority: 'low',
      status: 'rejected',
    })
    expect(mockedCreate).not.toHaveBeenCalled()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('hapus dengan konfirmasi memanggil UserStoriesDelete', async () => {
    const wrapper = mountPanel([story('s1')])
    await flushPromises()
    const row = wrapper.find('[data-story-id="s1"]')

    await row.find('[data-action="delete"]').trigger('click')
    expect(wrapper.text()).toContain(id.idea.stories.deleteConfirm)
    expect(mockedDelete).not.toHaveBeenCalled()

    await row.find('[data-action="confirm-delete"]').trigger('click')
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('p1', 's1')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('error aksi ditampilkan, daftar kosong menampilkan empty state, error muat menawarkan Coba lagi', async () => {
    mockedUpdate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Transisi ditolak.' }),
    )
    const wrapper = mountPanel([story('s1')])
    await flushPromises()
    await wrapper.find('[data-story-id="s1"] [data-action="approve"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Transisi ditolak.')
    expect(wrapper.emitted('changed')).toBeUndefined()

    const empty = mountPanel([])
    await flushPromises()
    expect(empty.text()).toContain(id.idea.stories.empty)

    const failed = mountPanel([], [], { error: 'gagal memuat' })
    await flushPromises()
    expect(failed.text()).toContain('gagal memuat')
    const retry = failed.findAll('button').find((b) => b.text() === id.common.retry)!
    await retry.trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
