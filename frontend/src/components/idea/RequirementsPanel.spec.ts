import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  RequirementsCreate,
  RequirementsDelete,
  RequirementsSetStatus,
  RequirementsUpdate,
} from '../../../wailsjs/go/main/App'
import type { idea } from '../../../wailsjs/go/models'
import RequirementsPanel from './RequirementsPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  RequirementsCreate: vi.fn(),
  RequirementsUpdate: vi.fn(),
  RequirementsSetStatus: vi.fn(),
  RequirementsDelete: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedCreate = vi.mocked(RequirementsCreate)
const mockedUpdate = vi.mocked(RequirementsUpdate)
const mockedSetStatus = vi.mocked(RequirementsSetStatus)
const mockedDelete = vi.mocked(RequirementsDelete)

function req(reqId: string, over: Partial<Record<string, unknown>> = {}): idea.Requirement {
  return {
    id: reqId,
    projectId: 'p1',
    title: `Requirement ${reqId}`,
    description: '',
    kind: 'functional',
    status: 'draft',
    source: 'user',
    version: 1,
    createdAt: '2026-12-24T00:00:00Z',
    updatedAt: '2026-12-24T00:00:00Z',
    ...over,
  } as unknown as idea.Requirement
}

function mountPanel(items: idea.Requirement[], extra: Record<string, unknown> = {}) {
  return mount(RequirementsPanel, {
    props: { projectId: 'p1', items, loading: false, error: null, ...extra },
  })
}

