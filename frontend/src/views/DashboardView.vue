<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ConvertGet, DashboardSummary } from '../../wailsjs/go/main/App'
import type { convert, projects } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import { t } from '../i18n'
import { useProjectStore } from '../stores/project'
import { useUiStore } from '../stores/ui'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import ProjectFormModal from '../components/project/ProjectFormModal.vue'
import ManageProjectsModal from '../components/project/ManageProjectsModal.vue'

interface Widget {
  key: string
  icon: string
  title: string
  main: string
  sub: string
}

const ACTIVITY_LABELS: Record<string, string> = {
  'project.create': 'dashboard.actions.projectCreate',
  'project.update': 'dashboard.actions.projectUpdate',
  'project.duplicate': 'dashboard.actions.projectDuplicate',
  'project.archive': 'dashboard.actions.projectArchive',
  'project.restore': 'dashboard.actions.projectRestore',
  'project.delete': 'dashboard.actions.projectDelete',
  'project.purge': 'dashboard.actions.projectPurge',
  'project.folder.attach': 'dashboard.actions.folderAttach',
  'project.folder.detach': 'dashboard.actions.folderDetach',
  'convert.start': 'dashboard.actions.convertStart',
  'convert.step.done': 'dashboard.actions.convertStepDone',
  'convert.step.failed': 'dashboard.actions.convertStepFailed',
  'convert.cancel': 'dashboard.actions.convertCancel',
  'convert.analysis.start': 'dashboard.actions.convertStart',
  'requirement.create': 'dashboard.actions.requirementCreate',
  'requirement.update': 'dashboard.actions.requirementUpdate',
  'requirement.status': 'dashboard.actions.requirementStatus',
  'requirement.delete': 'dashboard.actions.requirementDelete',
  'user_story.create': 'dashboard.actions.userStoryCreate',
  'user_story.update': 'dashboard.actions.userStoryUpdate',
  'user_story.status': 'dashboard.actions.userStoryStatus',
  'user_story.delete': 'dashboard.actions.userStoryDelete',
  'acceptance_criterion.create': 'dashboard.actions.acceptanceCriterionCreate',
  'acceptance_criterion.update': 'dashboard.actions.acceptanceCriterionUpdate',
  'acceptance_criterion.status': 'dashboard.actions.acceptanceCriterionStatus',
  'acceptance_criterion.delete': 'dashboard.actions.acceptanceCriterionDelete',
  'decision.create': 'dashboard.actions.decisionCreate',
  'decision.update': 'dashboard.actions.decisionUpdate',
  'decision.approve': 'dashboard.actions.decisionApprove',
  'decision.lock': 'dashboard.actions.decisionLock',
  'decision.unlock': 'dashboard.actions.decisionUnlock',
  'decision.supersede': 'dashboard.actions.decisionSupersede',
  'decision.delete': 'dashboard.actions.decisionDelete',
  'design.token.create': 'dashboard.actions.tokenCreate',
  'design.token.update': 'dashboard.actions.tokenUpdate',
  'design.token.delete': 'dashboard.actions.tokenDelete',
  'design.component.create': 'dashboard.actions.componentCreate',
  'design.component.update': 'dashboard.actions.componentUpdate',
  'design.component.delete': 'dashboard.actions.componentDelete',
  'design.component.clone': 'dashboard.actions.componentClone',
  'design.component.restore': 'dashboard.actions.componentRestore',
  'ui.page.create': 'dashboard.actions.uiPageCreate',
  'ui.page.update': 'dashboard.actions.uiPageUpdate',
  'ui.page.delete': 'dashboard.actions.uiPageDelete',
  'ui.page.save': 'dashboard.actions.uiPageSave',
  'ui.page.restore': 'dashboard.actions.uiPageRestore',
  'ui.state.create': 'dashboard.actions.uiStateCreate',
  'ui.state.update': 'dashboard.actions.uiStateUpdate',
  'ui.state.delete': 'dashboard.actions.uiStateDelete',
  'ui.interaction.create': 'dashboard.actions.uiInteractionCreate',
  'ui.interaction.update': 'dashboard.actions.uiInteractionUpdate',
  'ui.interaction.delete': 'dashboard.actions.uiInteractionDelete',
  'debug.error.status': 'dashboard.actions.debugErrorStatus',
  'backend.endpoint.create': 'dashboard.actions.endpointCreate',
  'backend.endpoint.update': 'dashboard.actions.endpointUpdate',
  'backend.endpoint.delete': 'dashboard.actions.endpointDelete',
  'backend.endpoint.unlock': 'dashboard.actions.endpointUnlock',
  'backend.endpoint.test': 'dashboard.actions.endpointTest',
  'backend.binding.create': 'dashboard.actions.bindingCreate',
  'backend.binding.update': 'dashboard.actions.bindingUpdate',
  'backend.binding.delete': 'dashboard.actions.bindingDelete',
  'backend.binding.unlock': 'dashboard.actions.bindingUnlock',
  'backend.schema.create': 'dashboard.actions.schemaCreate',
  'backend.schema.update': 'dashboard.actions.schemaUpdate',
  'backend.schema.delete': 'dashboard.actions.schemaDelete',
  'backend.rule.create': 'dashboard.actions.ruleCreate',
  'backend.rule.update': 'dashboard.actions.ruleUpdate',
  'backend.rule.delete': 'dashboard.actions.ruleDelete',
  'backend.response_schema.create': 'dashboard.actions.responseSchemaCreate',
  'backend.response_schema.update': 'dashboard.actions.responseSchemaUpdate',
  'backend.response_schema.delete': 'dashboard.actions.responseSchemaDelete',
  'backend.allowlist.update': 'dashboard.actions.allowlistUpdate',
  'ai.provider.create': 'dashboard.actions.aiProviderCreate',
  'ai.provider.update': 'dashboard.actions.aiProviderUpdate',
  'ai.provider.delete': 'dashboard.actions.aiProviderDelete',
  'ai.provider.clear_key': 'dashboard.actions.aiProviderClearKey',
  'ai.provider.test': 'dashboard.actions.aiProviderTest',
  'ai.model.create': 'dashboard.actions.aiModelCreate',
  'ai.model.update': 'dashboard.actions.aiModelUpdate',
  'ai.model.delete': 'dashboard.actions.aiModelDelete',
  'ai.project_default_model.set': 'dashboard.actions.aiProjectDefaultModelSet',
  'ai.context.compile': 'dashboard.actions.aiContextCompile',
  'ai.task.create': 'dashboard.actions.aiTaskCreate',
  'ai.task.cancel': 'dashboard.actions.aiTaskCancel',
  'ai.task.recover': 'dashboard.actions.aiTaskRecover',
  'approval.request': 'dashboard.actions.approvalRequest',
  'approval.approve': 'dashboard.actions.approvalApprove',
  'approval.deny': 'dashboard.actions.approvalDeny',
  'approval.expire': 'dashboard.actions.approvalExpire',
  'approval.used': 'dashboard.actions.approvalUsed',
  'agent.policy.set': 'dashboard.actions.agentPolicySet',
  'agent.allowlist.set': 'dashboard.actions.agentAllowlistSet',
  'ai.proposal.create': 'dashboard.actions.aiProposalCreate',
  'ai.proposal.approve': 'dashboard.actions.aiProposalApprove',
  'ai.proposal.reject': 'dashboard.actions.aiProposalReject',
  'ai.chat.send': 'dashboard.actions.aiChatSend',
  'git.init': 'dashboard.actions.gitInit',
  'git.stage': 'dashboard.actions.gitStage',
  'git.unstage': 'dashboard.actions.gitUnstage',
  'git.commit': 'dashboard.actions.gitCommit',
  'git.branch.create': 'dashboard.actions.gitBranchCreate',
  'git.checkout': 'dashboard.actions.gitCheckout',
  'git.merge': 'dashboard.actions.gitMerge',
  'git.revert': 'dashboard.actions.gitRevert',
  'git.tag.create': 'dashboard.actions.gitTagCreate',
  'git.task_branch': 'dashboard.actions.gitTaskBranch',
  'versioning.snapshot.create': 'dashboard.actions.versioningSnapshotCreate',
  'versioning.snapshot.restore': 'dashboard.actions.versioningSnapshotRestore',
  'agent.tool': 'dashboard.actions.agentTool',
  'backup.create': 'dashboard.actions.backupCreate',
  'backup.delete': 'dashboard.actions.backupDelete',
  'backup.restore': 'dashboard.actions.backupRestore',
  'backup.restore.failed': 'dashboard.actions.backupRestoreFailed',
  'backup.settings.update': 'dashboard.actions.backupSettingsUpdate',
  'export.project': 'dashboard.actions.exportProject',
  'project.import': 'dashboard.actions.projectImport',
}

