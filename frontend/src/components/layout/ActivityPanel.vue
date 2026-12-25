<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { permissions, tasks } from '../../../wailsjs/go/models'
import { t } from '../../i18n'
import { useProjectStore } from '../../stores/project'
import { useTasksStore } from '../../stores/tasks'
import { useUiStore } from '../../stores/ui'
import EmptyState from '../common/EmptyState.vue'
import ModalDialog from '../common/ModalDialog.vue'

type PanelTab = 'tasks' | 'approvals'

interface ApprovalConfirmState {
  approval: permissions.Approval
  approve: boolean
}

const ui = useUiStore()
const projectStore = useProjectStore()
const tasksStore = useTasksStore()
const activeTab = ref<PanelTab>('tasks')
const closeButton = ref<HTMLButtonElement | null>(null)
const approvalConfirm = ref<ApprovalConfirmState | null>(null)
const approvalNote = ref('')

const activeProjectId = computed(() => projectStore.activeProject?.id ?? null)

const STATUS_LABEL_KEYS: Record<string, string> = {
  queued: 'activity.statusQueued',
  running: 'activity.statusRunning',
  waiting_approval: 'activity.statusWaitingApproval',
  completed: 'activity.statusCompleted',
  failed: 'activity.statusFailed',
  cancelled: 'activity.statusCancelled',
  interrupted: 'activity.statusInterrupted',
  pending: 'activity.approvalPending',
  approved: 'activity.approvalApproved',
  denied: 'activity.approvalDenied',
  expired: 'activity.approvalExpired',
}

const LEVEL_LABEL_KEYS: Record<string, string> = {
  L1_READ: 'activity.levelL1',
  L2_WRITE: 'activity.levelL2',
  L3_EXECUTE: 'activity.levelL3',
  L4_PROTECTED: 'activity.levelL4',
}

function statusLabel(status: string): string {
  const key = STATUS_LABEL_KEYS[status]
  return key ? t(key) : status
}

function statusClass(status: string): string {
  switch (status) {
    case 'queued':
      return 'bg-mf-app text-mf-muted'
    case 'running':
      return 'bg-mf-primary/15 text-mf-primary'
    case 'waiting_approval':
    case 'pending':
      return 'bg-mf-inspect/15 text-mf-inspect'
    case 'completed':
    case 'approved':
      return 'bg-mf-success/15 text-mf-success'
    case 'failed':
    case 'denied':
      return 'bg-mf-danger/15 text-mf-danger'
    case 'cancelled':
    case 'interrupted':
    case 'expired':
      return 'bg-mf-app text-mf-inspect'
    default:
      return 'bg-mf-app text-mf-muted'
  }
}

function levelLabel(level: string): string {
  const key = LEVEL_LABEL_KEYS[level]
  return key ? t(key) : level
}

function levelClass(level: string): string {
  if (level === 'L4_PROTECTED') return 'bg-mf-danger/15 text-mf-danger'
  if (level === 'L3_EXECUTE') return 'bg-mf-inspect/15 text-mf-inspect'
  return 'bg-mf-primary/15 text-mf-primary'
}

function formatTime(iso: string): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  try {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'short' }).format(date)
  } catch {
    return iso
  }
}

function taskSummary(task: tasks.Task): string {
  if (task.finalSummary) return task.finalSummary
  if (task.error && typeof task.error.message === 'string') return task.error.message
  return task.inputSummary || task.instruction
}

function canCancel(status: string): boolean {
  return status === 'queued' || status === 'running'
}

function actionDetail(approval: permissions.Approval): string {
  try {
    return JSON.stringify(approval.action ?? { type: approval.actionType, target: approval.target }, null, 2)
  } catch {
    return '{}'
  }
}

function askCancelTask(taskId: string) {
  void tasksStore.cancelTask(taskId)
}

function openApprovalConfirm(approval: permissions.Approval, approve: boolean) {
  approvalNote.value = ''
  approvalConfirm.value = { approval, approve }
}

