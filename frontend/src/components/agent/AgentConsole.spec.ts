import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  AgentEnginesList,
  AgentTaskStart,
  ApprovalDecide,
  ApprovalsHistoryList,
  ApprovalsPendingList,
  GitBranches,
  GitCommits,
  GitConflicts,
  GitDetect,
  TaskCancel,
  TaskGet,
  TasksList,
} from '../../../wailsjs/go/main/App'
import type { agent, gitx, permissions, tasks } from '../../../wailsjs/go/models'
import AgentConsole from './AgentConsole.vue'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'
import { useTasksStore } from '../../stores/tasks'

vi.mock('../../../wailsjs/go/main/App', () => ({
  AgentEnginesList: vi.fn(),
  AgentTaskStart: vi.fn(),
  AgentTaskEvents: vi.fn(),
  ApprovalDecide: vi.fn(),
  ApprovalsHistoryList: vi.fn(),
  ApprovalsPendingList: vi.fn(),
  GitBranches: vi.fn(),
  GitCommits: vi.fn(),
  GitConflicts: vi.fn(),
  GitDetect: vi.fn(),
  TaskCancel: vi.fn(),
  TaskGet: vi.fn(),
  TasksList: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedEngines = vi.mocked(AgentEnginesList)
const mockedStart = vi.mocked(AgentTaskStart)
const mockedTaskGet = vi.mocked(TaskGet)
const mockedTaskCancel = vi.mocked(TaskCancel)
const mockedTasksList = vi.mocked(TasksList)
const mockedPending = vi.mocked(ApprovalsPendingList)
const mockedHistory = vi.mocked(ApprovalsHistoryList)
const mockedDecide = vi.mocked(ApprovalDecide)
const mockedGitDetect = vi.mocked(GitDetect)
const mockedGitBranches = vi.mocked(GitBranches)
const mockedGitCommits = vi.mocked(GitCommits)
const mockedGitConflicts = vi.mocked(GitConflicts)

const NOW = '2026-12-25T10:00:00Z'

interface MockTaskState {
  status: string
  finalSummary: string
  changedFiles: string[]
  error?: Record<string, unknown>
  events: Array<{ seq: number; type: string; payload: Record<string, unknown> }>
  testResults?: Array<Record<string, unknown>>
}

let taskState: MockTaskState

function makeTask(over: Partial<Record<string, unknown>> = {}): tasks.Task {
  return {
    id: 'task-1',
    projectId: 'p1',
    agentId: 'native',
    engine: 'native',
    taskType: 'agent_task',
    permissionLevel: 2,
    status: taskState.status,
    instruction: 'Tambahkan validasi',
    contextHash: '',
    contextJson: '',
    inputSummary: 'Tambahkan validasi',
    changedFiles: taskState.changedFiles,
    commandHistory: [],
    testResults: taskState.testResults ?? [],
    finalSummary: taskState.finalSummary,
    error: taskState.error,
    createdAt: NOW,
    startedAt: NOW,
    finishedAt: '',
    updatedAt: NOW,
    ...over,
  } as unknown as tasks.Task
}

function makeDetail(): tasks.TaskDetail {
  return {
    task: makeTask(),
    events: taskState.events.map((e) => ({
      id: 'ev-' + e.seq,
      projectId: 'p1',
      taskId: 'task-1',
      seq: e.seq,
      type: e.type,
      payload: e.payload,
      createdAt: NOW,
    })),
    approvals: [],
  } as unknown as tasks.TaskDetail
}

function makePending(over: Partial<Record<string, unknown>> = {}): permissions.Approval {
  return {
    id: 'ap-1',
    projectId: 'p1',
    taskId: 'task-1',
    actionType: 'fs.delete',
    actionHash: 'sha256:x',
    action: { type: 'fs.delete', projectId: 'p1', taskId: 'task-1', target: 'hapus.txt', params: {} },
    target: 'hapus.txt',
    level: 'L4_PROTECTED',
    risk: 'high',
    status: 'pending',
    requestedAt: NOW,
    decidedAt: '',
    decidedNote: '',
    expiresAt: NOW,
    ...over,
  } as unknown as permissions.Approval
}

function waitingState(): MockTaskState {
  return {
    status: 'waiting_approval',
    finalSummary: '',
    changedFiles: [],
    events: [
      { seq: 1, type: 'task.status', payload: { from: 'queued', to: 'running' } },
      { seq: 2, type: 'task.log', payload: { message: 'Menyusun rencana agent…' } },
      {
        seq: 3,
        type: 'tool.activity',
        payload: {
          tool: 'fs.read', title: 'Baca file', target: 'src/app.ts', level: 'L1_READ',
          approved: false, status: 'ok', output: '1\tisi',
        },
      },
      { seq: 4, type: 'task.status', payload: { from: 'running', to: 'waiting_approval' } },
      {
        seq: 5, type: 'approval.request',
        payload: { approvalId: 'ap-1', actionType: 'fs.delete', target: 'hapus.txt', level: 'L4_PROTECTED', risk: 'high' },
      },
    ],
  }
}

function completedState(): MockTaskState {
  return {
    status: 'completed',
    finalSummary: 'Agent menyelesaikan 2 langkah. File berubah: src/app.ts.',
    changedFiles: ['src/app.ts'],
    testResults: [{ name: 'go test ./...', status: 'passed' }],
    events: [
      ...waitingState().events,
      { seq: 6, type: 'task.status', payload: { from: 'waiting_approval', to: 'running' } },
      {
        seq: 7,
        type: 'file.change',
        payload: {
          path: 'src/app.ts', change: 'updated', added: 1, removed: 1,
          diff: '--- a/src/app.ts\n+++ b/src/app.ts\n-old\n+baru',
        },
      },
      {
        seq: 8,
        type: 'test.result',
        payload: { results: [{ name: 'go test ./...', status: 'passed', message: 'ok' }] },
      },
      { seq: 9, type: 'task.status', payload: { from: 'running', to: 'completed' } },
    ],
  }
}

describe('AgentConsole', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setI18nLocale('id')
    taskState = waitingState()
    mockedEngines.mockReset().mockResolvedValue([
      {
        engineId: 'native', displayName: 'Native Agent', streaming: false,
        toolEvents: true, fileChanges: true, terminal: true, git: true, available: true,
      },
    ] as unknown as agent.Capabilities[])
    mockedTasksList.mockReset().mockImplementation(async () => [makeTask()])
    mockedPending.mockReset().mockImplementation(async () =>
      taskState.status === 'waiting_approval' ? [makePending()] : [],
    )
    mockedHistory.mockReset().mockResolvedValue([])
    mockedTaskGet.mockReset().mockImplementation(async () => makeDetail())
    mockedStart.mockReset().mockImplementation(async () => makeTask())
    mockedDecide.mockReset().mockImplementation(async () => {
      if (taskState.status === 'waiting_approval') {
        taskState = completedState()
      }
      return makePending({ status: 'approved' })
    })
    mockedTaskCancel.mockReset().mockImplementation(async () => {
      taskState = { ...taskState, status: 'cancelled', finalSummary: 'Task dibatalkan oleh pengguna.' }
      return makeTask()
    })
    mockedGitDetect.mockReset().mockResolvedValue({
      projectId: 'p1', workspacePath: 'C:/ws', isNetwork: false, isRepo: true, branch: 'main',
      hasCommits: true, clean: true, ahead: 0, behind: 0, staged: [], unstaged: [], untracked: [], conflicts: [],
    } as unknown as gitx.RepoStatus)
    mockedGitBranches.mockReset().mockResolvedValue([
      { name: 'main', current: true, commit: 'abc' },
    ] as unknown as gitx.Branch[])
    mockedGitCommits.mockReset().mockResolvedValue([] as unknown as gitx.Commit[])
    mockedGitConflicts.mockReset().mockResolvedValue([])
  })

  afterEach(() => setI18nLocale('id'))

  async function mountConsole() {
    const wrapper = mount(AgentConsole, { props: { projectId: 'p1' }, attachTo: document.body })
    const tasksStore = useTasksStore()
    await tasksStore.loadProject('p1')
    await flushPromises()
    await flushPromises()
    return wrapper
  }

  it('menampilkan form, riwayat task, timeline tool activity, dan approval inline → setujui → ringkasan sukses', async () => {
    const wrapper = await mountConsole()
    expect(wrapper.find('[data-agent-console]').exists()).toBe(true)
    await expect(wrapper.find('#agent-engine').text()).toContain('Native Agent')
    expect(wrapper.find('[data-agent-opencode-note]').text()).toContain('OpenCode')
    expect(wrapper.find('[data-agent-branch-option]').exists()).toBe(true)

    // Riwayat & timeline task terpilih otomatis.
    expect(wrapper.findAll('[data-agent-task-id]')).toHaveLength(1)
    expect(wrapper.find('[data-agent-status]').attributes('data-status')).toBe('waiting_approval')
    const tool = wrapper.find('[data-agent-tool]')
    expect(tool.exists()).toBe(true)
    expect(tool.attributes('data-tool')).toBe('fs.read')
    expect(tool.text()).toContain('src/app.ts')
    expect(tool.text()).toContain(id.agent.levelAuto)
    expect(wrapper.find('[data-agent-approval-request]').text()).toContain('hapus.txt')

    // Approval inline → konfirmasi + catatan → ApprovalDecide → detail sukses.
    const approval = wrapper.find('[data-agent-approval]')
    expect(approval.exists()).toBe(true)
    expect(approval.text()).toContain('fs.delete')
    await approval.find('[data-action="agent-approval-approve"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.exists()).toBe(true)
    await dialog.find('#agent-approval-note').setValue('boleh hapus')
    await dialog.find('[data-action="agent-approval-confirm"]').trigger('click')
    await flushPromises()
    await flushPromises()
    expect(mockedDecide).toHaveBeenCalledWith('p1', 'ap-1', true, 'boleh hapus')

    expect(wrapper.find('[data-agent-status]').attributes('data-status')).toBe('completed')
    expect(wrapper.find('[data-agent-approval]').exists()).toBe(false)
    const summary = wrapper.find('[data-agent-summary]')
    expect(summary.exists()).toBe(true)
    expect(summary.find('[data-agent-summary-text]').text()).toContain('Agent menyelesaikan 2 langkah')
    expect(summary.find('[data-agent-changed-files]').text()).toContain('src/app.ts')
    expect(summary.find('[data-agent-test-results]').text()).toContain('go test ./...')
    // Diff file ditampilkan berwarna.
    const change = wrapper.find('[data-agent-file-change]')
    expect(change.attributes('data-file-path')).toBe('src/app.ts')
    expect(change.find('[data-agent-file-diff]').text()).toContain('+baru')
    expect(wrapper.find('[data-agent-test-result]').text()).toContain('passed')
  })

  it('menolak approval inline → task gagal dengan alasan ditolak', async () => {
    mockedDecide.mockImplementationOnce(async () => {
      taskState = {
        status: 'failed',
        finalSummary: 'Task agent gagal setelah 1 langkah: Aksi ditolak oleh pengguna.',
        changedFiles: [],
        error: { code: 'MF-PERM-DENIED', message: 'Aksi ditolak oleh pengguna.' },
        events: [
          ...waitingState().events,
          { seq: 6, type: 'task.status', payload: { from: 'waiting_approval', to: 'failed' } },
        ],
      }
      return makePending({ status: 'denied' })
    })
    const wrapper = await mountConsole()
    await wrapper.find('[data-action="agent-approval-reject"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"]')
    await dialog.find('[data-action="agent-approval-confirm"]').trigger('click')
    await flushPromises()
    await flushPromises()
    expect(mockedDecide).toHaveBeenCalledWith('p1', 'ap-1', false, '')
    expect(wrapper.find('[data-agent-status]').attributes('data-status')).toBe('failed')
    expect(wrapper.find('[data-agent-task-error]').text()).toContain('MF-PERM-DENIED')
    expect(wrapper.find('[data-agent-summary-text]').text()).toContain('ditolak')
  })

  it('mulai task meneruskan input (level, engine, prepareBranch) dan menampilkan error start', async () => {
    taskState = { status: 'running', finalSummary: '', changedFiles: [], events: [] }
    const wrapper = await mountConsole()
    const btn = wrapper.find('[data-action="agent-start"]')
    expect(btn.attributes('disabled')).toBeDefined()
    await wrapper.find('#agent-instruction').setValue('  Buat fitur baru  ')
    await wrapper.find('#agent-permission-level').setValue('3')
    await flushPromises()
    expect(btn.attributes('disabled')).toBeUndefined()
    await btn.trigger('click')
    await flushPromises()
    expect(mockedStart).toHaveBeenCalledWith('p1', expect.objectContaining({
      instruction: 'Buat fitur baru', permissionLevel: 3, engineId: 'native', prepareBranch: true,
    }))
    expect((wrapper.find('#agent-instruction').element as HTMLTextAreaElement).value).toBe('')

    // Error start (mis. model default belum diatur) ditampilkan.
    mockedStart.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-AI-CONFIG', message: 'Model default proyek belum diatur.' }),
    )
    await wrapper.find('#agent-instruction').setValue('instruksi lain')
    await wrapper.find('[data-action="agent-start"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-agent-start-error]').text()).toContain('Model default proyek belum diatur')
  })

  it('membatalkan task aktif memanggil TaskCancel dan menampilkan status dibatalkan', async () => {
    taskState = { status: 'running', finalSummary: '', changedFiles: [], events: [] }
    mockedPending.mockImplementation(async () => [])
    const wrapper = await mountConsole()
    expect(wrapper.find('[data-agent-status]').attributes('data-status')).toBe('running')
    const cancel = wrapper.find('[data-action="agent-cancel"]')
    expect(cancel.exists()).toBe(true)
    await cancel.trigger('click')
    await flushPromises()
    expect(mockedTaskCancel).toHaveBeenCalledWith('p1', 'task-1')
    expect(wrapper.find('[data-agent-status]').attributes('data-status')).toBe('cancelled')
    expect(wrapper.find('[data-action="agent-cancel"]').exists()).toBe(false)
  })
})
