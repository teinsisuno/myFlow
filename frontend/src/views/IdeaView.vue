<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { AcceptanceCriteriaList, IdeaAiGenerate, RequirementsList, UserStoriesList } from '../../wailsjs/go/main/App'
import type { features, idea } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import { renderMarkdown } from '../lib/markdown'
import { t } from '../i18n'
import { useAiFeaturesStore } from '../stores/aiFeatures'
import { useProjectStore } from '../stores/project'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import ModalDialog from '../components/common/ModalDialog.vue'
import AiUnavailableNotice from '../components/ai/AiUnavailableNotice.vue'
import AiGenerationNotice from '../components/ai/AiGenerationNotice.vue'
import IdeaForm from '../components/idea/IdeaForm.vue'
import RequirementsPanel from '../components/idea/RequirementsPanel.vue'
import UserStoriesPanel from '../components/idea/UserStoriesPanel.vue'
import AcceptanceCriteriaPanel from '../components/idea/AcceptanceCriteriaPanel.vue'
import IdeaAiProposals from '../components/idea/IdeaAiProposals.vue'

type TabKey = 'idea' | 'requirements' | 'stories' | 'criteria' | 'ai'
const TABS: TabKey[] = ['idea', 'requirements', 'stories', 'criteria', 'ai']

const AI_ACTIONS: Array<{ action: string; labelKey: string }> = [
  { action: 'analyze', labelKey: 'ai.idea.analyze' },
  { action: 'refine_requirement', labelKey: 'ai.idea.refine' },
  { action: 'detect_missing', labelKey: 'ai.idea.missing' },
  { action: 'generate_stories', labelKey: 'ai.idea.stories' },
  { action: 'generate_criteria', labelKey: 'ai.idea.criteria' },
  { action: 'generate_document', labelKey: 'ai.idea.document' },
]

const store = useProjectStore()
const ai = useAiFeaturesStore()
const activeTab = ref<TabKey>('idea')

// --- Aksi AI The Idea (sesi 14) ---
const aiBusy = ref<string | null>(null)
const aiError = ref<string | null>(null)
const aiResult = ref<features.GenerationResult | null>(null)
const aiDocPreview = ref('')
const aiModal = ref<{ action: string; labelKey: string } | null>(null)
const aiInstruction = ref('')
const aiRefineRequirementId = ref('')
const aiDoneMessage = computed(() => (aiResult.value?.valid ? t('ai.idea.resultDone') : null))
const requirements = ref<idea.Requirement[]>([])
const stories = ref<idea.UserStory[]>([])
const criteria = ref<idea.AcceptanceCriterion[]>([])
const listsLoading = ref(false)
const listsError = ref<string | null>(null)

const project = computed(() => store.activeProject)
const pageLoading = computed(() => !store.loaded && !store.error)

let requestSeq = 0

async function loadLists(projectId: string) {
  const token = ++requestSeq
  listsLoading.value = true
  listsError.value = null
  try {
    const [reqs, sts, acs] = await Promise.all([
      call(RequirementsList, projectId, '', ''),
      call(UserStoriesList, projectId),
      call(AcceptanceCriteriaList, projectId),
    ])
    // Respons proyek lama yang tiba setelah pengguna berpindah proyek diabaikan.
    if (token !== requestSeq) return
    requirements.value = Array.isArray(reqs) ? reqs : []
    stories.value = Array.isArray(sts) ? sts : []
    criteria.value = Array.isArray(acs) ? acs : []
  } catch (e) {
    if (token !== requestSeq) return
    listsError.value = toApiError(e).message
  } finally {
    if (token === requestSeq) listsLoading.value = false
  }
}

function reloadLists() {
  const projectId = store.activeProject?.id
  if (projectId) void loadLists(projectId)
}

watch(
  () => store.activeProject?.id ?? null,
  (projectId) => {
    requestSeq++
    requirements.value = []
    stories.value = []
    criteria.value = []
    listsError.value = null
    listsLoading.value = false
    aiBusy.value = null
    aiError.value = null
    aiResult.value = null
    aiDocPreview.value = ''
    aiModal.value = null
    void ai.loadForProject(projectId ?? null, true)
    if (projectId) void loadLists(projectId)
  },
  { immediate: true },
)