const confirmTitle = computed(() =>
  approvalConfirm.value?.approve ? t('activity.approveTitle') : t('activity.denyTitle'),
)
const confirmBody = computed(() => {
  const c = approvalConfirm.value
  if (!c) return ''
  const key = c.approve ? 'activity.approveConfirm' : 'activity.denyConfirm'
  return t(key, {
    action: c.approval.actionType,
    target: c.approval.target || '-',
  })
})
const confirmButtonLabel = computed(() => {
  if (tasksStore.decidingId) return t('activity.deciding')
  return approvalConfirm.value?.approve ? t('activity.confirmApproveButton') : t('activity.confirmDenyButton')
})

async function submitApprovalDecision() {
  const c = approvalConfirm.value
  if (!c || tasksStore.decidingId) return
  const ok = await tasksStore.decideApproval(c.approval.id, c.approve, approvalNote.value.trim())
  if (ok) approvalConfirm.value = null
}

function retryLoad() {
  if (activeProjectId.value) void tasksStore.loadProject(activeProjectId.value)
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    if (approvalConfirm.value) {
      approvalConfirm.value = null
      return
    }
    ui.closeActivityPanel()
  }
}

watch(
  activeProjectId,
  (id) => {
    approvalConfirm.value = null
    approvalNote.value = ''
    if (id !== tasksStore.currentProjectId) void tasksStore.loadProject(id)
  },
  { immediate: true },
)

