import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  GitBranchCreate,
  GitBranches,
  GitCheckout,
  GitCommit,
  GitCommits,
  GitConflicts,
  GitDetect,
  GitDiff,
  GitInit,
  GitMerge,
  GitRevert,
  GitStage,
  GitTagCreate,
  GitUnstage,
} from '../../../wailsjs/go/main/App'
import type { gitx } from '../../../wailsjs/go/models'
import GitPanel from './GitPanel.vue'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  GitBranchCreate: vi.fn(),
  GitBranches: vi.fn(),
  GitCheckout: vi.fn(),
  GitCommit: vi.fn(),
  GitCommits: vi.fn(),
  GitConflicts: vi.fn(),
  GitDetect: vi.fn(),
  GitDiff: vi.fn(),
  GitInit: vi.fn(),
  GitMerge: vi.fn(),
  GitRevert: vi.fn(),
  GitStage: vi.fn(),
  GitTagCreate: vi.fn(),
  GitUnstage: vi.fn(),
  GitStatus: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedDetect = vi.mocked(GitDetect)
const mockedBranches = vi.mocked(GitBranches)
const mockedCommits = vi.mocked(GitCommits)
const mockedConflicts = vi.mocked(GitConflicts)
const mockedDiff = vi.mocked(GitDiff)
const mockedStage = vi.mocked(GitStage)
const mockedUnstage = vi.mocked(GitUnstage)
const mockedCommit = vi.mocked(GitCommit)
const mockedInit = vi.mocked(GitInit)
const mockedBranchCreate = vi.mocked(GitBranchCreate)
const mockedCheckout = vi.mocked(GitCheckout)
const mockedMerge = vi.mocked(GitMerge)
const mockedRevert = vi.mocked(GitRevert)
const mockedTagCreate = vi.mocked(GitTagCreate)

const NOW = '2026-12-25T10:00:00Z'
const COMMIT_HASH = 'a'.repeat(40)

function repoStatus(over: Partial<Record<string, unknown>> = {}): gitx.RepoStatus {
  return {
    projectId: 'p1',
    workspacePath: 'C:/workspace',
    isNetwork: false,
    isRepo: true,
    branch: 'main',
    hasCommits: true,
    clean: false,
    ahead: 0,
    behind: 0,
    staged: [{ path: 'src/a.ts', status: 'M' }],
    unstaged: [{ path: 'src/b.ts', status: 'M' }],
    untracked: ['baru.txt'],
    conflicts: [],
    ...over,
  } as unknown as gitx.RepoStatus
}

function commitRow(over: Partial<Record<string, unknown>> = {}): gitx.Commit {
  return {
    hash: COMMIT_HASH,
    shortHash: 'aaaaaaa',
    author: 'Tester',
    email: 'tester@example.com',
    date: NOW,
    subject: 'commit awal',
    ...over,
  } as unknown as gitx.Commit
}

function mountPanel() {
  return mount(GitPanel, { props: { projectId: 'p1' } })
}