function tabLabel(tab: TabKey): string {
  return tab === 'ai' ? t('ai.idea.tab') : t('idea.tabs.' + tab)
}

function tabCount(tab: TabKey): number | null {
  switch (tab) {
    case 'requirements':
      return requirements.value.length
    case 'stories':
      return stories.value.length
    case 'criteria':
      return criteria.value.length
    case 'ai':
      return ai.pendingCount
    default:
      return null
  }
}

function openAiAction(action: string, labelKey: string) {
  if (!ai.configured || aiBusy.value) return
  aiInstruction.value = ''
  aiRefineRequirementId.value = ''
  aiModal.value = { action, labelKey }
}

function closeAiModal() {
  aiModal.value = null
}

async function runAiAction() {
  const modal = aiModal.value
  const projectId = store.activeProject?.id
  if (!modal || !projectId || aiBusy.value) return
  const action = modal.action
  const request = {
    action,
    instruction: aiInstruction.value.trim(),
    requirementId: action === 'refine_requirement' ? aiRefineRequirementId.value : '',
    language: '',
  } as unknown as features.IdeaAiRequest
  aiModal.value = null
  aiBusy.value = action
  aiError.value = null
  aiResult.value = null
  aiDocPreview.value = ''
  try {
    const res = await call(IdeaAiGenerate, projectId, request)
    if (projectId !== store.activeProject?.id) return
    aiResult.value = res
    if (res.valid) {
      await ai.refresh(projectId)
      const doc = res.data?.document
      if (typeof doc === 'string' && doc.trim() !== '') aiDocPreview.value = doc
      reloadLists()
    }
  } catch (e) {
    if (projectId === store.activeProject?.id) aiError.value = toApiError(e).message
  } finally {
    if (aiBusy.value === action) aiBusy.value = null
  }
}
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.idea.title')" :description="t('pages.idea.description')" />

    <div v-if="pageLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('idea.loading') }}
    </div>

    <div v-else-if="store.error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('idea.loadError') }}</p>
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
      v-else-if="!project"
      icon="bx-bulb"
      :title="t('idea.noProjectTitle')"
      :description="t('idea.noProjectBody')"
    />

    <div v-else class="flex flex-col gap-4">
      <section
        data-idea-ai-actions
        class="flex flex-col gap-2 rounded-lg border border-mf-border bg-mf-surface p-3"
      >
        <h3 class="flex items-center gap-1.5 text-[13px] font-semibold text-mf-text">
          <i class="bx bx-sparkles text-mf-primary" aria-hidden="true"></i>
          {{ t('ai.idea.actionsLabel') }}
        </h3>
        <AiUnavailableNotice :status="ai.status" />
        <div
          v-if="ai.status && ai.configured"
          role="group"
          :aria-label="t('ai.idea.actionsLabel')"
          class="flex flex-wrap gap-1.5"
        >
          <button
            v-for="a in AI_ACTIONS"
            :key="a.action"
            type="button"
            :data-ai-action="a.action"
            :disabled="aiBusy !== null"
            class="inline-flex items-center gap-1.5 rounded-md border border-mf-primary/50 bg-mf-primary/10 px-2.5 py-1.5 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-primary/20 disabled:cursor-not-allowed disabled:opacity-60"
            @click="openAiAction(a.action, a.labelKey)"
          >
            <i class="bx bx-sparkles" aria-hidden="true"></i>
            {{ t(a.labelKey) }}
          </button>
        </div>
        <AiGenerationNotice
          :loading="aiBusy !== null"
          :error="aiError"
          :result="aiResult"
          :done-message="aiDoneMessage"
          :loading-text="t('ai.idea.running')"
        />
        <div v-if="aiDocPreview" data-ai-doc-preview class="flex flex-col gap-1">
          <h4 class="text-[12px] font-semibold text-mf-text">{{ t('ai.idea.documentPreview') }}</h4>
          <div
            class="markdown-body max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-md border border-mf-border bg-mf-app p-3 text-[12px] text-mf-text"
            v-html="renderMarkdown(aiDocPreview)"
          ></div>
          <p class="text-[11px] text-mf-muted">{{ t('ai.idea.documentExportNote') }}</p>
        </div>
      </section>

      <div
        role="tablist"
        :aria-label="t('idea.tabsLabel')"
        class="flex flex-wrap items-center gap-1 border-b border-mf-border"
      >
        <button
          v-for="tab in TABS"
          :id="'idea-tab-' + tab"
          :key="tab"
          type="button"
          role="tab"
          :data-tab="tab"
          :aria-selected="activeTab === tab"
          :aria-controls="'idea-panel-' + tab"
          class="-mb-px inline-flex items-center gap-1.5 border-b-2 px-3 py-2 text-[13px] font-medium transition-colors"
          :class="
            activeTab === tab
              ? 'border-mf-primary text-mf-text'
              : 'border-transparent text-mf-muted hover:text-mf-text'
          "
          @click="activeTab = tab"
        >
          {{ tabLabel(tab) }}
          <span
            v-if="tabCount(tab) !== null"
            class="rounded-full bg-mf-app px-1.5 font-mono text-[11px] text-mf-muted"
          >
            {{ tabCount(tab) }}
          </span>
        </button>
      </div>

      <div :id="'idea-panel-' + activeTab" role="tabpanel" :aria-labelledby="'idea-tab-' + activeTab">
        <IdeaForm v-if="activeTab === 'idea'" :key="'idea-' + project.id" :project-id="project.id" />
        <RequirementsPanel
          v-else-if="activeTab === 'requirements'"
          :project-id="project.id"
          :items="requirements"
          :loading="listsLoading"
          :error="listsError"
          @changed="reloadLists"
          @retry="reloadLists"
        />
        <UserStoriesPanel
          v-else-if="activeTab === 'stories'"
          :project-id="project.id"
          :items="stories"
          :requirements="requirements"
          :loading="listsLoading"
          :error="listsError"
          @changed="reloadLists"
          @retry="reloadLists"
        />
        <AcceptanceCriteriaPanel
          v-else-if="activeTab === 'criteria'"
          :project-id="project.id"
          :items="criteria"
          :requirements="requirements"
          :stories="stories"
          :loading="listsLoading"
          :error="listsError"
          @changed="reloadLists"
          @retry="reloadLists"
        />
        <IdeaAiProposals
          v-else
          :project-id="project.id"
          :requirements="requirements"
          :stories="stories"
          :criteria="criteria"
          :proposals="ai.proposals"
          :proposals-loading="ai.proposalsLoading"
          :proposals-error="ai.error"
          @changed="reloadLists"
        />
      </div>
    </div>

    <ModalDialog
      v-if="aiModal"
      :title="t('ai.idea.promptTitle', { action: t(aiModal.labelKey) })"
      @close="closeAiModal"
    >
      <div class="flex flex-col gap-3">
        <div v-if="aiModal.action === 'refine_requirement'" class="flex flex-col gap-1">
          <label for="idea-ai-refine-target" class="text-[11px] font-medium text-mf-muted">
            {{ t('ai.idea.refineTarget') }}
          </label>
          <select
            id="idea-ai-refine-target"
            v-model="aiRefineRequirementId"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
          >
            <option value="">{{ t('ai.idea.refineNone') }}</option>
            <option v-for="r in requirements" :key="r.id" :value="r.id">{{ r.title }}</option>
          </select>
        </div>
        <div class="flex flex-col gap-1">
          <label for="idea-ai-instruction" class="text-[11px] font-medium text-mf-muted">
            {{ t('ai.idea.instructionLabel') }}
          </label>
          <textarea
            id="idea-ai-instruction"
            v-model="aiInstruction"
            rows="3"
            :placeholder="t('ai.idea.instructionPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-2.5 py-2 text-[12px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="ai-cancel"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app"
            @click="closeAiModal"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-action="ai-run"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90"
            @click="runAiAction"
          >
            {{ t('ai.idea.run') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </section>
</template>