onMounted(async () => {
  document.addEventListener('keydown', onKeydown)
  await nextTick()
  closeButton.value?.focus()
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div class="fixed inset-0 z-30 bg-black/40" aria-hidden="true" @click="ui.closeActivityPanel()"></div>
  <aside
    id="activity-panel"
    role="dialog"
    aria-modal="true"
    :aria-label="t('activity.title')"
    class="fixed inset-y-0 right-0 z-40 flex w-[var(--mf-drawer-width)] max-w-full flex-col border-l border-mf-border bg-mf-surface shadow-xl"
  >
    <header class="flex h-[var(--mf-header-height)] shrink-0 items-center justify-between border-b border-mf-border px-4">
      <h2 class="text-[15px] font-semibold text-mf-text">{{ t('activity.title') }}</h2>
      <button
        ref="closeButton"
        type="button"
        class="inline-flex h-8 w-8 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :aria-label="t('activity.close')"
        :title="t('activity.close')"
        @click="ui.closeActivityPanel()"
      >
        <i class="bx bx-x text-xl" aria-hidden="true"></i>
      </button>
    </header>

    <div
      role="tablist"
      :aria-label="t('activity.tabsLabel')"
      class="flex shrink-0 gap-1 border-b border-mf-border px-3 pt-1"
    >
      <button
        id="activity-tab-tasks"
        type="button"
        role="tab"
        :aria-selected="activeTab === 'tasks' ? 'true' : 'false'"
        aria-controls="activity-panel-tasks"
        class="border-b-2 px-2.5 py-2 text-[13px] transition-colors"
        :class="
          activeTab === 'tasks'
            ? 'border-mf-primary font-medium text-mf-primary'
            : 'border-transparent text-mf-muted hover:text-mf-text'
        "
        @click="activeTab = 'tasks'"
      >
        {{ t('activity.tabTasks') }}
      </button>
      <button
        id="activity-tab-approvals"
        type="button"
        role="tab"
        :aria-selected="activeTab === 'approvals' ? 'true' : 'false'"
        aria-controls="activity-panel-approvals"
        class="relative border-b-2 px-2.5 py-2 text-[13px] transition-colors"
        :class="
          activeTab === 'approvals'
            ? 'border-mf-primary font-medium text-mf-primary'
            : 'border-transparent text-mf-muted hover:text-mf-text'
        "
        @click="activeTab = 'approvals'"
      >
        {{ t('activity.tabApprovals') }}
        <span
          v-if="tasksStore.pendingCount > 0"
          data-approval-badge
          class="ml-1 inline-flex min-w-4 items-center justify-center rounded-full bg-mf-danger px-1 text-[10px] font-semibold leading-4 text-white"
        >
          {{ tasksStore.pendingCount }}
        </span>
      </button>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto p-4">
      <p v-if="tasksStore.loading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
        {{ t('activity.loading') }}
      </p>

      <div
        v-else-if="tasksStore.error"
        class="rounded-lg border border-mf-danger/40 bg-mf-surface p-4"
        role="alert"
      >
        <p class="text-[13px] font-medium text-mf-danger">{{ t('activity.loadError') }}</p>
        <p class="mt-1 break-words text-[13px] text-mf-text">{{ tasksStore.error }}</p>
        <button
          type="button"
          data-action="activity-retry"
          class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
          @click="retryLoad"
        >
          <i class="bx bx-refresh" aria-hidden="true"></i>
          {{ t('common.retry') }}
        </button>
      </div>

      <template v-else>
        <p
          v-if="tasksStore.actionError"
          role="alert"
          class="mb-3 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
        >
          {{ tasksStore.actionError }}
        </p>

        <div
          v-if="activeTab === 'tasks'"
          id="activity-panel-tasks"
          role="tabpanel"
          aria-labelledby="activity-tab-tasks"
        >
          <EmptyState
            v-if="tasksStore.tasks.length === 0"
            icon="bx-task"
            :title="t('activity.tasksEmpty')"
            :description="t('activity.tasksEmptyHint')"
          />
          <ul v-else class="flex flex-col gap-2">
            <li
              v-for="task in tasksStore.tasks"
              :key="task.id"
              :data-task-id="task.id"
              class="rounded-lg border border-mf-border bg-mf-app/40 p-3"
            >
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span
                      :data-task-status="task.status"
                      class="rounded-md px-2 py-0.5 text-[11px] font-medium"
                      :class="statusClass(task.status)"
                    >
                      {{ statusLabel(task.status) }}
                    </span>
                    <span class="rounded-md bg-mf-surface px-2 py-0.5 text-[11px] text-mf-muted">
                      {{ task.taskType }}
                    </span>
                  </div>
                  <p class="mt-1.5 break-words text-[13px] text-mf-text">{{ taskSummary(task) }}</p>
                  <p class="mt-1 text-[11px] text-mf-muted">
                    {{ t('activity.createdAt', { time: formatTime(task.createdAt) }) }}
                    <span v-if="task.finishedAt"> · {{ t('activity.finishedAt', { time: formatTime(task.finishedAt) }) }}</span>
                  </p>
                </div>
                <button
                  v-if="canCancel(task.status)"
                  type="button"
                  data-action="task-cancel"
                  class="shrink-0 rounded-md border border-mf-danger/40 px-2 py-1 text-[11px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
                  :disabled="tasksStore.cancellingId !== null"
                  @click="askCancelTask(task.id)"
                >
                  {{ tasksStore.cancellingId === task.id ? t('activity.cancelling') : t('activity.cancelTask') }}
                </button>
              </div>
            </li>
          </ul>
        </div>

        <div
          v-else
          id="activity-panel-approvals"
          role="tabpanel"
          aria-labelledby="activity-tab-approvals"
          class="flex flex-col gap-5"
        >
          <section class="flex flex-col gap-2">
            <h3 class="text-[13px] font-semibold text-mf-text">{{ t('activity.pendingTitle') }}</h3>
            <EmptyState
              v-if="tasksStore.pendingApprovals.length === 0"
              icon="bx-check-shield"
              :title="t('activity.approvalsEmpty')"
              :description="t('activity.approvalsEmptyHint')"
            />
            <ul v-else class="flex flex-col gap-2">
              <li
                v-for="approval in tasksStore.pendingApprovals"
                :key="approval.id"
                :data-approval-id="approval.id"
                class="rounded-lg border border-mf-inspect/40 bg-mf-app/40 p-3"
              >
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="rounded-md bg-mf-app px-2 py-0.5 font-mono text-[11px] font-medium text-mf-text">
                    {{ approval.actionType }}
                  </span>
                  <span
                    class="rounded-md px-2 py-0.5 text-[11px] font-medium"
                    :class="levelClass(approval.level)"
                  >
                    {{ levelLabel(approval.level) }}
                  </span>
                  <span
                    v-if="approval.risk"
                    class="rounded-md bg-mf-surface px-2 py-0.5 text-[11px] text-mf-muted"
                  >
                    {{ t('activity.riskLabel', { risk: approval.risk }) }}
                  </span>
                </div>
                <p class="mt-1.5 break-all text-[13px] text-mf-text">
                  <span class="text-mf-muted">{{ t('activity.targetLabel') }}:</span>
                  <span class="font-mono"> {{ approval.target || '-' }}</span>
                </p>
                <p class="mt-1 text-[11px] text-mf-muted">
                  {{ t('activity.expiresAt', { time: formatTime(approval.expiresAt) }) }}
                </p>
                <pre
                  data-approval-detail
                  class="mt-2 max-h-32 overflow-auto rounded-md border border-mf-border bg-mf-surface p-2 font-mono text-[11px] text-mf-muted"
                >{{ actionDetail(approval) }}</pre>
                <div class="mt-2 flex justify-end gap-2">
                  <button
                    type="button"
                    data-action="approval-deny"
                    class="rounded-md border border-mf-danger/40 px-3 py-1 text-[12px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
                    :disabled="tasksStore.decidingId !== null"
                    @click="openApprovalConfirm(approval, false)"
                  >
                    {{ t('activity.deny') }}
                  </button>
                  <button
                    type="button"
                    data-action="approval-approve"
                    class="rounded-md bg-mf-primary px-3 py-1 text-[12px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
                    :disabled="tasksStore.decidingId !== null"
                    @click="openApprovalConfirm(approval, true)"
                  >
                    {{ t('activity.approve') }}
                  </button>
                </div>
              </li>
            </ul>
          </section>

          <section v-if="tasksStore.approvalHistory.length > 0" class="flex flex-col gap-2">
            <h3 class="text-[13px] font-semibold text-mf-text">{{ t('activity.historyTitle') }}</h3>
            <ul class="flex flex-col gap-2">
              <li
                v-for="approval in tasksStore.approvalHistory"
                :key="approval.id"
                :data-approval-history-id="approval.id"
                class="rounded-lg border border-mf-border bg-mf-app/40 p-3"
              >
                <div class="flex flex-wrap items-center gap-1.5">
                  <span
                    class="rounded-md px-2 py-0.5 text-[11px] font-medium"
                    :class="statusClass(approval.status)"
                  >
                    {{ statusLabel(approval.status) }}
                  </span>
                  <span class="rounded-md bg-mf-surface px-2 py-0.5 font-mono text-[11px] text-mf-text">
                    {{ approval.actionType }}
                  </span>
                  <span
                    class="rounded-md px-2 py-0.5 text-[11px] font-medium"
                    :class="levelClass(approval.level)"
                  >
                    {{ levelLabel(approval.level) }}
                  </span>
                </div>
                <p class="mt-1.5 break-all text-[13px] text-mf-text">{{ approval.target || '-' }}</p>
                <p class="mt-1 text-[11px] text-mf-muted">
                  {{ t('activity.requestedAt', { time: formatTime(approval.requestedAt) }) }}
                  <span v-if="approval.decidedAt"> · {{ t('activity.decidedAt', { time: formatTime(approval.decidedAt) }) }}</span>
                </p>
                <p v-if="approval.decidedNote" class="mt-1 break-words text-[12px] text-mf-muted">
                  {{ t('activity.noteShown', { note: approval.decidedNote }) }}
                </p>
              </li>
            </ul>
          </section>
        </div>
      </template>
    </div>
  </aside>

  <ModalDialog v-if="approvalConfirm" :title="confirmTitle" @close="approvalConfirm = null">
    <p class="text-[13px] text-mf-text">{{ confirmBody }}</p>
    <div class="mt-3 flex flex-col gap-1">
      <label for="approval-note" class="text-[11px] font-medium text-mf-muted">
        {{ t('activity.noteLabel') }}
      </label>
      <textarea
        id="approval-note"
        v-model="approvalNote"
        rows="2"
        maxlength="1000"
        :placeholder="t('activity.notePlaceholder')"
        class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
      ></textarea>
    </div>
    <p v-if="tasksStore.actionError" role="alert" class="mt-3 text-[12px] text-mf-danger">
      {{ tasksStore.actionError }}
    </p>
    <div class="mt-4 flex justify-end gap-2">
      <button
        type="button"
        class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="approvalConfirm = null"
      >
        {{ t('common.cancel') }}
      </button>
      <button
        type="button"
        data-action="approval-confirm"
        class="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
        :class="approvalConfirm.approve ? 'bg-mf-primary' : 'bg-mf-danger'"
        :disabled="tasksStore.decidingId !== null"
        @click="submitApprovalDecision"
      >
        <i v-if="tasksStore.decidingId" class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
        {{ confirmButtonLabel }}
      </button>
    </div>
  </ModalDialog>
</template>
