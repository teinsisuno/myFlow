<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { gitx } from '../../../wailsjs/go/models'
import { t } from '../../i18n'
import { useGitStore } from '../../stores/git'
import { useUiStore } from '../../stores/ui'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{ projectId: string }>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'close'): void
}>()

const store = useGitStore()
const ui = useUiStore()

const commitMessage = ref('')
const branchName = ref('')
const mergeBranch = ref('')
const mergeStrategy = ref('default')
const tagName = ref('')
const tagMessage = ref('')
const localNotice = ref<string | null>(null)
const confirm = ref<
  { kind: 'tag' } | { kind: 'revert'; hash: string; subject: string } | null
>(null)

watch(
  () => props.projectId,
  (pid) => {
    commitMessage.value = ''
    branchName.value = ''
    mergeBranch.value = ''
    mergeStrategy.value = 'default'
    tagName.value = ''
    tagMessage.value = ''
    localNotice.value = null
    confirm.value = null
    store.clearDiff()
    void store.load(pid, true)
  },
  { immediate: true },
)

const status = computed(() => store.status)
const isRepo = computed(() => status.value?.isRepo === true)
const canCommit = computed(
  () =>
    isRepo.value &&
    (status.value?.staged.length ?? 0) > 0 &&
    commitMessage.value.trim() !== '' &&
    store.busy === null,
)
const mergeCandidates = computed(() =>
  store.branches.filter((b) => !b.current && b.name !== status.value?.branch),
)
const hasAnyChanges = computed(() => {
  const st = status.value
  if (!st) return false
  return st.staged.length + st.unstaged.length + st.untracked.length + st.conflicts.length > 0
})

const diffLines = computed(() => {
  const text = store.diff?.text ?? ''
  if (text === '') return []
  return text.split('\n').map((line, idx) => ({ key: idx, line, cls: diffLineClass(line) }))
})

function diffLineClass(line: string): string {
  if (line.startsWith('+++') || line.startsWith('---')) return 'text-mf-muted'
  if (line.startsWith('+')) return 'text-mf-success'
  if (line.startsWith('-')) return 'text-mf-danger'
  if (line.startsWith('@@')) return 'text-mf-primary'
  if (line.startsWith('diff --git') || line.startsWith('index ')) return 'text-mf-muted'
  return 'text-mf-text'
}

function formatTime(iso: string): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  try {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date)
  } catch {
    return iso
  }
}

function shortHash(hash: string): string {
  return hash.length > 8 ? hash.slice(0, 8) : hash
}

function syncMergeTarget() {
  if (mergeBranch.value && mergeCandidates.value.some((b) => b.name === mergeBranch.value)) return
  mergeBranch.value = mergeCandidates.value[0]?.name ?? ''
}

watch(
  () => store.branches,
  () => syncMergeTarget(),
  { immediate: true },
)

async function onInit() {
  localNotice.value = null
  if (await store.initRepo()) {
    localNotice.value = t('git.initDone')
    emit('changed')
  }
}

async function onStage(path: string) {
  await store.stage([path])
}

async function onUnstage(path: string) {
  await store.unstage([path])
}

async function onDiff(path: string, staged: boolean) {
  await store.loadDiff(staged ? 'HEAD' : '', staged, path)
}

async function onCommit() {
  if (!canCommit.value) return
  localNotice.value = null
  const ok = await store.commit(commitMessage.value.trim())
  if (ok) {
    commitMessage.value = ''
    const hash = store.lastCommit?.shortHash ?? ''
    localNotice.value = t('git.commitDone', { hash })
    emit('changed')
  }
}

async function onCreateBranch() {
  const name = branchName.value.trim()
  if (!name || store.busy) return
  localNotice.value = null
  if (await store.createBranch(name)) {
    branchName.value = ''
    localNotice.value = t('git.branchCreated', { name })
    emit('changed')
  }
}

async function onCheckout(name: string) {
  if (store.busy) return
  localNotice.value = null
  if (await store.checkout(name, false)) {
    localNotice.value = t('git.branchCheckoutDone', { name })
    store.clearDiff()
    emit('changed')
  }
}

