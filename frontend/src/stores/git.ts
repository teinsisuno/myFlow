import { defineStore } from 'pinia'
import { ref } from 'vue'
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
} from '../../wailsjs/go/main/App'
import type { gitx } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

export const useGitStore = defineStore('git', () => {
  const projectId = ref<string | null>(null)
  const status = ref<gitx.RepoStatus | null>(null)
  const branches = ref<gitx.Branch[]>([])
  const commits = ref<gitx.Commit[]>([])
  const conflicts = ref<string[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref<string | null>(null)
  const actionError = ref<string | null>(null)
  const busy = ref<string | null>(null)

  const diff = ref<gitx.DiffResult | null>(null)
  const diffLoading = ref(false)
  const diffError = ref<string | null>(null)

  const lastCommit = ref<gitx.CommitResult | null>(null)
  const lastMerge = ref<gitx.MergeResult | null>(null)
  const lastTag = ref<gitx.Tag | null>(null)
  const lastRevert = ref<gitx.RevertResult | null>(null)
  const waitingApproval = ref(false)

  let loadSeq = 0
  let diffSeq = 0

  function resetTransient(): void {
    actionError.value = null
    diff.value = null
    diffLoading.value = false
    diffError.value = null
    lastCommit.value = null
    lastMerge.value = null
    lastTag.value = null
    lastRevert.value = null
    waitingApproval.value = false
    busy.value = null
  }

  async function load(pid: string | null, force = false): Promise<void> {
    if (!pid) {
      loadSeq++
      diffSeq++
      projectId.value = null
      status.value = null
      branches.value = []
      commits.value = []
      conflicts.value = []
      loading.value = false
      loaded.value = false
      error.value = null
      resetTransient()
      return
    }
    if (pid === projectId.value && loaded.value && !force) return
    const token = ++loadSeq
    const switched = projectId.value !== pid
    projectId.value = pid
    if (switched) {
      status.value = null
      branches.value = []
      commits.value = []
      conflicts.value = []
      resetTransient()
    }
    loading.value = true
    error.value = null
    try {
      const st = await call(GitDetect, pid)
      if (token !== loadSeq || projectId.value !== pid) return
      status.value = st
      if (st.isRepo) {
        const [br, cm, cf] = await Promise.all([
          call(GitBranches, pid),
          call(GitCommits, pid, 50, ''),
          call(GitConflicts, pid),
        ])
        if (token !== loadSeq || projectId.value !== pid) return
        branches.value = Array.isArray(br) ? br : []
        commits.value = Array.isArray(cm) ? cm : []
        conflicts.value = Array.isArray(cf) ? cf : []
      } else {
        branches.value = []
        commits.value = []
        conflicts.value = []
      }
      loaded.value = true
    } catch (e) {
      if (token !== loadSeq || projectId.value !== pid) return
      status.value = null
      error.value = toApiError(e).message
      loaded.value = false
    } finally {
      if (token === loadSeq && projectId.value === pid) loading.value = false
    }
  }

  async function refresh(): Promise<void> {
    if (projectId.value) await load(projectId.value, true)
  }

  async function runAction<T>(key: string, fn: (pid: string) => Promise<T>): Promise<T | null> {
    const pid = projectId.value
    if (!pid || busy.value) return null
    busy.value = key
    actionError.value = null
    try {
      return await fn(pid)
    } catch (e) {
      if (projectId.value === pid) actionError.value = toApiError(e).message
      return null
    } finally {
      if (busy.value === key) busy.value = null
    }
  }

  async function reloadAfterChange(pid: string): Promise<void> {
    if (projectId.value === pid) await load(pid, true)
  }

  async function initRepo(): Promise<boolean> {
    const res = await runAction('init', (pid) => call(GitInit, pid))
    if (!res) return false
    const pid = projectId.value
    if (pid) await reloadAfterChange(pid)
    return true
  }

  async function stage(paths: string[]): Promise<boolean> {
    const pid = projectId.value
    const res = await runAction('stage', (p) => call(GitStage, p, paths))
    if (!res) return false
    if (projectId.value === pid || pid === null) status.value = res
    return true
  }

  async function unstage(paths: string[]): Promise<boolean> {
    const pid = projectId.value
    const res = await runAction('unstage', (p) => call(GitUnstage, p, paths))
    if (!res) return false
    if (projectId.value === pid || pid === null) status.value = res
    return true
  }

  async function loadDiff(ref: string, staged: boolean, path: string): Promise<void> {
    const pid = projectId.value
    if (!pid) return
    const token = ++diffSeq
    diffLoading.value = true
    diffError.value = null
    try {
      const res = await call(GitDiff, pid, ref, staged, path)
      if (token !== diffSeq || projectId.value !== pid) return
      diff.value = res
    } catch (e) {
      if (token !== diffSeq || projectId.value !== pid) return
      diff.value = null
      diffError.value = toApiError(e).message
    } finally {
      if (token === diffSeq) diffLoading.value = false
    }
  }

  function clearDiff(): void {
    diffSeq++
    diff.value = null
    diffError.value = null
    diffLoading.value = false
  }

  async function commit(message: string): Promise<boolean> {
    lastCommit.value = null
    const pid = projectId.value
    const res = await runAction('commit', (p) => call(GitCommit, p, message))
    if (!res) return false
    if (pid && projectId.value === pid) {
      lastCommit.value = res
      await reloadAfterChange(pid)
    }
    return true
  }

  async function createBranch(name: string): Promise<boolean> {
    const res = await runAction('branch', (p) => call(GitBranchCreate, p, name))
    if (!res) return false
    const pid = projectId.value
    if (pid) await reloadAfterChange(pid)
    return true
  }

  async function checkout(name: string, force = false): Promise<boolean> {
    const st = await runAction('checkout', (p) => call(GitCheckout, p, name, force))
    if (!st) return false
    const pid = projectId.value
    if (pid) await reloadAfterChange(pid)
    return true
  }

  async function createTag(name: string, message: string): Promise<boolean> {
    lastTag.value = null
    const tag = await runAction('tag', (p) => call(GitTagCreate, p, name, message))
    if (!tag) return false
    lastTag.value = tag
    const pid = projectId.value
    if (pid) await reloadAfterChange(pid)
    return true
  }

  async function merge(branch: string, strategy: string): Promise<gitx.MergeResult | null> {
    lastMerge.value = null
    const pid = projectId.value
    const res = await runAction('merge', (p) => call(GitMerge, p, branch, strategy))
    if (!res) return null
    if (pid && projectId.value === pid) {
      lastMerge.value = res
      await reloadAfterChange(pid)
    }
    return res
  }

  async function revert(hash: string): Promise<gitx.RevertResult | null> {
    const pid = projectId.value
    if (!pid || busy.value) return null
    busy.value = 'revert'
    actionError.value = null
    lastRevert.value = null
    waitingApproval.value = true
    try {
      const res = await call(GitRevert, pid, hash)
      if (projectId.value !== pid) return res
      lastRevert.value = res
      await reloadAfterChange(pid)
      return res
    } catch (e) {
      if (projectId.value === pid) actionError.value = toApiError(e).message
      return null
    } finally {
      if (projectId.value === pid) waitingApproval.value = false
      if (busy.value === 'revert') busy.value = null
    }
  }

  function reset(): void {
    loadSeq++
    diffSeq++
    projectId.value = null
    status.value = null
    branches.value = []
    commits.value = []
    conflicts.value = []
    loading.value = false
    loaded.value = false
    error.value = null
    resetTransient()
  }

  return {
    projectId,
    status,
    branches,
    commits,
    conflicts,
    loading,
    loaded,
    error,
    actionError,
    busy,
    diff,
    diffLoading,
    diffError,
    lastCommit,
    lastMerge,
    lastTag,
    lastRevert,
    waitingApproval,
    load,
    refresh,
    initRepo,
    stage,
    unstage,
    loadDiff,
    clearDiff,
    commit,
    createBranch,
    checkout,
    createTag,
    merge,
    revert,
    reset,
  }
})