describe('RequirementsPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedCreate.mockReset().mockResolvedValue(req('baru'))
    mockedUpdate.mockReset().mockResolvedValue(req('r1'))
    mockedSetStatus.mockReset().mockResolvedValue(req('r1'))
    mockedDelete.mockReset().mockResolvedValue(undefined)
  })

  it('menampilkan daftar requirement dengan badge status, sumber, jenis, dan versi', async () => {
    const wrapper = mountPanel([
      req('r1', { title: 'Login', description: 'Deskripsi R1', status: 'draft', source: 'user' }),
      req('r2', { title: 'Data aman', kind: 'constraint', status: 'approved', source: 'ai', version: 2 }),
    ])
    await flushPromises()

    const row1 = wrapper.find('[data-requirement-id="r1"]')
    expect(row1.text()).toContain('Login')
    expect(row1.text()).toContain('Deskripsi R1')
    expect(row1.find('[data-badge="status"]').text()).toBe(id.idea.status.draft)
    expect(row1.find('[data-badge="source"]').text()).toBe(id.idea.source.user)
    expect(row1.text()).toContain(id.idea.kind.functional)
    expect(row1.text()).toContain('Versi 1')

    const row2 = wrapper.find('[data-requirement-id="r2"]')
    expect(row2.find('[data-badge="status"]').text()).toBe(id.idea.status.approved)
    expect(row2.find('[data-badge="source"]').text()).toBe(id.idea.source.ai)
    expect(row2.text()).toContain(id.idea.kind.constraint)
    expect(row2.text()).toContain('Versi 2')
  })

  it('tombol Setujui dan Tolak memanggil RequirementsSetStatus lalu emit changed', async () => {
    const wrapper = mountPanel([req('r1')])
    await flushPromises()
    const row = wrapper.find('[data-requirement-id="r1"]')

    await row.find('[data-action="approve"]').trigger('click')
    await flushPromises()
    expect(mockedSetStatus).toHaveBeenLastCalledWith('p1', 'r1', 'approved')
    expect(wrapper.emitted('changed')).toHaveLength(1)

    await row.find('[data-action="reject"]').trigger('click')
    await flushPromises()
    expect(mockedSetStatus).toHaveBeenLastCalledWith('p1', 'r1', 'rejected')
    expect(wrapper.emitted('changed')).toHaveLength(2)
  })

  it('status approved dapat ditandai superseded dan rejected dikembalikan ke draft', async () => {
    const wrapper = mountPanel([
      req('r1', { status: 'approved' }),
      req('r2', { status: 'rejected' }),
      req('r3', { status: 'superseded' }),
    ])
    await flushPromises()

    const row1 = wrapper.find('[data-requirement-id="r1"]')
    expect(row1.find('[data-action="approve"]').exists()).toBe(false)
    await row1.find('[data-action="supersede"]').trigger('click')
    await flushPromises()
    expect(mockedSetStatus).toHaveBeenLastCalledWith('p1', 'r1', 'superseded')

    const row2 = wrapper.find('[data-requirement-id="r2"]')
    await row2.find('[data-action="restoreDraft"]').trigger('click')
    await flushPromises()
    expect(mockedSetStatus).toHaveBeenLastCalledWith('p1', 'r2', 'draft')

    const row3 = wrapper.find('[data-requirement-id="r3"]')
    expect(row3.find('[data-action="approve"]').exists()).toBe(false)
    expect(row3.find('[data-action="reject"]').exists()).toBe(false)
    expect(row3.find('[data-action="supersede"]').exists()).toBe(false)
    expect(row3.find('[data-action="restoreDraft"]').exists()).toBe(false)
  })

  it('form tambah memvalidasi judul wajib lalu memanggil RequirementsCreate', async () => {
    const wrapper = mountPanel([])
    await flushPromises()
    await wrapper.find('[data-action="add"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.idea.requirements.createTitle)

    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.text()).toContain(id.idea.requirements.titleRequired)
    expect(mockedCreate).not.toHaveBeenCalled()

    await dialog.find('#requirement-title').setValue('  Pengguna dapat login  ')
    await dialog.find('#requirement-description').setValue('Detail requirement')
    await dialog.find('#requirement-kind').setValue('constraint')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      title: 'Pengguna dapat login',
      description: 'Detail requirement',
      kind: 'constraint',
      source: 'user',
    })
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form ubah terisi data requirement lalu memanggil RequirementsUpdate', async () => {
    const wrapper = mountPanel([req('r1', { title: 'Login', description: 'Deskripsi awal', kind: 'functional' })])
    await flushPromises()
    await wrapper.find('[data-requirement-id="r1"] [data-action="edit"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.idea.requirements.editTitle)
    expect((dialog.find('#requirement-title').element as HTMLInputElement).value).toBe('Login')
    expect((dialog.find('#requirement-description').element as HTMLTextAreaElement).value).toBe('Deskripsi awal')

    await dialog.find('#requirement-title').setValue('Login v2')
    await dialog.find('#requirement-kind').setValue('risk')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 'r1', {
      title: 'Login v2',
      description: 'Deskripsi awal',
      kind: 'risk',
    })
    expect(mockedCreate).not.toHaveBeenCalled()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('hapus memerlukan konfirmasi sebelum memanggil RequirementsDelete', async () => {
    const wrapper = mountPanel([req('r1')])
    await flushPromises()
    const row = wrapper.find('[data-requirement-id="r1"]')

    await row.find('[data-action="delete"]').trigger('click')
    expect(row.text()).toContain(id.idea.requirements.deleteConfirm)
    expect(mockedDelete).not.toHaveBeenCalled()

    await row.find('[data-action="cancel-delete"]').trigger('click')
    expect(row.text()).not.toContain(id.idea.requirements.deleteConfirm)
    expect(mockedDelete).not.toHaveBeenCalled()

    await row.find('[data-action="delete"]').trigger('click')
    await row.find('[data-action="confirm-delete"]').trigger('click')
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('p1', 'r1')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('filter status dan jenis menyaring daftar', async () => {
    const wrapper = mountPanel([
      req('r1', { kind: 'functional', status: 'draft' }),
      req('r2', { kind: 'constraint', status: 'approved' }),
      req('r3', { kind: 'risk', status: 'draft' }),
    ])
    await flushPromises()

    await wrapper.find('#requirements-filter-status').setValue('approved')
    expect(wrapper.findAll('[data-requirement-id]').map((x) => x.attributes('data-requirement-id'))).toEqual(['r2'])

    await wrapper.find('#requirements-filter-status').setValue('draft')
    await wrapper.find('#requirements-filter-kind').setValue('risk')
    expect(wrapper.findAll('[data-requirement-id]').map((x) => x.attributes('data-requirement-id'))).toEqual(['r3'])

    await wrapper.find('#requirements-filter-status').setValue('approved')
    await wrapper.find('#requirements-filter-kind').setValue('functional')
    expect(wrapper.findAll('[data-requirement-id]')).toHaveLength(0)
    expect(wrapper.text()).toContain(id.idea.requirements.emptyFiltered)
  })

  it('error aksi ditampilkan tanpa emit changed', async () => {
    mockedSetStatus.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Transisi status tidak diizinkan.' }),
    )
    const wrapper = mountPanel([req('r1')])
    await flushPromises()

    await wrapper.find('[data-requirement-id="r1"] [data-action="approve"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Transisi status tidak diizinkan.')
    expect(wrapper.emitted('changed')).toBeUndefined()
  })

  it('daftar kosong menampilkan empty state jujur; error memuat menampilkan pesan dan Coba lagi', async () => {
    const empty = mountPanel([])
    await flushPromises()
    expect(empty.text()).toContain(id.idea.requirements.empty)
    expect(empty.text()).toContain(id.idea.requirements.emptyHint)

    const failed = mountPanel([], { error: 'database sibuk' })
    await flushPromises()
    expect(failed.text()).toContain(id.idea.loadError)
    expect(failed.text()).toContain('database sibuk')
    const retry = failed.findAll('button').find((b) => b.text() === id.common.retry)!
    await retry.trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