async function onMerge() {
  if (!mergeBranch.value || store.busy) return
  localNotice.value = null
  const res = await store.merge(mergeBranch.value, mergeStrategy.value)
  if (res?.merged) {
    localNotice.value = t('git.mergeDone', { branch: res.branch })
    mergeBranch.value = ''
    store.clearDiff()
    emit('changed')
  }
}

function askTag() {
  if (tagName.value.trim() === '') return
  localNotice.value = null
  confirm.value = { kind: 'tag' }
}

function askRevert(commit: gitx.Commit) {
  localNotice.value = null
  confirm.value = { kind: 'revert', hash: commit.hash, subject: commit.subject }
}

function closeConfirm() {
  if (store.busy === 'revert' || store.busy === 'tag') return
  confirm.value = null
}

async function runConfirm() {
  const current = confirm.value
  if (!current) return
  if (current.kind === 'tag') {
    const name = tagName.value.trim()
    const ok = await store.createTag(name, tagMessage.value.trim())
    if (ok) {
      tagName.value = ''
      tagMessage.value = ''
      confirm.value = null
      localNotice.value = t('git.tagDone', { name })
      emit('changed')
    }
    return
  }
  // Revert mengubah riwayat Git (L4) → butuh approval pengguna. Tutup dialog
  // dan buka Activity Panel agar pengguna dapat menyetujui/menolak; store
  // melanjutkan revert setelah keputusan masuk.
  const hash = current.hash
  confirm.value = null
  void store.revert(hash)
  ui.openActivityPanel()
  emit('close')
}
</script>