describe('GitPanel', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setI18nLocale('id')
    mockedDetect.mockReset().mockResolvedValue(repoStatus())
    mockedBranches.mockReset().mockResolvedValue([
      { name: 'main', current: true, commit: COMMIT_HASH },
      { name: 'fitur', current: false, commit: COMMIT_HASH },
    ] as unknown as gitx.Branch[])
    mockedCommits.mockReset().mockResolvedValue([commitRow()])
    mockedConflicts.mockReset().mockResolvedValue([])
    mockedDiff.mockReset().mockResolvedValue({
      staged: true,
      ref: 'HEAD',
      path: 'src/a.ts',
      text: 'diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1 +1 @@\n-old\n+new\n',
      truncated: false,
    } as unknown as gitx.DiffResult)
    mockedStage.mockReset().mockResolvedValue(repoStatus({ untracked: [] }))
    mockedUnstage.mockReset().mockResolvedValue(repoStatus({ staged: [], unstaged: [{ path: 'src/a.ts', status: 'M' }] }))
    mockedCommit.mockReset().mockResolvedValue({
      hash: 'b'.repeat(40), shortHash: 'bbbbbbb', branch: 'main', subject: 'fitur baru',
    } as unknown as gitx.CommitResult)
    mockedInit.mockReset().mockResolvedValue(repoStatus({ clean: true, staged: [], unstaged: [], untracked: [] }))
    mockedBranchCreate.mockReset().mockResolvedValue({ name: 'fitur/baru', current: false, commit: COMMIT_HASH } as unknown as gitx.Branch)
    mockedCheckout.mockReset().mockResolvedValue(repoStatus({ branch: 'fitur', clean: true, staged: [], unstaged: [], untracked: [] }))
    mockedMerge.mockReset().mockResolvedValue({
      branch: 'fitur', strategy: 'default', merged: false, conflicted: true, conflicts: ['base.txt'], commit: '',
    } as unknown as gitx.MergeResult)
    mockedRevert.mockReset().mockResolvedValue({
      revertedHash: COMMIT_HASH, newHead: 'c'.repeat(40), summary: 'Revert', conflicted: false, conflicts: [],
    } as unknown as gitx.RevertResult)
    mockedTagCreate.mockReset().mockResolvedValue({ name: 'v1.0', message: 'rilis', commit: COMMIT_HASH } as unknown as gitx.Tag)
  })

  afterEach(() => setI18nLocale('id'))

  it('belum repo: menampilkan state dan tombol inisialisasi memanggil GitInit', async () => {
    mockedDetect
      .mockResolvedValueOnce(repoStatus({ isRepo: false, clean: true, branch: '', staged: [], unstaged: [], untracked: [] }))
      .mockResolvedValue(repoStatus({ clean: true, staged: [], unstaged: [], untracked: [] }))
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.find('[data-git-not-repo]').exists()).toBe(true)
    expect(wrapper.find('[data-git-not-repo]').text()).toContain(id.git.notRepo)

    await wrapper.find('[data-action="git-init"]').trigger('click')
    await flushPromises()
    expect(mockedInit).toHaveBeenCalledWith('p1')
    expect(wrapper.find('[data-git-status]').exists()).toBe(true)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('menampilkan status, daftar perubahan, dan diff viewer berwarna', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.find('[data-git-branch-current]').text()).toBe('main')
    expect(wrapper.find('[data-git-clean]').text()).toBe(id.git.dirty)
    expect(wrapper.find('[data-git-staged] [data-git-file-path="src/a.ts"]').exists()).toBe(true)
    expect(wrapper.find('[data-git-unstaged] [data-git-file-path="src/b.ts"]').exists()).toBe(true)
    expect(wrapper.find('[data-git-untracked]').text()).toContain('baru.txt')

    await wrapper.find('[data-git-staged] [data-action="git-diff-file"]').trigger('click')
    await flushPromises()
    expect(mockedDiff).toHaveBeenCalledWith('p1', 'HEAD', true, 'src/a.ts')
    const content = wrapper.find('[data-git-diff-content]')
    expect(content.text()).toContain('-old')
    expect(content.text()).toContain('+new')
    expect(content.find('.text-mf-success').exists()).toBe(true)
    expect(content.find('.text-mf-danger').exists()).toBe(true)

    await wrapper.find('[data-git-untracked] [data-action="git-stage"]').trigger('click')
    await flushPromises()
    expect(mockedStage).toHaveBeenCalledWith('p1', ['baru.txt'])
    await wrapper.find('[data-git-staged] [data-action="git-unstage"]').trigger('click')
    await flushPromises()
    expect(mockedUnstage).toHaveBeenCalledWith('p1', ['src/a.ts'])
  })

  it('menampilkan panel konflik dan tidak pernah auto-resolve', async () => {
    mockedDetect.mockResolvedValue(repoStatus({ conflicts: ['base.txt'], clean: false }))
    mockedConflicts.mockResolvedValue(['base.txt'])
    const wrapper = mountPanel()
    await flushPromises()
    const panel = wrapper.find('[data-git-conflicts]')
    expect(panel.exists()).toBe(true)
    expect(panel.text()).toContain('base.txt')
    expect(panel.text()).toContain(id.git.conflictsHint)
  })

  it('commit nonaktif sampai ada staged + pesan, lalu memanggil GitCommit', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    const btn = wrapper.find('[data-action="git-commit"]')
    expect(btn.attributes('disabled')).toBeDefined()
    await wrapper.find('#git-commit-message').setValue('  fitur baru  ')
    await flushPromises()
    expect(btn.attributes('disabled')).toBeUndefined()
    await btn.trigger('click')
    await flushPromises()
    expect(mockedCommit).toHaveBeenCalledWith('p1', 'fitur baru')
    expect((wrapper.find('#git-commit-message').element as HTMLTextAreaElement).value).toBe('')
    expect(wrapper.find('[data-git-notice]').text()).toContain('bbbbbbb')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('membuat branch, checkout, dan merge konflik menampilkan daftar file', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.find('#git-branch-name').setValue('fitur/baru')
    await wrapper.find('[data-action="git-branch-create"]').trigger('click')
    await flushPromises()
    expect(mockedBranchCreate).toHaveBeenCalledWith('p1', 'fitur/baru')

    await wrapper.find('[data-git-branch="fitur"] [data-action="git-checkout"]').trigger('click')
    await flushPromises()
    expect(mockedCheckout).toHaveBeenCalledWith('p1', 'fitur', false)

    await wrapper.find('#git-merge-branch').setValue('fitur')
    await wrapper.find('[data-action="git-merge"]').trigger('click')
    await flushPromises()
    expect(mockedMerge).toHaveBeenCalledWith('p1', 'fitur', 'default')
    expect(wrapper.find('[data-git-merge-result]').text()).toContain('base.txt')
  })

  it('revert meminta konfirmasi lalu menutup dialog & membuka Activity Panel; tag juga terkonfirmasi', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('[data-action="git-revert"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.text()).toContain(id.git.revertConfirmTitle)
    expect(dialog.text()).toContain('commit awal')
    await dialog.find('[data-action="git-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mockedRevert).toHaveBeenCalledWith('p1', COMMIT_HASH)
    expect(wrapper.emitted('close')).toHaveLength(1)

    await wrapper.find('#git-tag-name').setValue('v1.0')
    await wrapper.find('#git-tag-message').setValue('rilis')
    await wrapper.find('[data-action="git-tag-create"]').trigger('click')
    const tagDialog = wrapper.find('[role="dialog"]')
    expect(tagDialog.text()).toContain(id.git.tagConfirmTitle)
    await tagDialog.find('[data-action="git-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mockedTagCreate).toHaveBeenCalledWith('p1', 'v1.0', 'rilis')
    expect(wrapper.find('[data-git-notice]').text()).toContain('v1.0')
  })

  it('error aksi (mis. checkout dirty) ditampilkan dari backend', async () => {
    mockedCheckout.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-GIT-DIRTY', message: 'Working tree memiliki perubahan pengguna yang belum di-commit.' }),
    )
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.find('[data-git-branch="fitur"] [data-action="git-checkout"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-git-action-error]').text()).toContain('perubahan pengguna')
  })
})