const store = useProjectStore()
const ui = useUiStore()

const summary = ref<projects.DashboardSummary | null>(null)
const summaryLoading = ref(false)
const summaryError = ref<string | null>(null)
const createOpen = ref(false)
const manageOpen = ref(false)
const formProject = ref<projects.Project | null>(null)
const lastConversion = ref<convert.Conversion | null>(null)

let summaryRequestSeq = 0

async function loadSummary() {
  const project = store.activeProject
  const token = ++summaryRequestSeq
  if (!project) {
    summary.value = null
    summaryError.value = null
    summaryLoading.value = false
    return
  }
  summaryLoading.value = true
  summaryError.value = null
  try {
    const result = await call(DashboardSummary, project.id)
    // Abaikan respons proyek lama yang tiba setelah pengguna berpindah proyek.
    if (token !== summaryRequestSeq) return
    summary.value = result
  } catch (e) {
    if (token !== summaryRequestSeq) return
    summary.value = null
    summaryError.value = toApiError(e).message
  } finally {
    if (token === summaryRequestSeq) {
      summaryLoading.value = false
    }
  }
}

async function loadConversion() {
  const project = store.activeProject
  if (!project) {
    lastConversion.value = null
    return
  }
  try {
    lastConversion.value = await call(ConvertGet, project.id)
  } catch {
    lastConversion.value = null
  }
}