<template>
  <div data-git-panel class="flex min-w-0 flex-col gap-4">
    <p
      v-if="store.loading && !store.status"
      role="status"
      data-git-loading
      class="flex items-center gap-2 text-[12px] text-mf-muted"
    >
      <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
      {{ t('git.loading') }}
    </p>

    <div
      v-else-if="store.error"
      data-git-error
      role="alert"
      class="flex flex-wrap items-center justify-between gap-2 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
    >
      <span class="break-words">{{ t('git.loadError') }} {{ store.error }}</span>
      <button
        type="button"
        data-action="git-retry"
        class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-app"
        @click="store.refresh()"
      >
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else-if="status">
      <!-- Belum ada repositori Git di workspace -->
      <section
        v-if="!isRepo"
        data-git-not-repo
        class="flex flex-col items-start gap-2 rounded-md border border-mf-border bg-mf-app p-3"
      >
        <p class="text-[13px] font-medium text-mf-text">{{ t('git.notRepo') }}</p>
        <p class="text-[11px] text-mf-muted">{{ t('git.initHint') }}</p>
        <button
          type="button"
          data-action="git-init"
          :disabled="store.busy === 'init'"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
          @click="onInit"
        >
          <i class="bx bx-git-branch" aria-hidden="true"></i>
          {{ store.busy === 'init' ? t('common.processing') : t('git.initButton') }}
        </button>
      </section>

      <template v-else>
        <!-- Status ringkas -->
        <section
          data-git-status
          class="flex flex-wrap items-center gap-2 rounded-md border border-mf-border bg-mf-app px-3 py-2"
        >
          <span class="inline-flex items-center gap-1 font-mono text-[12px] text-mf-text">
            <i class="bx bx-git-branch text-mf-primary" aria-hidden="true"></i>
            <span data-git-branch-current>{{ status.branch || '—' }}</span>
          </span>
          <span
            data-git-clean
            class="rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
            :class="
              status.clean
                ? 'border-mf-success/50 bg-mf-success/10 text-mf-success'
                : 'border-mf-inspect/50 bg-mf-inspect/10 text-mf-inspect'
            "
          >
            {{ status.clean ? t('git.clean') : t('git.dirty') }}
          </span>
          <span v-if="status.ahead > 0" data-git-ahead class="text-[11px] text-mf-muted">
            {{ t('git.ahead', { ahead: status.ahead }) }}
          </span>
          <span v-if="status.behind > 0" data-git-behind class="text-[11px] text-mf-muted">
            {{ t('git.behind', { behind: status.behind }) }}
          </span>
          <span class="ml-auto truncate font-mono text-[10px] text-mf-muted" :title="status.workspacePath">
            {{ status.workspacePath }}
          </span>
          <button
            type="button"
            data-action="git-refresh"
            :disabled="store.loading"
            class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-surface disabled:opacity-60"
            @click="store.refresh()"
          >
            <i class="bx bx-refresh" :class="{ 'bx-spin': store.loading }" aria-hidden="true"></i>
            {{ t('git.refresh') }}
          </button>
        </section>

        <p
          v-if="localNotice"
          role="status"
          data-git-notice
          class="rounded-md border border-mf-success/40 bg-mf-success/10 px-3 py-2 text-[12px] text-mf-text"
        >
          {{ localNotice }}
        </p>
        <p
          v-if="store.actionError"
          role="alert"
          data-git-action-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
        >
          {{ store.actionError }}
        </p>
        <p
          v-if="store.waitingApproval"
          role="status"
          data-git-approval-waiting
          class="flex items-center gap-2 rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-3 py-2 text-[12px] text-mf-text"
        >
          <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
          {{ t('git.revertWaiting') }}
        </p>

        <!-- Konflik -->
        <section
          v-if="store.conflicts.length > 0 || status.conflicts.length > 0"
          data-git-conflicts
          class="flex flex-col gap-1 rounded-md border border-mf-danger/40 bg-mf-danger/10 p-3"
        >
          <h4 class="flex items-center gap-1.5 text-[12px] font-semibold text-mf-danger">
            <i class="bx bx-error-circle" aria-hidden="true"></i>
            {{ t('git.conflictsTitle') }}
          </h4>
          <p class="text-[11px] text-mf-text">{{ t('git.conflictsHint') }}</p>
          <ul class="list-disc pl-4 font-mono text-[11px] text-mf-text">
            <li v-for="file in store.conflicts.length > 0 ? store.conflicts : status.conflicts" :key="file" data-git-conflict-file>
              {{ file }}
            </li>
          </ul>
        </section>

        <!-- Perubahan -->
        <section data-git-changes class="flex flex-col gap-2 rounded-md border border-mf-border p-3">
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('git.changesTitle') }}</h4>
          <p v-if="!hasAnyChanges" data-git-no-changes class="text-[12px] text-mf-muted">
            {{ t('git.noChanges') }}
          </p>

          <div v-if="status.staged.length > 0" data-git-staged class="flex flex-col gap-1">
            <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('git.stagedTitle') }}</h5>
            <ul class="flex flex-col gap-1">
              <li
                v-for="f in status.staged"
                :key="'s-' + f.path"
                data-git-file
                :data-git-file-path="f.path"
                :data-git-file-staged="'true'"
                class="flex items-center gap-2 rounded border border-mf-border bg-mf-app px-2 py-1"
              >
                <span class="w-4 shrink-0 font-mono text-[11px] text-mf-success">{{ f.status }}</span>
                <button
                  type="button"
                  data-action="git-diff-file"
                  class="min-w-0 flex-1 truncate text-left font-mono text-[11px] text-mf-text hover:underline"
                  :title="t('git.viewDiff')"
                  @click="onDiff(f.path, true)"
                >
                  {{ f.path }}
                </button>
                <button
                  type="button"
                  data-action="git-unstage"
                  :aria-label="t('git.unstageAria', { path: f.path })"
                  :disabled="store.busy !== null"
                  class="shrink-0 rounded border border-mf-border px-1.5 py-0.5 text-[10px] font-medium text-mf-text hover:bg-mf-surface disabled:opacity-60"
                  @click="onUnstage(f.path)"
                >
                  {{ t('git.unstage') }}
                </button>
              </li>
            </ul>
          </div>

          <div v-if="status.unstaged.length > 0" data-git-unstaged class="flex flex-col gap-1">
            <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('git.unstagedTitle') }}</h5>
            <ul class="flex flex-col gap-1">
              <li
                v-for="f in status.unstaged"
                :key="'u-' + f.path"
                data-git-file
                :data-git-file-path="f.path"
                data-git-file-staged="false"
                class="flex items-center gap-2 rounded border border-mf-border bg-mf-app px-2 py-1"
              >
                <span class="w-4 shrink-0 font-mono text-[11px] text-mf-inspect">{{ f.status }}</span>
                <button
                  type="button"
                  data-action="git-diff-file"
                  class="min-w-0 flex-1 truncate text-left font-mono text-[11px] text-mf-text hover:underline"
                  :title="t('git.viewDiff')"
                  @click="onDiff(f.path, false)"
                >
                  {{ f.path }}
                </button>
                <button
                  type="button"
                  data-action="git-stage"
                  :aria-label="t('git.stageAria', { path: f.path })"
                  :disabled="store.busy !== null"
                  class="shrink-0 rounded border border-mf-border px-1.5 py-0.5 text-[10px] font-medium text-mf-text hover:bg-mf-surface disabled:opacity-60"
                  @click="onStage(f.path)"
                >
                  {{ t('git.stage') }}
                </button>
              </li>
            </ul>
          </div>

          <div v-if="status.untracked.length > 0" data-git-untracked class="flex flex-col gap-1">
            <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('git.untrackedTitle') }}</h5>
            <ul class="flex flex-col gap-1">
              <li
                v-for="path in status.untracked"
                :key="'n-' + path"
                data-git-file
                :data-git-file-path="path"
                data-git-file-staged="false"
                class="flex items-center gap-2 rounded border border-mf-border bg-mf-app px-2 py-1"
              >
                <span class="w-4 shrink-0 font-mono text-[11px] text-mf-muted">?</span>
                <span class="min-w-0 flex-1 truncate font-mono text-[11px] text-mf-text">{{ path }}</span>
                <button
                  type="button"
                  data-action="git-stage"
                  :aria-label="t('git.stageAria', { path })"
                  :disabled="store.busy !== null"
                  class="shrink-0 rounded border border-mf-border px-1.5 py-0.5 text-[10px] font-medium text-mf-text hover:bg-mf-surface disabled:opacity-60"
                  @click="onStage(path)"
                >
                  {{ t('git.stage') }}
                </button>
              </li>
            </ul>
          </div>
        </section>

        <!-- Diff viewer -->
        <section
          v-if="store.diff || store.diffLoading || store.diffError"
          data-git-diff
          class="flex flex-col gap-1.5 rounded-md border border-mf-border p-3"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h4 class="text-[12px] font-semibold text-mf-text">
              {{ t('git.diffTitle') }}
              <span v-if="store.diff" class="font-mono text-[11px] text-mf-muted">
                · {{ store.diff.staged ? t('git.diffStaged') : t('git.diffWorking') }}
                · {{ store.diff.path || '—' }}
              </span>
            </h4>
            <button
              type="button"
              data-action="git-diff-clear"
              class="rounded border border-mf-border px-2 py-0.5 text-[10px] font-medium text-mf-text hover:bg-mf-app"
              @click="store.clearDiff()"
            >
              {{ t('common.close') }}
            </button>
          </div>
          <p v-if="store.diffLoading" role="status" class="flex items-center gap-2 text-[11px] text-mf-muted">
            <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
            {{ t('common.loading') }}
          </p>
          <p v-else-if="store.diffError" role="alert" class="text-[11px] text-mf-danger">{{ store.diffError }}</p>
          <p v-else-if="store.diff && store.diff.text === ''" class="text-[11px] text-mf-muted">
            {{ t('git.diffEmpty') }}
          </p>
          <template v-else-if="store.diff">
            <p v-if="store.diff.truncated" class="text-[11px] text-mf-inspect">{{ t('git.diffTruncated') }}</p>
            <pre
              data-git-diff-content
              class="max-h-64 overflow-auto rounded bg-mf-app p-2 font-mono text-[11px] leading-4"
            ><span v-for="l in diffLines" :key="l.key" :class="l.cls">{{ l.line }}{{ '\n' }}</span></pre>
          </template>
        </section>

        <!-- Commit -->
        <section data-git-commit class="flex flex-col gap-1.5 rounded-md border border-mf-border p-3">
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('git.commitTitle') }}</h4>
          <label for="git-commit-message" class="text-[11px] font-medium text-mf-muted">
            {{ t('git.commitMessageLabel') }}
          </label>
          <textarea
            id="git-commit-message"
            v-model="commitMessage"
            rows="2"
            maxlength="5000"
            :placeholder="t('git.commitMessagePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-2.5 py-2 text-[12px] text-mf-text"
          ></textarea>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              data-action="git-commit"
              :disabled="!canCommit"
              class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
              @click="onCommit"
            >
              <i class="bx bx-check" aria-hidden="true"></i>
              {{ store.busy === 'commit' ? t('git.committing') : t('git.commitButton') }}
            </button>
            <span v-if="status.staged.length === 0" class="text-[11px] text-mf-muted">
              {{ t('git.commitNeedsStaged') }}
            </span>
          </div>
        </section>

        <!-- Branch & merge -->
        <section data-git-branches class="flex flex-col gap-2 rounded-md border border-mf-border p-3">
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('git.branchesTitle') }}</h4>
          <ul class="flex flex-wrap gap-1.5">
            <li
              v-for="b in store.branches"
              :key="b.name"
              :data-git-branch="b.name"
              :data-git-is-current="b.current ? 'true' : 'false'"
              class="inline-flex items-center gap-1.5 rounded-md border px-2 py-1"
              :class="b.current ? 'border-mf-primary bg-mf-primary/10' : 'border-mf-border bg-mf-app'"
            >
              <span class="font-mono text-[11px] text-mf-text">{{ b.name }}</span>
              <span v-if="b.current" class="text-[10px] text-mf-primary">({{ t('git.current') }})</span>
              <button
                v-else
                type="button"
                data-action="git-checkout"
                :disabled="store.busy !== null"
                class="rounded border border-mf-border px-1.5 py-0.5 text-[10px] font-medium text-mf-text hover:bg-mf-surface disabled:opacity-60"
                @click="onCheckout(b.name)"
              >
                {{ t('git.checkout') }}
              </button>
            </li>
          </ul>

          <div class="flex flex-wrap items-end gap-2">
            <div class="flex min-w-[200px] flex-1 flex-col gap-1">
              <label for="git-branch-name" class="text-[11px] font-medium text-mf-muted">
                {{ t('git.createBranchLabel') }}
              </label>
              <input
                id="git-branch-name"
                v-model="branchName"
                type="text"
                maxlength="200"
                :placeholder="t('git.createBranchPlaceholder')"
                class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[12px] text-mf-text"
              />
            </div>
            <button
              type="button"
              data-action="git-branch-create"
              :disabled="store.busy !== null || branchName.trim() === ''"
              class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
              @click="onCreateBranch"
            >
              {{ t('git.createBranch') }}
            </button>
          </div>

          <div class="flex flex-wrap items-end gap-2 border-t border-mf-border pt-2">
            <div class="flex min-w-[160px] flex-1 flex-col gap-1">
              <label for="git-merge-branch" class="text-[11px] font-medium text-mf-muted">
                {{ t('git.mergeTargetLabel') }}
              </label>
              <select
                id="git-merge-branch"
                v-model="mergeBranch"
                class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[12px] text-mf-text"
              >
                <option v-if="mergeCandidates.length === 0" value="">—</option>
                <option v-for="b in mergeCandidates" :key="b.name" :value="b.name">{{ b.name }}</option>
              </select>
            </div>
            <div class="flex flex-col gap-1">
              <label for="git-merge-strategy" class="text-[11px] font-medium text-mf-muted">
                {{ t('git.mergeStrategyLabel') }}
              </label>
              <select
                id="git-merge-strategy"
                v-model="mergeStrategy"
                class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
              >
                <option value="default">{{ t('git.strategyDefault') }}</option>
                <option value="no_ff">{{ t('git.strategyNoFf') }}</option>
                <option value="ff_only">{{ t('git.strategyFfOnly') }}</option>
              </select>
            </div>
            <button
              type="button"
              data-action="git-merge"
              :disabled="store.busy !== null || mergeBranch === ''"
              class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
              @click="onMerge"
            >
              {{ store.busy === 'merge' ? t('git.merging') : t('git.mergeButton') }}
            </button>
          </div>
          <div
            v-if="store.lastMerge"
            data-git-merge-result
            class="rounded-md border px-2.5 py-1.5 text-[11px]"
            :class="
              store.lastMerge.conflicted
                ? 'border-mf-danger/40 bg-mf-danger/10 text-mf-danger'
                : 'border-mf-success/40 bg-mf-success/10 text-mf-text'
            "
          >
            <template v-if="store.lastMerge.conflicted">
              {{ t('git.mergeConflict', { files: store.lastMerge.conflicts.join(', ') }) }}
            </template>
            <template v-else>{{ t('git.mergeDone', { branch: store.lastMerge.branch }) }}</template>
          </div>
        </section>

        <!-- Tag -->
        <section data-git-tag class="flex flex-col gap-2 rounded-md border border-mf-border p-3">
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('git.tagTitle') }}</h4>
          <div class="flex flex-wrap items-end gap-2">
            <div class="flex min-w-[140px] flex-1 flex-col gap-1">
              <label for="git-tag-name" class="text-[11px] font-medium text-mf-muted">
                {{ t('git.tagNameLabel') }}
              </label>
              <input
                id="git-tag-name"
                v-model="tagName"
                type="text"
                maxlength="200"
                :placeholder="t('git.tagNamePlaceholder')"
                class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[12px] text-mf-text"
              />
            </div>
            <div class="flex min-w-[180px] flex-1 flex-col gap-1">
              <label for="git-tag-message" class="text-[11px] font-medium text-mf-muted">
                {{ t('git.tagMessageLabel') }}
              </label>
              <input
                id="git-tag-message"
                v-model="tagMessage"
                type="text"
                maxlength="2000"
                :placeholder="t('git.tagMessagePlaceholder')"
                class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
              />
            </div>
            <button
              type="button"
              data-action="git-tag-create"
              :disabled="store.busy !== null || tagName.trim() === ''"
              class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
              @click="askTag"
            >
              {{ t('git.tagButton') }}
            </button>
          </div>
        </section>

        <!-- Riwayat commit -->
        <section data-git-history class="flex flex-col gap-2 rounded-md border border-mf-border p-3">
          <div class="flex items-center justify-between gap-2">
            <h4 class="text-[12px] font-semibold text-mf-text">{{ t('git.historyTitle') }}</h4>
            <span class="font-mono text-[11px] text-mf-muted">{{ store.commits.length }}</span>
          </div>
          <p v-if="store.commits.length === 0" data-git-history-empty class="text-[12px] text-mf-muted">
            {{ t('git.historyEmpty') }}
          </p>
          <ul v-else class="flex flex-col divide-y divide-mf-border">
            <li
              v-for="c in store.commits"
              :key="c.hash"
              data-git-commit-item
              :data-git-commit-hash="c.hash"
              class="flex flex-wrap items-center gap-2 py-2"
            >
              <div class="min-w-0 flex-1">
                <p class="break-words text-[12px] font-medium text-mf-text">{{ c.subject }}</p>
                <p class="font-mono text-[10px] text-mf-muted">
                  {{ shortHash(c.hash) }} · {{ c.author }} · {{ formatTime(c.date) }}
                </p>
                <p
                  v-if="store.lastRevert && store.lastRevert.conflicted && store.lastRevert.revertedHash === c.hash"
                  data-git-revert-conflict
                  class="mt-1 text-[11px] text-mf-danger"
                >
                  {{ t('git.revertConflicted', { files: store.lastRevert.conflicts.join(', ') }) }}
                </p>
              </div>
              <button
                type="button"
                data-action="git-revert"
                :disabled="store.busy !== null"
                class="shrink-0 rounded-md border border-mf-danger/50 px-2 py-0.5 text-[11px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-60"
                @click="askRevert(c)"
              >
                {{ t('git.revert') }}
              </button>
            </li>
          </ul>
        </section>
      </template>
    </template>

    <ModalDialog
      v-if="confirm"
      :title="confirm.kind === 'tag' ? t('git.tagConfirmTitle') : t('git.revertConfirmTitle')"
      @close="closeConfirm"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">
          {{
            confirm.kind === 'tag'
              ? t('git.tagConfirmBody', { name: tagName.trim() })
              : t('git.revertConfirmBody', {
                  hash: shortHash(confirm.hash),
                  subject: confirm.subject.slice(0, 80),
                })
          }}
        </p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="git-confirm-cancel"
            :disabled="store.busy !== null"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-60"
            @click="closeConfirm"
          >
            {{ t('git.cancel') }}
          </button>
          <button
            type="button"
            data-action="git-confirm-submit"
            :disabled="store.busy !== null"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="runConfirm"
          >
            {{ t('git.confirm') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </div>
</template>
