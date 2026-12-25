import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import {
  AgentPolicyGet,
  AgentPolicySet,
  ApprovalDecide,
  ApprovalsHistoryList,
  ApprovalsPendingList,
  TaskCancel,
  TasksList,
  TerminalAllowlistGet,
  TerminalAllowlistSet,
} from '../../wailsjs/go/main/App'
import type { permissions, tasks } from '../../wailsjs/go/models'
import { useTasksStore } from './tasks'

const hoisted = vi.hoisted(() => ({
  handlers: new Map<string, (...args: unknown[]) => void>(),
  offCount: 0,
}))

vi.mock('../../wailsjs/go/main/App', () => ({
  AgentPolicyGet: vi.fn(),
  AgentPolicySet: vi.fn(),
  ApprovalDecide: vi.fn(),
  ApprovalsHistoryList: vi.fn(),
  ApprovalsPendingList: vi.fn(),
  TaskCancel: vi.fn(),
  TasksList: vi.fn(),
  TerminalAllowlistGet: vi.fn(),
  TerminalAllowlistSet: vi.fn(),
}))

vi.mock('../../wailsjs/runtime/runtime', () => ({
  EventsOn: vi.fn((name: string, cb: (...args: unknown[]) => void) => {
    hoisted.handlers.set(name, cb)
    return () => {
      hoisted.offCount++
    }
  }),
  EventsOff: vi.fn(() => {
    hoisted.offCount++
  }),
}))

function task(id: string, status: string, overrides: Record<string, unknown> = {}): tasks.Task {
  return {
    id,
    projectId: 'p1',
    agentId: 'native',
    engine: 'native',
    taskType: 'modify_ui',
    permissionLevel: 1,
    status,
    instruction: `Instruction ${id}`,
    contextHash: '',
    contextJson: '',
    inputSummary: `Ringkasan ${id}`,
    changedFiles: [],
    commandHistory: [],
    testResults: [],
    finalSummary: '',
    createdAt: '2026-01-01T00:00:00Z',
    startedAt: '',
    finishedAt: '',
    updatedAt: '2026-01-01T00:00:00Z',
    ...overrides,
  } as unknown as tasks.Task
}

function approval(id: string, status: string, overrides: Record<string, unknown> = {}): permissions.Approval {
  return {
    id,
    projectId: 'p1',
    taskId: '',
    actionType: 'fs.delete',
    actionHash: 'sha256:abc',
    action: { type: 'fs.delete', projectId: 'p1', target: 'src/old.ts' },
    target: 'src/old.ts',
    level: 'L4_PROTECTED',
    risk: 'high',
    status,
    requestedAt: '2026-01-01T00:00:00Z',
    decidedAt: '',
    decidedNote: '',
    expiresAt: '2026-01-01T00:15:00Z',
    ...overrides,
  } as unknown as permissions.Approval
}

