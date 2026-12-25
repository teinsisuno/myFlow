<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { agent, tasks } from '../../../wailsjs/go/models'
import { t } from '../../i18n'
import { useAgentStore } from '../../stores/agent'
import { useGitStore } from '../../stores/git'
import { useTasksStore } from '../../stores/tasks'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{ projectId: string }>()

const agentStore = useAgentStore()
const tasksStore = useTasksStore()
const gitStore = useGitStore()

const instruction = ref('')
const permissionLevel = ref(2)
const engineId = ref('native')
const prepareBranch = ref(true)
const cancelling = ref(false)

const approvalModal = ref<{ approve: boolean } | null>(null)
const approvalNote = ref('')
const approvalError = ref<string | null>(null)
const approvalBusy = ref(false)

const STATUS_KEYS: Record<string, string> = {
  queued: 'activity.statusQueued',
  running: 'activity.statusRunning',
  waiting_approval: 'activity.statusWaitingApproval',
  completed: 'activity.statusCompleted',
  failed: 'activity.statusFailed',
  cancelled: 'activity.statusCancelled',
  interrupted: 'activity.statusInterrupted',
}

const agentTasks = computed(() =>
  tasksStore.tasks.filter((task) => task.taskType === 'agent_task' || task.engine === 'native'),
)

const selectedTaskId = computed(() => agentStore.selectedTaskId)
const selectedTask = computed(() => agentStore.selectedTask)
const selectedPending = computed(
  () =>
    tasksStore.pendingApprovals.find(
      (a) => a.taskId === agentStore.selectedTaskId && a.status === 'pending',
    ) ?? null,
)
const engineOptions = computed(() => {
  if (agentStore.engines.length > 0) return agentStore.engines
  return [
    {
      engineId: 'native',
      displayName: t('agent.engineNative'),
      streaming: false,
      toolEvents: true,
      fileChanges: true,
      terminal: true,
      git: true,
      available: true,
    } as unknown as agent.Capabilities,
  ]
})
const gitBranchAvailable = computed(
  () => gitStore.status?.isRepo === true && gitStore.status?.clean === true,
)
const canStart = computed(
  () =>
    !agentStore.starting &&
    instruction.value.trim() !== '' &&
    engineOptions.value.some((e) => e.engineId === engineId.value && e.available),
)

watch(
  () => agentStore.engines,
  (list) => {
    if (list.length === 0) return
    const current = list.find((e) => e.engineId === engineId.value)
    if (!current || !current.available) {
      const firstAvailable = list.find((e) => e.available)
      if (firstAvailable) engineId.value = firstAvailable.engineId
    }
  },
)

watch(
  agentTasks,
  (list) => {
    if (agentStore.selectedTaskId) return
    if (list.length > 0) void agentStore.selectTask(props.projectId, list[0].id)
  },
  { immediate: true },
)

watch(
  () => selectedTask.value?.status,
  (status) => {
    if (status === 'waiting_approval') void tasksStore.reload()
  },
)

function resetLocal(): void {
  instruction.value = ''
  permissionLevel.value = 2
  engineId.value = 'native'
  prepareBranch.value = true
  cancelling.value = false
  approvalModal.value = null
  approvalNote.value = ''
  approvalError.value = null
  approvalBusy.value = false
}

async function initProject(): Promise<void> {
  resetLocal()
  await agentStore.load(props.projectId)
  void gitStore.load(props.projectId, true)
  void tasksStore.reload()
}

onMounted(() => {
  agentStore.subscribe()
  void initProject()
})

onBeforeUnmount(() => {
  agentStore.unsubscribe()
})

watch(
  () => props.projectId,
  (pid, prev) => {
    if (!pid || pid === prev) return
    void initProject()
  },
)

