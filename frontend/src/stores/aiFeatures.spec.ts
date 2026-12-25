import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import {
  AiFeaturesStatus,
  AiProposalApprove,
  AiProposalReject,
  AiProposalsList,
} from '../../wailsjs/go/main/App'
import type { features } from '../../wailsjs/go/models'
import { useAiFeaturesStore } from './aiFeatures'
import { setI18nLocale } from '../i18n'

vi.mock('../../wailsjs/go/main/App', () => ({
  AiFeaturesStatus: vi.fn(),
  AiProposalApprove: vi.fn(),
  AiProposalReject: vi.fn(),
  AiProposalsList: vi.fn(),
}))

const mockedStatus = vi.mocked(AiFeaturesStatus)
const mockedList = vi.mocked(AiProposalsList)
const mockedApprove = vi.mocked(AiProposalApprove)
const mockedReject = vi.mocked(AiProposalReject)

const STATUS_OK = {
  projectId: 'p1',
  configured: true,
  reason: '',
  providerCount: 1,
  modelCount: 1,
  designVersion: 2,
} as unknown as features.Status

const PENDING = {
  id: 'pr1',
  projectId: 'p1',
  type: 'design_tokens_patch',
  title: 'Patch',
  payload: {},
  status: 'pending',
  createdAt: '2026-12-25T10:00:00Z',
} as unknown as features.Proposal

describe('useAiFeaturesStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setI18nLocale('id')
    mockedStatus.mockReset().mockResolvedValue(STATUS_OK)
    mockedList.mockReset().mockResolvedValue([PENDING])
    mockedApprove.mockReset().mockResolvedValue({ ...PENDING, status: 'approved' } as unknown as features.Proposal)
    mockedReject.mockReset().mockResolvedValue({ ...PENDING, status: 'rejected' } as unknown as features.Proposal)
  })

  afterEach(() => setI18nLocale('id'))

  it('memuat status + usulan pending dan menghitung configured/pendingCount', async () => {
    const store = useAiFeaturesStore()
    await store.loadForProject('p1', true)
    expect(mockedStatus).toHaveBeenCalledWith('p1')
    expect(mockedList).toHaveBeenCalledWith('p1', { status: 'pending', type: '', limit: 100 })
    expect(store.configured).toBe(true)
    expect(store.pendingCount).toBe(1)
    expect(store.status?.designVersion).toBe(2)
  })

  it('tidak memuat ulang proyek sama kecuali force; kosongkan state saat proyek null', async () => {
    const store = useAiFeaturesStore()
    await store.loadForProject('p1')
    await store.loadForProject('p1')
    expect(mockedStatus).toHaveBeenCalledTimes(1)
    await store.loadForProject('p1', true)
    expect(mockedStatus).toHaveBeenCalledTimes(2)

    await store.loadForProject(null)
    expect(store.projectId).toBeNull()
    expect(store.status).toBeNull()
    expect(store.proposals).toEqual([])
    expect(store.configured).toBe(false)
  })

  it('approve mengirim null saat tanpa edit lalu refresh; error tersimpan di actionError', async () => {
    const store = useAiFeaturesStore()
    await store.loadForProject('p1', true)
    const res = await store.approve('pr1', null, 'ok')
    expect(res.ok).toBe(true)
    expect(mockedApprove).toHaveBeenCalledWith('p1', 'pr1', null, 'ok')
    expect(mockedStatus).toHaveBeenCalledTimes(2)
    expect(mockedList).toHaveBeenCalledTimes(2)

    const edited = { patches: [] }
    await store.approve('pr1', edited, '')
    expect(mockedApprove).toHaveBeenLastCalledWith('p1', 'pr1', edited, '')

    mockedApprove.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'usulan tidak valid' }),
    )
    const failed = await store.approve('pr1', null, '')
    expect(failed.ok).toBe(false)
    expect(store.actionError).toBe('usulan tidak valid')
  })

  it('reject memanggil binding dan menghapus actionError sebelumnya', async () => {
    const store = useAiFeaturesStore()
    await store.loadForProject('p1', true)
    store.actionError = 'error lama'
    const res = await store.reject('pr1', 'tidak perlu')
    expect(res.ok).toBe(true)
    expect(mockedReject).toHaveBeenCalledWith('p1', 'pr1', 'tidak perlu')
    expect(store.actionError).toBeNull()
  })

  it('error memuat status mengosongkan status dan menyimpan pesan error', async () => {
    mockedStatus.mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'db sibuk' }))
    const store = useAiFeaturesStore()
    await store.loadForProject('p1', true)
    expect(store.status).toBeNull()
    expect(store.error).toBe('db sibuk')
  })

  it('reset membersihkan seluruh state', async () => {
    const store = useAiFeaturesStore()
    await store.loadForProject('p1', true)
    store.reset()
    expect(store.status).toBeNull()
    expect(store.proposals).toEqual([])
    expect(store.projectId).toBeNull()
    expect(store.statusLoading).toBe(false)
  })
})
