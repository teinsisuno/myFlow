import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  DecisionsCompare,
  DecisionsCreate,
  DecisionsDelete,
  DecisionsSetStatus,
  DecisionsUnlock,
  DecisionsUpdate,
} from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import DecisionsPanel from './DecisionsPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  DecisionsCompare: vi.fn(),
  DecisionsCreate: vi.fn(),
  DecisionsDelete: vi.fn(),
  DecisionsSetStatus: vi.fn(),
  DecisionsUnlock: vi.fn(),
  DecisionsUpdate: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedCreate = vi.mocked(DecisionsCreate)
const mockedUpdate = vi.mocked(DecisionsUpdate)
const mockedSetStatus = vi.mocked(DecisionsSetStatus)
const mockedUnlock = vi.mocked(DecisionsUnlock)
const mockedCompare = vi.mocked(DecisionsCompare)
const mockedDelete = vi.mocked(DecisionsDelete)

function dec(decId: string, over: Partial<Record<string, unknown>> = {}): architecture.Decision {
  const num = decId.replace(/\D/g, '').padStart(3, '0')
  return {
    id: decId,
    projectId: 'p1',
    decisionCode: `ADR-${num}`,
    title: `Decision ${decId}`,
    description: '',
    rationale: '',
    alternatives: [],
    status: 'draft',
    version: 1,
    createdAt: '2026-12-24T10:00:00Z',
    updatedAt: '2026-12-24T10:00:00Z',
    approvedAt: '',
    lockedAt: '',
    ...over,
  } as unknown as architecture.Decision
}

function mountPanel(items: architecture.Decision[], extra: Record<string, unknown> = {}) {
  return mount(DecisionsPanel, {
    props: { projectId: 'p1', items, loading: false, error: null, ...extra },
  })
}