function statusKey(status: string): string {
  return STATUS_KEYS[status] ?? status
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

function payloadOf(ev: tasks.TaskEvent): Record<string, any> {
  return (ev.payload ?? {}) as Record<string, any>
}

function asString(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

function asNum(v: unknown): number {
  return typeof v === 'number' ? v : 0
}

function asList(v: unknown): any[] {
  return Array.isArray(v) ? (v as any[]) : []
}

function asRecord(v: unknown): Record<string, any> {
  return v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, any>) : {}
}

function levelText(p: Record<string, any>): string {
  const level = asString(p.level)
  const mode = p.approved === true ? t('agent.levelApproved') : t('agent.levelAuto')
  return level ? `${level} · ${mode}` : mode
}

function toolStatusKey(status: string): string {
  if (status === 'denied') return 'agent.statusDenied'
  if (status === 'ok' || status === '') return 'agent.statusOk'
  return 'agent.statusFailed'
}

function toolStatusClass(status: string): string {
  if (status === 'denied') return 'border-mf-danger/50 bg-mf-danger/10 text-mf-danger'
  if (status === 'ok' || status === '') return 'border-mf-success/50 bg-mf-success/10 text-mf-success'
  return 'border-mf-danger/50 bg-mf-danger/10 text-mf-danger'
}

function changeLabel(change: string): string {
  if (change === 'created') return t('agent.fileChange.created')
  if (change === 'deleted') return t('agent.fileChange.deleted')
  return t('agent.fileChange.updated')
}

function diffLines(text: string): Array<{ key: number; line: string; cls: string }> {
  if (!text) return []
  return text.split('\n').map((line, idx) => ({ key: idx, line, cls: diffLineClass(line) }))
}

function diffLineClass(line: string): string {
  if (line.startsWith('+++') || line.startsWith('---')) return 'text-mf-muted'
  if (line.startsWith('+')) return 'text-mf-success'
  if (line.startsWith('-')) return 'text-mf-danger'
  if (line.startsWith('@@')) return 'text-mf-primary'
  return 'text-mf-text'
}

function toolOutput(p: Record<string, any>): string {
  if (asString(p.stdout) || asString(p.stderr)) {
    const out = asString(p.stdout).trim()
    const err = asString(p.stderr).trim()
    return [out, err ? '[stderr]\n' + err : ''].filter((x) => x !== '').join('\n')
  }
  return asString(p.output)
}

async function onStart(): Promise<void> {
  if (!canStart.value) return
  const input = {
    instruction: instruction.value.trim(),
    permissionLevel: permissionLevel.value,
    engineId: engineId.value,
    providerId: '',
    modelId: '',
    prepareBranch: gitBranchAvailable.value && prepareBranch.value,
  } as unknown as agent.AgentTaskInput
  const task = await agentStore.startTask(props.projectId, input)
  if (!task) return
  instruction.value = ''
  await tasksStore.reload()
  await agentStore.refreshDetail()
}

async function onSelectTask(taskId: string): Promise<void> {
  await agentStore.selectTask(props.projectId, taskId)
}

async function onCancel(): Promise<void> {
  const id = agentStore.selectedTaskId
  if (!id || cancelling.value) return
  cancelling.value = true
  await tasksStore.cancelTask(id)
  await agentStore.refreshDetail()
  cancelling.value = false
}

function openApproval(approve: boolean): void {
  approvalError.value = null
  approvalNote.value = ''
  approvalModal.value = { approve }
}

function closeApproval(): void {
  if (approvalBusy.value) return
  approvalModal.value = null
  approvalError.value = null
}

async function confirmApproval(): Promise<void> {
  const modal = approvalModal.value
  const pending = selectedPending.value
  if (!modal || !pending || approvalBusy.value) return
  approvalBusy.value = true
  approvalError.value = null
  const ok = await tasksStore.decideApproval(pending.id, modal.approve, approvalNote.value.trim())
  approvalBusy.value = false
  if (!ok) {
    approvalError.value = tasksStore.actionError ?? t('agent.statusFailed')
    return
  }
  approvalModal.value = null
  await tasksStore.reload()
  await agentStore.refreshDetail()
}
</script>

<template>
  <div data-agent-console class="flex flex-col gap-4">
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,1.6fr)_minmax(260px,1fr)]">
      <!-- Form task agent -->
      <section data-agent-form class="flex min-w-0 flex-col gap-2 rounded-lg border border-mf-border bg-mf-surface p-4">
        <h3 class="flex items-center gap-1.5 text-[15px] font-semibold text-mf-text">
          <i class="bx bx-bot text-mf-primary" aria-hidden="true"></i>
          {{ t('agent.consoleTitle') }}
        </h3>
        <p class="text-[12px] text-mf-muted">{{ t('agent.consoleHint') }}</p>

        <label for="agent-instruction" class="mt-1 text-[11px] font-medium text-mf-muted">
          {{ t('agent.instructionLabel') }}
        </label>
        <textarea
          id="agent-instruction"
          v-model="instruction"
          rows="4"
          maxlength="10000"
          :placeholder="t('agent.instructionPlaceholder')"
          class="rounded-md border border-mf-border bg-mf-app px-2.5 py-2 text-[13px] text-mf-text"
        ></textarea>

        <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <div class="flex flex-col gap-1">
            <label for="agent-permission-level" class="text-[11px] font-medium text-mf-muted">
              {{ t('agent.levelLabel') }}
            </label>
            <select
              id="agent-permission-level"
              v-model.number="permissionLevel"
              class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
            >
              <option :value="1">{{ t('agent.level1') }}</option>
              <option :value="2">{{ t('agent.level2') }}</option>
              <option :value="3">{{ t('agent.level3') }}</option>
            </select>
          </div>
          <div class="flex flex-col gap-1">
            <label for="agent-engine" class="text-[11px] font-medium text-mf-muted">
              {{ t('agent.engineLabel') }}
            </label>
            <select
              id="agent-engine"
              v-model="engineId"
              class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
            >
              <option v-if="engineOptions.length === 0" value="native">{{ t('agent.engineNative') }}</option>
              <option
                v-for="e in engineOptions"
                :key="e.engineId"
                :value="e.engineId"
                :disabled="!e.available"
                :title="e.unavailableReason || ''"
              >
                {{ e.displayName || e.engineId }}{{ e.available ? '' : ' — ' + (e.unavailableReason || 'unavailable') }}
              </option>
            </select>
          </div>
        </div>
        <p class="text-[11px] text-mf-muted">{{ t('agent.levelHint') }}</p>
        <p data-agent-opencode-note class="text-[11px] text-mf-muted">{{ t('agent.opencodeUnavailable') }}</p>

        <div
          v-if="gitBranchAvailable"
          data-agent-branch-option
          class="flex flex-col gap-0.5 rounded-md border border-mf-border bg-mf-app px-2.5 py-2"
        >
          <label class="flex cursor-pointer items-center gap-2 text-[12px] text-mf-text">
            <input
              id="agent-prepare-branch"
              v-model="prepareBranch"
              type="checkbox"
              class="h-4 w-4 accent-[var(--mf-primary)]"
            />
            {{ t('agent.prepareBranchLabel') }}
          </label>
          <p class="text-[11px] text-mf-muted">{{ t('agent.prepareBranchHint') }}</p>
        </div>
        <p
          v-else-if="gitStore.loaded && gitStore.status"
          data-agent-branch-unavailable
          class="text-[11px] text-mf-muted"
        >
          {{ t('agent.prepareBranchUnavailable') }}
        </p>

        <p
          v-if="agentStore.actionError"
          role="alert"
          data-agent-start-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
        >
          {{ agentStore.actionError }}
        </p>

        <div class="mt-1 flex flex-wrap items-center gap-2">
          <button
            type="button"
            data-action="agent-start"
            :disabled="!canStart"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
            @click="onStart"
          >
            <i class="bx bx-play" aria-hidden="true"></i>
            {{ agentStore.starting ? t('agent.starting') : t('agent.start') }}
          </button>
          <span v-if="agentStore.enginesError" role="alert" class="text-[11px] text-mf-danger">
            {{ agentStore.enginesError }}
          </span>
        </div>
      </section>

      <!-- Riwayat task agent -->
      <section data-agent-history class="flex min-w-0 flex-col gap-2 rounded-lg border border-mf-border bg-mf-surface p-4">
        <h3 class="text-[13px] font-semibold text-mf-text">{{ t('agent.taskHistoryTitle') }}</h3>
        <p v-if="agentTasks.length === 0" data-agent-history-empty class="text-[12px] text-mf-muted">
          {{ t('agent.taskHistoryEmpty') }}
        </p>
        <ul v-else class="flex max-h-72 flex-col gap-1.5 overflow-y-auto">
          <li v-for="task in agentTasks" :key="task.id">
            <button
              type="button"
              data-agent-task-id
              :data-task-id="task.id"
              :data-task-status="task.status"
              :aria-pressed="selectedTaskId === task.id ? 'true' : 'false'"
              class="flex w-full min-w-0 flex-col items-start gap-1 rounded-md border px-2.5 py-1.5 text-left transition-colors"
              :class="
                selectedTaskId === task.id
                  ? 'border-mf-primary bg-mf-primary/10'
                  : 'border-mf-border bg-mf-app hover:bg-mf-surface'
              "
              @click="onSelectTask(task.id)"
            >
              <span class="flex w-full items-center justify-between gap-2">
                <span class="truncate text-[12px] font-medium text-mf-text">
                  {{ task.instruction || '—' }}
                </span>
                <span
                  data-agent-task-badge
                  class="shrink-0 rounded-full border border-mf-border bg-mf-surface px-1.5 py-0.5 text-[10px] text-mf-muted"
                >
                  {{ t(statusKey(task.status)) }}
                </span>
              </span>
              <span class="font-mono text-[10px] text-mf-muted">
                {{ task.id.slice(0, 8) }} · {{ formatTime(task.createdAt) }}
              </span>
            </button>
          </li>
        </ul>
      </section>
    </div>

    <!-- Detail & timeline task terpilih -->
    <section
      data-agent-task
      class="flex min-w-0 flex-col gap-3 rounded-lg border border-mf-border bg-mf-surface p-4"
    >
      <p v-if="!selectedTaskId" data-agent-no-task class="text-[12px] text-mf-muted">
        {{ t('agent.noActiveTask') }}
      </p>
      <template v-else>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="min-w-0">
            <h3 class="text-[14px] font-semibold text-mf-text">{{ t('agent.timelineTitle') }}</h3>
            <p class="truncate font-mono text-[11px] text-mf-muted">
              {{ selectedTaskId.slice(0, 8) }} {{ selectedTask?.instruction ? '· ' + selectedTask.instruction : '' }}
            </p>
          </div>
          <div class="flex items-center gap-2">
            <span
              v-if="selectedTask"
              data-agent-status
              :data-status="selectedTask.status"
              class="rounded-full border border-mf-border bg-mf-app px-2 py-0.5 text-[11px] font-medium text-mf-text"
            >
              {{ t(statusKey(selectedTask.status)) }}
            </span>
            <button
              v-if="agentStore.isActive"
              type="button"
              data-action="agent-cancel"
              :disabled="cancelling"
              class="inline-flex items-center gap-1 rounded-md border border-mf-danger/50 px-2.5 py-1 text-[12px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-60"
              @click="onCancel"
            >
              <i class="bx bx-stop-circle" aria-hidden="true"></i>
              {{ cancelling ? t('agent.cancelling') : t('agent.cancel') }}
            </button>
          </div>
        </div>

        <!-- Approval inline -->
        <section
          v-if="selectedPending"
          data-agent-approval
          class="flex flex-col gap-2 rounded-md border border-mf-inspect/60 bg-mf-inspect/10 p-3"
        >
          <h4 class="flex items-center gap-1.5 text-[13px] font-semibold text-mf-text">
            <i class="bx bx-shield-quarter text-mf-inspect" aria-hidden="true"></i>
            {{ t('agent.approvalTitle') }}
          </h4>
          <p class="text-[12px] text-mf-text">
            {{
              t('agent.approvalBody', {
                action: selectedPending.actionType,
                target: selectedPending.target,
                level: selectedPending.level,
                risk: selectedPending.risk,
              })
            }}
          </p>
          <p class="text-[11px] text-mf-muted">{{ t('agent.approvalWaitHint') }}</p>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              data-action="agent-approval-approve"
              :disabled="approvalBusy"
              class="rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
              @click="openApproval(true)"
            >
              {{ t('agent.approve') }}
            </button>
            <button
              type="button"
              data-action="agent-approval-reject"
              :disabled="approvalBusy"
              class="rounded-md border border-mf-danger/50 px-3 py-1.5 text-[12px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-60"
              @click="openApproval(false)"
            >
              {{ t('agent.deny') }}
            </button>
          </div>
        </section>

        <p
          v-if="agentStore.detailError"
          role="alert"
          data-agent-detail-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
        >
          {{ t('agent.detailError') }} {{ agentStore.detailError }}
        </p>

        <p
          v-if="agentStore.detailLoading && !agentStore.detail"
          role="status"
          class="flex items-center gap-2 text-[12px] text-mf-muted"
        >
          <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
          {{ t('agent.loadingDetail') }}
        </p>

        <template v-if="agentStore.detail && agentStore.detail.task.id === selectedTaskId">
          <div class="flex flex-col gap-2" data-agent-timeline>
            <h4 class="text-[12px] font-semibold text-mf-text">{{ t('agent.timelineTitle') }}</h4>
            <p
              v-if="agentStore.detail.events.length === 0"
              class="text-[12px] text-mf-muted"
            >
              {{ t('agent.eventsEmpty') }}
            </p>
            <ul v-else class="flex flex-col gap-1.5">
              <li
                v-for="ev in agentStore.detail.events"
                :key="ev.id"
                :data-agent-event="ev.type"
                class="min-w-0"
              >
                <!-- task.status -->
                <p
                  v-if="ev.type === 'task.status'"
                  data-agent-status-event
                  class="flex flex-wrap items-center gap-1.5 text-[11px] text-mf-muted"
                >
                  <i class="bx bx-git-commit" aria-hidden="true"></i>
                  <span class="font-mono">
                    Status: {{ payloadOf(ev).from ? t(statusKey(asString(payloadOf(ev).from))) + ' → ' : '' }}{{
                      t(statusKey(asString(payloadOf(ev).to)))
                    }}
                  </span>
                </p>

                <!-- task.context -->
                <p
                  v-else-if="ev.type === 'task.context'"
                  class="break-all font-mono text-[10px] text-mf-muted"
                >
                  {{ t('agent.contextLabel') }}: {{ asString(payloadOf(ev).context_hash) }}
                </p>

                <!-- task.log -->
                <p
                  v-else-if="ev.type === 'task.log'"
                  data-agent-log
                  class="whitespace-pre-wrap break-words rounded bg-mf-app px-2 py-1 font-mono text-[11px] text-mf-muted"
                >
                  <span v-if="asString(payloadOf(ev).stream)" class="text-mf-text">
                    [{{ asString(payloadOf(ev).stream) }}]
                  </span>
                  {{ asString(payloadOf(ev).message) }}
                </p>

                <!-- tool.activity -->
                <article
                  v-else-if="ev.type === 'tool.activity'"
                  data-agent-tool
                  :data-tool="asString(payloadOf(ev).tool)"
                  :data-tool-status="asString(payloadOf(ev).status)"
                  class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2.5 text-[12px]"
                >
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="font-mono text-[11px] font-semibold text-mf-primary">
                      {{ asString(payloadOf(ev).tool) }}
                    </span>
                    <span class="min-w-0 flex-1 break-words text-mf-text">
                      {{ asString(payloadOf(ev).title) }}
                    </span>
                    <span
                      class="rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
                      :class="toolStatusClass(asString(payloadOf(ev).status))"
                    >
                      {{ t(toolStatusKey(asString(payloadOf(ev).status))) }}
                    </span>
                  </div>
                  <p class="flex flex-wrap gap-x-2 gap-y-0.5 text-[11px] text-mf-muted">
                    <span v-if="asString(payloadOf(ev).target)" class="break-all">
                      {{ t('agent.targetLabel') }}:
                      <code class="font-mono text-mf-text">{{ asString(payloadOf(ev).target) }}</code>
                    </span>
                    <span>{{ levelText(payloadOf(ev)) }}</span>
                    <span v-if="payloadOf(ev).exitCode !== undefined">
                      {{ t('agent.exitCode', { code: asNum(payloadOf(ev).exitCode) }) }}
                    </span>
                    <span v-if="asNum(payloadOf(ev).durationMs) > 0">
                      {{ t('agent.duration', { ms: asNum(payloadOf(ev).durationMs) }) }}
                    </span>
                  </p>
                  <pre
                    v-if="asString(payloadOf(ev).command)"
                    class="whitespace-pre-wrap break-all rounded bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text"
                  >{{ asString(payloadOf(ev).command) }}</pre>
                  <template v-if="toolOutput(payloadOf(ev))">
                    <span class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
                      {{ t('agent.output') }}
                    </span>
                    <pre
                      data-agent-tool-output
                      class="max-h-40 overflow-auto whitespace-pre-wrap break-all rounded bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text"
                    >{{ toolOutput(payloadOf(ev)) }}</pre>
                  </template>
                  <p
                    v-if="asString(payloadOf(ev).error)"
                    data-agent-tool-error
                    class="break-words rounded border border-mf-danger/40 bg-mf-danger/10 px-2 py-1 text-[11px] text-mf-danger"
                  >
                    {{ t('agent.errorLabel') }}: {{ asString(payloadOf(ev).error) }}
                  </p>
                </article>

                <!-- file.change -->
                <article
                  v-else-if="ev.type === 'file.change'"
                  data-agent-file-change
                  :data-file-path="asString(payloadOf(ev).path)"
                  class="flex flex-col gap-1 rounded-md border border-mf-border bg-mf-app p-2.5 text-[12px]"
                >
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="rounded-full border border-mf-primary/50 bg-mf-primary/10 px-1.5 py-0.5 text-[10px] font-medium text-mf-primary">
                      {{ changeLabel(asString(payloadOf(ev).change)) }}
                    </span>
                    <code class="break-all font-mono text-[11px] font-medium text-mf-text">
                      {{ asString(payloadOf(ev).path) }}
                    </code>
                    <span class="text-[11px] text-mf-muted">
                      +{{ asNum(payloadOf(ev).added) }} / -{{ asNum(payloadOf(ev).removed) }}
                    </span>
                  </div>
                  <pre
                    v-if="asString(payloadOf(ev).diff)"
                    data-agent-file-diff
                    class="max-h-48 overflow-auto whitespace-pre-wrap break-all rounded bg-mf-surface px-2 py-1 font-mono text-[11px]"
                  ><span v-for="l in diffLines(asString(payloadOf(ev).diff))" :key="l.key" :class="l.cls">{{ l.line }}{{ '\n' }}</span></pre>
                </article>

                <!-- approval.request -->
                <p
                  v-else-if="ev.type === 'approval.request'"
                  data-agent-approval-request
                  class="flex flex-wrap items-center gap-1.5 rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-2.5 py-1.5 text-[11px] text-mf-text"
                >
                  <i class="bx bx-shield-quarter text-mf-inspect" aria-hidden="true"></i>
                  {{
                    t('agent.approvalRequested', {
                      action: asString(payloadOf(ev).actionType) || asString(payloadOf(ev).tool),
                      target: asString(payloadOf(ev).target),
                    })
                  }}
                </p>

                <!-- test.result -->
                <article
                  v-else-if="ev.type === 'test.result'"
                  data-agent-test-result
                  class="flex flex-col gap-1 rounded-md border border-mf-border bg-mf-app p-2.5 text-[12px]"
                >
                  <div
                    v-for="(res, idx) in asList(payloadOf(ev).results).map(asRecord)"
                    :key="idx"
                    class="flex flex-col gap-0.5"
                  >
                    <p class="flex flex-wrap items-center gap-2">
                      <span class="font-mono text-[11px] text-mf-text">{{ asString(res.name) }}</span>
                      <span
                        data-agent-test-status
                        class="rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
                        :class="
                          asString(res.status) === 'passed'
                            ? 'border-mf-success/50 bg-mf-success/10 text-mf-success'
                            : 'border-mf-danger/50 bg-mf-danger/10 text-mf-danger'
                        "
                      >
                        {{ asString(res.status) }}
                      </span>
                    </p>
                    <pre
                      v-if="asString(res.message)"
                      class="max-h-28 overflow-auto whitespace-pre-wrap break-all rounded bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text"
                    >{{ asString(res.message) }}</pre>
                  </div>
                </article>

                <!-- usage -->
                <p
                  v-else-if="ev.type === 'usage'"
                  data-agent-usage
                  class="font-mono text-[10px] text-mf-muted"
                >
                  {{
                    t('agent.usageLine', {
                      prompt: asNum(payloadOf(ev).promptTokens),
                      completion: asNum(payloadOf(ev).completionTokens),
                      total: asNum(payloadOf(ev).totalTokens),
                      cost: Number(asNum(payloadOf(ev).cost)).toFixed(4),
                    })
                  }}
                </p>

                <!-- fallback -->
                <p v-else class="text-[11px] text-mf-muted">
                  {{ ev.type }}: {{ JSON.stringify(payloadOf(ev)) }}
                </p>
              </li>
            </ul>
          </div>

          <!-- Ringkasan akhir -->
          <section
            v-if="selectedTask && ['completed', 'failed', 'cancelled', 'interrupted'].includes(selectedTask.status)"
            data-agent-summary
            class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app p-3"
          >
            <h4 class="text-[12px] font-semibold text-mf-text">{{ t('agent.summaryTitle') }}</h4>
            <p data-agent-summary-text class="break-words text-[13px] text-mf-text">
              {{ selectedTask.finalSummary || '—' }}
            </p>
            <div
              v-if="selectedTask.error"
              data-agent-task-error
              role="alert"
              class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[12px] text-mf-danger"
            >
              <span class="font-semibold">{{ t('agent.taskError') }}:</span>
              {{ asString(asRecord(selectedTask.error).code) }}
              {{ asString(asRecord(selectedTask.error).message) }}
            </div>
            <div data-agent-changed-files class="flex flex-col gap-1">
              <span class="text-[11px] font-semibold text-mf-muted">{{ t('agent.changedFiles') }}</span>
              <p v-if="selectedTask.changedFiles.length === 0" class="text-[12px] text-mf-muted">
                {{ t('agent.changedFilesEmpty') }}
              </p>
              <ul v-else class="flex flex-wrap gap-1.5">
                <li
                  v-for="file in selectedTask.changedFiles"
                  :key="file"
                  class="rounded border border-mf-border bg-mf-surface px-1.5 py-0.5 font-mono text-[11px] text-mf-text"
                >
                  {{ file }}
                </li>
              </ul>
            </div>
            <div data-agent-test-results class="flex flex-col gap-1">
              <span class="text-[11px] font-semibold text-mf-muted">{{ t('agent.testResults') }}</span>
              <p v-if="selectedTask.testResults.length === 0" class="text-[12px] text-mf-muted">
                {{ t('agent.testResultsEmpty') }}
              </p>
              <ul v-else class="flex flex-col gap-1">
                <li
                  v-for="(tr, idx) in selectedTask.testResults"
                  :key="idx"
                  class="flex flex-wrap items-center gap-2 text-[11px] text-mf-text"
                >
                  <code class="font-mono">{{ asString(asRecord(tr).name) }}</code>
                  <span
                    class="rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
                    :class="
                      asString(asRecord(tr).status) === 'passed'
                        ? 'border-mf-success/50 bg-mf-success/10 text-mf-success'
                        : 'border-mf-danger/50 bg-mf-danger/10 text-mf-danger'
                    "
                  >
                    {{ asString(asRecord(tr).status) }}
                  </span>
                </li>
              </ul>
            </div>
          </section>
        </template>
      </template>
    </section>

    <ModalDialog
      v-if="approvalModal && selectedPending"
      :title="t('agent.approvalTitle')"
      @close="closeApproval"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">
          {{
            t('agent.approvalBody', {
              action: selectedPending.actionType,
              target: selectedPending.target,
              level: selectedPending.level,
              risk: selectedPending.risk,
            })
          }}
        </p>
        <p
          v-if="approvalError"
          role="alert"
          data-agent-approval-error
          class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
        >
          {{ approvalError }}
        </p>
        <div class="flex flex-col gap-1">
          <label for="agent-approval-note" class="text-[11px] font-medium text-mf-muted">
            {{ t('agent.approvalNoteLabel') }}
          </label>
          <textarea
            id="agent-approval-note"
            v-model="approvalNote"
            rows="2"
            :placeholder="t('agent.approvalNotePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 text-[12px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="agent-approval-cancel"
            :disabled="approvalBusy"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-60"
            @click="closeApproval"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-action="agent-approval-confirm"
            :disabled="approvalBusy"
            class="rounded-md px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            :class="approvalModal.approve ? 'bg-mf-primary' : 'bg-mf-danger'"
            @click="confirmApproval"
          >
            {{
              approvalBusy
                ? t('agent.confirming')
                : approvalModal.approve
                  ? t('agent.approve')
                  : t('agent.deny')
            }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </div>
</template>