describe('useTasksStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
    hoisted.handlers.clear()
    hoisted.offCount = 0
    ;(window as unknown as { runtime?: unknown }).runtime = { EventsOnMultiple: vi.fn() }
    vi.mocked(TasksList).mockResolvedValue([])
    vi.mocked(ApprovalsPendingList).mockResolvedValue([])
    vi.mocked(ApprovalsHistoryList).mockResolvedValue([])
  })

  afterEach(() => {
    delete (window as unknown as { runtime?: unknown }).runtime
  })

  it('loadProject memuat task, approval pending & riwayat lalu menghitung badge', async () => {
    vi.mocked(TasksList).mockResolvedValue([
      task('t1', 'running'),
      task('t2', 'queued'),
      task('t3', 'completed'),
    ])
    vi.mocked(ApprovalsPendingList).mockResolvedValue([approval('a1', 'pending')])
    vi.mocked(ApprovalsHistoryList).mockResolvedValue([approval('a2', 'approved')])
    const store = useTasksStore()

    await store.loadProject('p1')
    expect(TasksList).toHaveBeenCalledWith('p1', expect.objectContaining({ limit: 100 }))
    expect(ApprovalsPendingList).toHaveBeenCalledWith('p1')
    expect(ApprovalsHistoryList).toHaveBeenCalledWith('p1', expect.objectContaining({ limit: 50, excludePending: true }))
    expect(store.loaded).toBe(true)
    expect(store.tasks).toHaveLength(3)
    expect(store.pendingApprovals).toHaveLength(1)
    expect(store.approvalHistory).toHaveLength(1)
    expect(store.runningCount).toBe(1)
    expect(store.pendingCount).toBe(1)
    expect(store.badgeCount).toBe(2)

    await store.loadProject(null)
    expect(store.tasks).toEqual([])
    expect(store.pendingApprovals).toEqual([])
    expect(store.badgeCount).toBe(0)
  })

  it('menyimpan error pemuatan dan memulihkan lewat load ulang', async () => {
    vi.mocked(TasksList).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-DB-500', message: 'database sibuk' }),
    )
    const store = useTasksStore()
    await store.loadProject('p1')
    expect(store.error).toContain('database sibuk')
    expect(store.loading).toBe(false)
    expect(store.loaded).toBe(false)

    vi.mocked(TasksList).mockResolvedValue([task('t1', 'queued')])
    await store.reload()
    expect(store.error).toBeNull()
    expect(store.loaded).toBe(true)
    expect(store.tasks).toHaveLength(1)
  })

  it('subscribe mendaftarkan event task/approval dan memicu reload saat event datang', async () => {
    vi.mocked(TasksList).mockResolvedValue([task('t1', 'running')])
    const store = useTasksStore()
    await store.loadProject('p1')
    expect(hoisted.handlers.size).toBe(0)

    store.subscribe()
    expect(hoisted.handlers.has('task:update')).toBe(true)
    expect(hoisted.handlers.has('approval:new')).toBe(true)
    expect(hoisted.handlers.has('approval:update')).toBe(true)

    vi.mocked(TasksList).mockResolvedValue([task('t1', 'completed')])
    hoisted.handlers.get('task:update')!()
    await Promise.resolve()
    await Promise.resolve()
    await vi.waitFor(() => expect(store.tasks[0]?.status).toBe('completed'))

    store.unsubscribe()
    expect(hoisted.offCount).toBeGreaterThan(0)
    store.subscribe() // setelah unsubscribe boleh subscribe lagi
    expect(hoisted.handlers.size).toBe(3)
    store.reset()
  })

  it('cancelTask memanggil binding, memuat ulang, dan mencatat error', async () => {
    vi.mocked(TasksList).mockResolvedValueOnce([task('t1', 'running')]).mockResolvedValue([task('t1', 'cancelled')])
    vi.mocked(TaskCancel).mockResolvedValue(task('t1', 'cancelled'))
    const store = useTasksStore()
    await store.loadProject('p1')

    const ok = await store.cancelTask('t1')
    expect(ok).toBe(true)
    expect(TaskCancel).toHaveBeenCalledWith('p1', 't1')
    expect(store.tasks[0].status).toBe('cancelled')
    expect(store.cancellingId).toBeNull()

    vi.mocked(TaskCancel).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-AI-TASK_STATE', message: 'Task sudah selesai.' }),
    )
    const failed = await store.cancelTask('t1')
    expect(failed).toBe(false)
    expect(store.actionError).toContain('Task sudah selesai')
  })

  it('decideApproval meneruskan keputusan + catatan dan memuat ulang', async () => {
    vi.mocked(ApprovalsPendingList)
      .mockResolvedValueOnce([approval('a1', 'pending')])
      .mockResolvedValue([])
    vi.mocked(ApprovalsHistoryList)
      .mockResolvedValueOnce([])
      .mockResolvedValue([approval('a1', 'approved', { decidedNote: 'ok' })])
    vi.mocked(ApprovalDecide).mockResolvedValue(approval('a1', 'approved', { decidedNote: 'ok' }))
    const store = useTasksStore()
    await store.loadProject('p1')

    const ok = await store.decideApproval('a1', true, 'ok')
    expect(ok).toBe(true)
    expect(ApprovalDecide).toHaveBeenCalledWith('p1', 'a1', true, 'ok')
    expect(store.pendingApprovals).toHaveLength(0)
    expect(store.approvalHistory[0].status).toBe('approved')

    vi.mocked(ApprovalDecide).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-PERM-APPROVAL_EXPIRED', message: 'Approval sudah kedaluwarsa.' }),
    )
    const failed = await store.decideApproval('a1', false, '')
    expect(failed).toBe(false)
    expect(store.actionError).toContain('kedaluwarsa')
  })

  it('policy & allowlist agent: load, save, error, dan validasi lokal', async () => {
    vi.mocked(AgentPolicyGet).mockResolvedValue({ maxAutoLevel: 2 } as permissions.Policy)
    vi.mocked(AgentPolicySet).mockResolvedValue({ maxAutoLevel: 3 } as permissions.Policy)
    vi.mocked(TerminalAllowlistGet).mockResolvedValue(['go test ./...'])
    vi.mocked(TerminalAllowlistSet).mockResolvedValue(['go test ./...', 'npm test:*'])
    const store = useTasksStore()

    await store.loadPolicy('p1')
    expect(store.policy?.maxAutoLevel).toBe(2)
    const saved = await store.savePolicy('p1', 3)
    expect(saved).toBe(true)
    expect(AgentPolicySet).toHaveBeenCalledWith('p1', { maxAutoLevel: 3 })
    expect(store.policy?.maxAutoLevel).toBe(3)
    expect(store.policySaved).toBe(true)

    vi.mocked(AgentPolicySet).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Max auto level tidak valid.' }),
    )
    expect(await store.savePolicy('p1', 4)).toBe(false)
    expect(store.policyError).toContain('tidak valid')

    await store.loadAllowlist('p1')
    expect(store.allowlist).toEqual(['go test ./...'])
    expect(await store.saveAllowlist('p1', ['go test ./...', 'npm test:*'])).toBe(true)
    expect(TerminalAllowlistSet).toHaveBeenCalledWith('p1', ['go test ./...', 'npm test:*'])
    expect(store.allowlist).toHaveLength(2)

    vi.mocked(TerminalAllowlistSet).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Perintah memuat karakter shell.' }),
    )
    expect(await store.saveAllowlist('p1', ['npm test && rm'])).toBe(false)
    expect(store.allowlistError).toContain('karakter shell')
  })

  it('loadPolicy/loadAllowlist null mereset state', async () => {
    const store = useTasksStore()
    await store.loadPolicy(null)
    await store.loadAllowlist(null)
    expect(store.policy).toBeNull()
    expect(store.allowlist).toEqual([])
    expect(AgentPolicyGet).not.toHaveBeenCalled()
    expect(TerminalAllowlistGet).not.toHaveBeenCalled()
  })

  it('loadProject ke proyek lain mengosongkan state proyek lama, termasuk saat gagal', async () => {
    vi.mocked(TasksList).mockResolvedValueOnce([task('t1', 'running')])
    vi.mocked(ApprovalsPendingList).mockResolvedValueOnce([approval('a1', 'pending')])
    const store = useTasksStore()
    await store.loadProject('p1')
    expect(store.badgeCount).toBe(2)

    vi.mocked(TasksList).mockImplementationOnce(() => new Promise(() => {}))
    void store.loadProject('p2')
    expect(store.tasks).toEqual([])
    expect(store.pendingApprovals).toEqual([])
    expect(store.badgeCount).toBe(0)

    // Panggilan lama p1 yang selesai belakangan tidak boleh menimpa p2.
    store.reset()
    vi.mocked(TasksList).mockImplementationOnce(async () => {
      await new Promise((r) => setTimeout(r, 20))
      return [task('t-old', 'running')]
    })
    const first = store.loadProject('p1')
    vi.mocked(TasksList).mockResolvedValueOnce([task('t-new', 'queued')])
    await store.loadProject('p2')
    await first
    expect(store.currentProjectId).toBe('p2')
    expect(store.tasks.map((t) => t.id)).toEqual(['t-new'])

    vi.mocked(TasksList).mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'gagal B' }))
    await store.loadProject('p3')
    expect(store.tasks).toEqual([])
    expect(store.pendingApprovals).toEqual([])
    expect(store.error).toContain('gagal B')
  })

  it('cancel/decide yang selesai setelah pindah proyek tidak mengembalikan store ke proyek lama', async () => {
    vi.mocked(TasksList).mockResolvedValueOnce([task('t1', 'running')])
    vi.mocked(ApprovalsPendingList).mockResolvedValueOnce([approval('a1', 'pending')])
    let resolveCancel!: (v: tasks.Task) => void
    vi.mocked(TaskCancel).mockReturnValue(new Promise((r) => { resolveCancel = r }))
    const store = useTasksStore()
    await store.loadProject('p1')

    const pending = store.cancelTask('t1')
    // Pindah ke proyek B saat request cancel proyek A masih berjalan.
    vi.mocked(TasksList).mockResolvedValue([task('tb', 'queued', { projectId: 'p2' })])
    vi.mocked(ApprovalsPendingList).mockResolvedValue([])
    await store.loadProject('p2')
    resolveCancel(task('t1', 'cancelled'))
    await pending
    expect(store.currentProjectId).toBe('p2')
    expect(store.tasks.map((t) => t.id)).toEqual(['tb'])
  })

  it('loadPolicy/allowlist membersihkan data lama saat load gagal dan guard save proyek lama', async () => {
    vi.mocked(AgentPolicyGet).mockResolvedValueOnce({ maxAutoLevel: 3 } as permissions.Policy)
    vi.mocked(TerminalAllowlistGet).mockResolvedValueOnce(['go test ./...'])
    const store = useTasksStore()
    await store.loadPolicy('p1')
    await store.loadAllowlist('p1')
    expect(store.policyLoaded).toBe(true)
    expect(store.allowlistLoaded).toBe(true)

    vi.mocked(AgentPolicyGet).mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'policy B gagal' }))
    vi.mocked(TerminalAllowlistGet).mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'allowlist B gagal' }))
    await store.loadPolicy('p2')
    await store.loadAllowlist('p2')
    expect(store.agentProjectId).toBe('p2')
    expect(store.policy).toBeNull()
    expect(store.policyLoaded).toBe(false)
    expect(store.allowlist).toEqual([])
    expect(store.allowlistLoaded).toBe(false)
    expect(store.allowlistError).toContain('allowlist B gagal')

    // save untuk proyek lama yang tidak lagi aktif ditolak tanpa memanggil binding.
    expect(await store.savePolicy('p1', 1)).toBe(false)
    expect(await store.saveAllowlist('p1', ['x'])).toBe(false)
    expect(AgentPolicySet).not.toHaveBeenCalled()
    expect(TerminalAllowlistSet).not.toHaveBeenCalled()
  })
})