watch(
  () => store.activeProject?.id,
  () => {
    summary.value = null
    summaryError.value = null
    lastConversion.value = null
    void loadSummary()
    void loadConversion()
  },
  { immediate: true },
)

watch(
  () => [ui.gitDialogOpen, ui.snapshotsOpen] as const,
  (next, prev) => {
    if (!prev) return
    if ((prev[0] && !next[0]) || (prev[1] && !next[1])) void loadSummary()
  },
)

const pageLoading = computed(() => !store.loaded && !store.error)

const widgets = computed<Widget[]>(() => {
  const s = summary.value
  if (!s) return []
  const uiuxSub =
    s.uiux.pages === 0
      ? t('dashboard.empty.uiux')
      : t('dashboard.uiuxDesc', { pages: s.uiux.pages, nodes: s.uiux.nodes }) +
        (s.uiux.missingNodeKeys > 0 ? ' · ' + t('dashboard.uiuxMissing', { count: s.uiux.missingNodeKeys }) : '')
  return [
    {
      key: 'activeProjects',
      icon: 'bx-folder-open',
      title: t('dashboard.widgets.activeProjects'),
      main: String(s.activeProjects),
      sub:
        s.activeProjects === 0
          ? t('dashboard.empty.activeProjects')
          : t('dashboard.activeProjectsDesc', { count: s.activeProjects }),
    },
    {
      key: 'architecture',
      icon: 'bx-chat',
      title: t('dashboard.widgets.architecture'),
      main: String(s.architecture.locked),
      sub:
        s.architecture.decisions === 0
          ? t('dashboard.empty.architecture')
          : t('dashboard.architectureDesc', { locked: s.architecture.locked, total: s.architecture.decisions }),
    },
    {
      key: 'designSystem',
      icon: 'bx-palette',
      title: t('dashboard.widgets.designSystem'),
      main: String(s.designSystem.components),
      sub:
        s.designSystem.tokens === 0 && s.designSystem.components === 0
          ? t('dashboard.empty.designSystem')
          : t('dashboard.designSystemDesc', { tokens: s.designSystem.tokens, components: s.designSystem.components }),
    },
    {
      key: 'uiux',
      icon: 'bx-layout',
      title: t('dashboard.widgets.uiux'),
      main: String(s.uiux.pages),
      sub: uiuxSub,
    },
    {
      key: 'backend',
      icon: 'bx-plug',
      title: t('dashboard.widgets.backend'),
      main: String(s.backend.connectedBindings),
      sub:
        s.backend.endpoints === 0 && s.backend.bindings === 0
          ? t('dashboard.empty.backend')
          : t('dashboard.backendDesc', {
              connected: s.backend.connectedBindings,
              bindings: s.backend.bindings,
              endpoints: s.backend.endpoints,
            }),
    },
    {
      key: 'ai',
      icon: 'bx-bulb',
      title: t('dashboard.widgets.ai'),
      main: String(s.ai.completed),
      sub:
        s.ai.tasks === 0
          ? t('dashboard.empty.ai')
          : t('dashboard.aiDesc', {
              completed: s.ai.completed,
              running: s.ai.running,
              waiting: s.ai.waitingApproval,
            }),
    },
    {
      key: 'git',
      icon: 'bx-git-branch',
      title: t('dashboard.widgets.git'),
      main: String(s.git.commits),
      sub:
        s.git.repositories === 0 && s.git.commits === 0
          ? t('dashboard.empty.git')
          : t('dashboard.gitDesc', { repos: s.git.repositories, commits: s.git.commits }),
    },
    {
      key: 'openIssues',
      icon: 'bx-bug',
      title: t('dashboard.widgets.openIssues'),
      main: String(s.openIssues),
      sub: s.openIssues === 0 ? t('dashboard.empty.issues') : t('dashboard.openIssuesDesc', { count: s.openIssues }),
    },
  ]
})