describe('DecisionsPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedCreate.mockReset().mockResolvedValue(dec('baru'))
    mockedUpdate.mockReset().mockResolvedValue(dec('d1'))
    mockedSetStatus.mockReset().mockResolvedValue(dec('d1'))
    mockedUnlock.mockReset().mockResolvedValue(dec('d1', { status: 'approved' }))
    mockedDelete.mockReset().mockResolvedValue(undefined)
    mockedCompare.mockReset().mockResolvedValue({
      decisions: [],
      fields: [],
    } as unknown as architecture.DecisionComparison)
  })

  afterEach(() => {
    setI18nLocale('id')
  })

  it('menampilkan daftar keputusan dengan kode, versi, status, dan filter status', async () => {
    const wrapper = mountPanel([
      dec('d1', { title: 'Pakai SQLite', status: 'draft', alternatives: ['PostgreSQL', 'MySQL'] }),
      dec('d2', { title: 'Pakai REST', status: 'approved', version: 2 }),
      dec('d3', { title: 'Pakai Vue', status: 'locked' }),
    ])
    await flushPromises()

    const row1 = wrapper.find('[data-decision-id="d1"]')
    expect(row1.text()).toContain('ADR-001')
    expect(row1.text()).toContain('Pakai SQLite')
    expect(row1.text()).toContain(id.architecture.status.draft)
    expect(row1.text()).toContain('Versi 1')
    expect(row1.text()).toContain('PostgreSQL')
    expect(row1.text()).toContain('MySQL')

    const row2 = wrapper.find('[data-decision-id="d2"]')
    expect(row2.text()).toContain(id.architecture.status.approved)
    expect(row2.text()).toContain('Versi 2')

    await wrapper.find('#decisions-filter-status').setValue('locked')
    expect(wrapper.findAll('[data-decision-id]').map((x) => x.attributes('data-decision-id'))).toEqual(['d3'])

    await wrapper.find('#decisions-filter-status').setValue('')
    expect(wrapper.findAll('[data-decision-id]')).toHaveLength(3)
  })

  it('menandai keputusan terkunci dengan indikator LOCKED mencolok dan tanpa aksi edit/hapus', async () => {
    const wrapper = mountPanel([
      dec('d1', { status: 'draft' }),
      dec('d2', { status: 'locked', lockedAt: '2026-12-24T10:05:00Z' }),
    ])
    await flushPromises()

    const lockedRow = wrapper.find('[data-decision-id="d2"]')
    const badge = lockedRow.find('[data-locked="true"]')
    expect(badge.exists()).toBe(true)
    expect(badge.text()).toContain(id.architecture.decisions.lockedBadge)
    expect(lockedRow.text()).toContain(id.architecture.decisions.lockedHint)
    expect(lockedRow.find('[data-action="edit"]').exists()).toBe(false)
    expect(lockedRow.find('[data-action="delete"]').exists()).toBe(false)
    expect(lockedRow.find('[data-action="unlock"]').exists()).toBe(true)

    const draftRow = wrapper.find('[data-decision-id="d1"]')
    expect(draftRow.find('[data-locked="true"]').exists()).toBe(false)
    expect(draftRow.find('[data-action="edit"]').exists()).toBe(true)
    expect(draftRow.find('[data-action="delete"]').exists()).toBe(true)
  })

  it('aksi transisi status memanggil DecisionsSetStatus dengan target yang benar', async () => {
    const wrapper = mountPanel([
      dec('d1', { status: 'draft' }),
      dec('d2', { status: 'approved' }),
    ])
    await flushPromises()

    await wrapper.find('[data-decision-id="d1"] [data-action="approve"]').trigger('click')
    await flushPromises()
    expect(mockedSetStatus).toHaveBeenLastCalledWith('p1', 'd1', 'approved')

    await wrapper.find('[data-decision-id="d2"] [data-action="lock"]').trigger('click')
    await flushPromises()
    expect(mockedSetStatus).toHaveBeenLastCalledWith('p1', 'd2', 'locked')

    await wrapper.find('[data-decision-id="d2"] [data-action="supersede"]').trigger('click')
    await flushPromises()
    expect(mockedSetStatus).toHaveBeenLastCalledWith('p1', 'd2', 'superseded')
    expect(wrapper.emitted('changed')).toHaveLength(3)
  })

  it('Buka Kunci memerlukan dialog konfirmasi sebelum memanggil DecisionsUnlock', async () => {
    const wrapper = mountPanel([dec('d2', { status: 'locked' })])
    await flushPromises()

    await wrapper.find('[data-decision-id="d2"] [data-action="unlock"]').trigger('click')
    let dialog = wrapper.find('[role="dialog"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.attributes('aria-label')).toBe(id.architecture.decisions.unlockTitle)
    expect(dialog.text()).toContain('ADR-002')
    expect(mockedUnlock).not.toHaveBeenCalled()

    await dialog.findAll('button').find((b) => b.text() === id.common.cancel)!.trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(mockedUnlock).not.toHaveBeenCalled()

    await wrapper.find('[data-decision-id="d2"] [data-action="unlock"]').trigger('click')
    dialog = wrapper.find('[role="dialog"]')
    await dialog.find('[data-action="confirm-unlock"]').trigger('click')
    await flushPromises()

    expect(mockedUnlock).toHaveBeenCalledWith('p1', 'd2')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form tambah memvalidasi judul lalu memanggil DecisionsCreate', async () => {
    const wrapper = mountPanel([])
    await flushPromises()
    await wrapper.find('[data-action="add"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.architecture.decisions.createTitle)

    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.text()).toContain(id.architecture.decisions.titleRequired)
    expect(mockedCreate).not.toHaveBeenCalled()

    await dialog.find('#decision-title').setValue('  Pakai SQLite  ')
    await dialog.find('#decision-description').setValue('Database lokal')
    await dialog.find('#decision-rationale').setValue('Ringan')
    await dialog.find('#decision-alternatives').setValue('PostgreSQL\n MySQL \n\nSQLite')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      title: 'Pakai SQLite',
      description: 'Database lokal',
      rationale: 'Ringan',
      alternatives: ['PostgreSQL', 'MySQL', 'SQLite'],
    })
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form ubah terisi data keputusan lalu memanggil DecisionsUpdate', async () => {
    const wrapper = mountPanel([
      dec('d1', { title: 'Pakai SQLite', description: 'Lokal', rationale: 'Ringan', alternatives: ['MySQL'] }),
    ])
    await flushPromises()
    await wrapper.find('[data-decision-id="d1"] [data-action="edit"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.architecture.decisions.editTitle)
    expect((dialog.find('#decision-title').element as HTMLInputElement).value).toBe('Pakai SQLite')
    expect((dialog.find('#decision-alternatives').element as HTMLTextAreaElement).value).toBe('MySQL')

    await dialog.find('#decision-title').setValue('Pakai SQLite 3')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 'd1', {
      title: 'Pakai SQLite 3',
      description: 'Lokal',
      rationale: 'Ringan',
      alternatives: ['MySQL'],
    })
    expect(mockedCreate).not.toHaveBeenCalled()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('hapus memerlukan konfirmasi sebelum memanggil DecisionsDelete', async () => {
    const wrapper = mountPanel([dec('d1')])
    await flushPromises()
    const row = wrapper.find('[data-decision-id="d1"]')

    await row.find('[data-action="delete"]').trigger('click')
    expect(row.text()).toContain(id.architecture.decisions.deleteConfirm)
    expect(mockedDelete).not.toHaveBeenCalled()

    await row.find('[data-action="confirm-delete"]').trigger('click')
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('p1', 'd1')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('membandingkan 2+ keputusan dan menampilkan diff field-wise di modal', async () => {
    mockedCompare.mockResolvedValueOnce({
      decisions: [
        { id: 'd1', decisionCode: 'ADR-001', title: 'Pakai SQLite', status: 'locked', version: 2 },
        { id: 'd2', decisionCode: 'ADR-002', title: 'Pakai PostgreSQL', status: 'approved', version: 1 },
      ],
      fields: [
        { field: 'title', values: ['Pakai SQLite', 'Pakai PostgreSQL'], same: false },
        { field: 'description', values: ['Database lokal', 'Database lokal'], same: true },
        { field: 'rationale', values: ['Ringan', 'Skalabel'], same: false },
        { field: 'alternatives', values: ['PostgreSQL\nMySQL', 'SQLite\nMySQL'], same: false },
        { field: 'status', values: ['locked', 'approved'], same: false },
      ],
    } as unknown as architecture.DecisionComparison)

    const wrapper = mountPanel([
      dec('d1', { status: 'locked' }),
      dec('d2', { status: 'approved' }),
      dec('d3', { status: 'draft' }),
    ])
    await flushPromises()

    const compareBtn = wrapper.find('[data-action="compare"]')
    expect(compareBtn.attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain(id.architecture.decisions.compareHint)

    await wrapper.find('[data-compare-select="d1"]').setValue(true)
    expect(wrapper.find('[data-action="compare"]').attributes('disabled')).toBeDefined()
    await wrapper.find('[data-compare-select="d2"]').setValue(true)

    const enabledBtn = wrapper.find('[data-action="compare"]')
    expect(enabledBtn.attributes('disabled')).toBeUndefined()
    expect(enabledBtn.text()).toContain('2')
    await enabledBtn.trigger('click')
    await flushPromises()

    expect(mockedCompare).toHaveBeenCalledWith('p1', ['d1', 'd2'])
    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.attributes('aria-label')).toBe(id.architecture.decisions.compareTitle)
    expect(dialog.text()).toContain('ADR-001')
    expect(dialog.text()).toContain('ADR-002')

    const titleRow = dialog.find('[data-compare-field="title"]')
    expect(titleRow.attributes('data-same')).toBe('false')
    expect(titleRow.text()).toContain(id.architecture.decisions.different)
    expect(titleRow.text()).toContain('Pakai SQLite')
    expect(titleRow.text()).toContain('Pakai PostgreSQL')

    const descRow = dialog.find('[data-compare-field="description"]')
    expect(descRow.attributes('data-same')).toBe('true')
    expect(descRow.text()).toContain(id.architecture.decisions.same)
  })

  it('error aksi/compare ditampilkan; daftar kosong dan error muat punya state jujur', async () => {
    mockedSetStatus.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Keputusan terkunci tidak dapat diubah.' }),
    )
    const wrapper = mountPanel([dec('d1')])
    await flushPromises()
    await wrapper.find('[data-decision-id="d1"] [data-action="approve"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Keputusan terkunci tidak dapat diubah.')
    expect(wrapper.emitted('changed')).toBeUndefined()

    mockedCompare.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Pilih minimal dua keputusan yang valid.' }),
    )
    const compareFailed = mountPanel([dec('d1'), dec('d2')])
    await flushPromises()
    await compareFailed.find('[data-compare-select="d1"]').setValue(true)
    await compareFailed.find('[data-compare-select="d2"]').setValue(true)
    await compareFailed.find('[data-action="compare"]').trigger('click')
    await flushPromises()
    expect(compareFailed.text()).toContain('Pilih minimal dua keputusan yang valid.')
    expect(compareFailed.find('[role="dialog"]').exists()).toBe(false)

    const empty = mountPanel([])
    await flushPromises()
    expect(empty.text()).toContain(id.architecture.decisions.empty)

    const failed = mountPanel([], { error: 'gagal memuat' })
    await flushPromises()
    expect(failed.text()).toContain('gagal memuat')
    const retry = failed.findAll('button').find((b) => b.text() === id.common.retry)!
    await retry.trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