function openCreate() {
  formProject.value = null
  createOpen.value = true
}

function onManageEdit(project: projects.Project) {
  manageOpen.value = false
  formProject.value = project
  createOpen.value = true
}

function onFormClose() {
  createOpen.value = false
  formProject.value = null
}

function activityLabel(action: string): string {
  const key = ACTIVITY_LABELS[action]
  return key ? t(key) : action
}

function formatTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  const localeId = ui.locale === 'id' ? 'id-ID' : 'en-US'
  try {
    return new Intl.DateTimeFormat(localeId, { dateStyle: 'medium', timeStyle: 'short' }).format(date)
  } catch {
    return iso
  }
}
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.dashboard.title')" :description="t('pages.dashboard.description')" />

    <div v-if="pageLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('dashboard.loading') }}
    </div>

    <div v-else-if="store.error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('projectSwitcher.switchError') }}</p>
      <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ store.error }}</p>
      <button
        type="button"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="store.loadProjects()"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <EmptyState
      v-else-if="store.projects.length === 0"
      icon="bx-folder-open"
      :title="t('dashboard.emptyTitle')"
      :description="t('dashboard.emptyBody')"
    >
      <div class="mt-4 flex flex-wrap items-center justify-center gap-2">
        <button
          type="button"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
          @click="openCreate"
        >
          <i class="bx bx-plus" aria-hidden="true"></i>
          {{ t('dashboard.createProject') }}
        </button>
        <RouterLink
          :to="{ name: 'convert' }"
          data-action="open-convert"
          class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        >
          <i class="bx bx-import" aria-hidden="true"></i>
          {{ t('dashboard.convertButton') }}
        </RouterLink>
      </div>
    </EmptyState>

    <EmptyState
      v-else-if="!store.activeProject"
      icon="bx-archive"
      :title="t('dashboard.noActiveTitle')"
      :description="t('dashboard.noActiveBody')"
    >
      <button
        type="button"
        class="mt-4 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="manageOpen = true"
      >
        <i class="bx bx-detail" aria-hidden="true"></i>
        {{ t('dashboard.manageProjects') }}
      </button>
    </EmptyState>

    <div v-else class="flex flex-col gap-5">
      <div class="flex flex-wrap items-center gap-2">
        <p class="text-[13px] text-mf-muted">
          {{ t('dashboard.activeProject', { name: store.activeProject.name }) }}
        </p>
        <RouterLink
          :to="{ name: 'convert' }"
          data-action="open-convert"
          class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        >
          <i class="bx bx-import" aria-hidden="true"></i>
          {{ t('dashboard.convertButton') }}
        </RouterLink>
        <div
          v-if="lastConversion"
          data-widget="lastConversion"
          class="flex items-center gap-2 rounded-md border border-mf-border bg-mf-surface px-2.5 py-1 text-[12px] text-mf-muted"
        >
          <span>{{ t('dashboard.lastConversion.title') }}:</span>
          <span class="font-medium text-mf-text">{{ t('convert.status.' + lastConversion.status) }}</span>
          <RouterLink :to="{ name: 'convert' }" class="font-medium text-mf-primary hover:underline">
            {{ t('dashboard.lastConversion.open') }}
          </RouterLink>
        </div>
      </div>

      <div v-if="summaryLoading && !summary" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
        {{ t('dashboard.loading') }}
      </div>

      <div v-else-if="summaryError" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
        <p class="text-[13px] font-medium text-mf-danger">{{ t('dashboard.loadError') }}</p>
        <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ summaryError }}</p>
        <button
          type="button"
          class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
          @click="loadSummary()"
        >
          <i class="bx bx-refresh" aria-hidden="true"></i>
          {{ t('common.retry') }}
        </button>
      </div>

      <template v-else-if="summary">
        <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <h3 class="text-[15px] font-semibold text-mf-text">{{ t('dashboard.overallProgress') }}</h3>
            <span class="font-mono text-xl font-semibold text-mf-text">{{ summary.overallProgress }}%</span>
          </div>
          <div
            class="mt-2 h-2 w-full overflow-hidden rounded-full bg-mf-app"
            role="progressbar"
            :aria-label="t('dashboard.overallProgress')"
            aria-valuemin="0"
            aria-valuemax="100"
            :aria-valuenow="summary.overallProgress"
          >
            <div class="h-full rounded-full bg-mf-primary" :style="{ width: summary.overallProgress + '%' }"></div>
          </div>

          <h4 class="mt-4 text-[11px] font-medium uppercase tracking-wide text-mf-muted">
            {{ t('dashboard.checklistTitle') }}
          </h4>
          <ul class="mt-2 grid grid-cols-1 gap-x-6 gap-y-1.5 sm:grid-cols-2">
            <li v-for="item in summary.checklist" :key="item.key" class="flex items-center gap-2 text-[13px]">
              <i
                class="bx text-base shrink-0"
                :class="item.achieved ? 'bx-check-circle text-mf-success' : 'bx-circle text-mf-muted'"
                aria-hidden="true"
              ></i>
              <span class="min-w-0 flex-1 truncate" :class="item.achieved ? 'text-mf-text' : 'text-mf-muted'">
                {{ t('dashboard.checklist.' + item.key) }}
              </span>
              <span class="shrink-0 font-mono text-[11px] text-mf-muted">{{ item.weight }}%</span>
              <span class="sr-only">
                {{ item.achieved ? t('dashboard.checklistDone') : t('dashboard.checklistPending') }}
              </span>
            </li>
          </ul>
        </section>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <article
            v-for="widget in widgets"
            :key="widget.key"
            :data-widget="widget.key"
            class="rounded-lg border border-mf-border bg-mf-surface p-4"
          >
            <div class="flex items-center gap-2 text-mf-muted">
              <i class="bx text-base" :class="widget.icon" aria-hidden="true"></i>
              <h3 class="text-[11px] font-medium uppercase tracking-wide">{{ widget.title }}</h3>
            </div>
            <p class="mt-2 font-mono text-xl font-semibold text-mf-text">{{ widget.main }}</p>
            <p class="mt-1 text-[11px] text-mf-muted">{{ widget.sub }}</p>
            <RouterLink
              v-if="widget.key === 'ai'"
              to="/agent"
              data-action="open-agent-console"
              class="mt-2 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-app"
            >
              <i class="bx bx-bot" aria-hidden="true"></i>
              {{ t('agent.headerButton') }}
            </RouterLink>
            <button
              v-if="widget.key === 'git'"
              type="button"
              data-action="open-git-dashboard"
              class="mt-2 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-app"
              @click="ui.gitDialogOpen = true"
            >
              <i class="bx bx-git-branch" aria-hidden="true"></i>
              {{ t('git.openPanel') }}
            </button>
          </article>
        </div>

        <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
          <div class="mb-3 flex items-center gap-2 text-mf-muted">
            <i class="bx bx-history text-base" aria-hidden="true"></i>
            <h3 class="text-[15px] font-semibold text-mf-text">{{ t('dashboard.recentActivities') }}</h3>
          </div>
          <p v-if="summary.recentActivities.length === 0" class="text-[13px] text-mf-muted">
            {{ t('dashboard.empty.activities') }}
          </p>
          <ul v-else class="flex flex-col divide-y divide-mf-border">
            <li v-for="activity in summary.recentActivities" :key="activity.id" class="flex flex-wrap items-center gap-x-3 gap-y-0.5 py-2 text-[13px]">
              <span class="min-w-0 flex-1 truncate text-mf-text">{{ activityLabel(activity.action) }}</span>
              <span class="text-[11px] text-mf-muted">{{ activity.actor }}</span>
              <time class="font-mono text-[11px] text-mf-muted" :datetime="activity.createdAt">
                {{ formatTime(activity.createdAt) }}
              </time>
            </li>
          </ul>
        </section>
      </template>
    </div>

    <ProjectFormModal v-if="createOpen" :project="formProject" @close="onFormClose" @saved="onFormClose" />
    <ManageProjectsModal v-if="manageOpen" @close="manageOpen = false" @edit="onManageEdit" />
  </section>
</template>
