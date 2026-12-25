<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  ArchitectureAiGenerate,
  ArchitectureDiagramsList,
  ArchitectureMessagesList,
  ArchitectureModulesList,
  DecisionsList,
} from '../../wailsjs/go/main/App'
import type { architecture, features } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import { t } from '../i18n'
import { useAiFeaturesStore } from '../stores/aiFeatures'
import { useProjectStore } from '../stores/project'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import AiUnavailableNotice from '../components/ai/AiUnavailableNotice.vue'
import AiGenerationNotice from '../components/ai/AiGenerationNotice.vue'
import AiProposalPanel from '../components/ai/AiProposalPanel.vue'
import ChatPanel from '../components/architecture/ChatPanel.vue'
import DecisionsPanel from '../components/architecture/DecisionsPanel.vue'
import ModulesPanel from '../components/architecture/ModulesPanel.vue'
import DiagramPanel from '../components/architecture/DiagramPanel.vue'
import ExportPanel from '../components/architecture/ExportPanel.vue'

type RightTab = 'decisions' | 'modules' | 'diagrams' | 'export' | 'ai'
const RIGHT_TABS: RightTab[] = ['decisions', 'modules', 'diagrams', 'export', 'ai']

const store = useProjectStore()
const ai = useAiFeaturesStore()
const rightTab = ref<RightTab>('decisions')
const decisionDraft = ref<{ title: string; description: string; rationale: string } | null>(null)
const archAiBusy = ref<string | null>(null)
const archAiError = ref<string | null>(null)
const archAiResult = ref<features.GenerationResult | null>(null)
const archAiInstruction = ref('')
const archAiDone = computed(() =>
  archAiResult.value?.valid ? t('ai.architecture.resultDone') : null,
)
const aiProposals = computed(() =>
  ai.proposals.filter((p) => p.type === 'decision' || p.type === 'architecture_diagram'),
)
const messages = ref<architecture.Message[]>([])
const decisions = ref<architecture.Decision[]>([])
const modules = ref<architecture.Module[]>([])
const diagrams = ref<architecture.Diagram[]>([])
const listsLoading = ref(false)
const listsError = ref<string | null>(null)

const project = computed(() => store.activeProject)
const pageLoading = computed(() => !store.loaded && !store.error)

let requestSeq = 0

async function loadCollections(projectId: string) {
  const token = ++requestSeq
  listsLoading.value = true
  listsError.value = null
  try {
    const [msgs, decs, mods, diags] = await Promise.all([
      call(ArchitectureMessagesList, projectId, ''),
      call(DecisionsList, projectId, ''),
      call(ArchitectureModulesList, projectId),
      call(ArchitectureDiagramsList, projectId),
    ])
    // Respons proyek lama yang tiba setelah pengguna berpindah proyek diabaikan.
    if (token !== requestSeq) return
    messages.value = Array.isArray(msgs) ? msgs : []
    decisions.value = Array.isArray(decs) ? decs : []
    modules.value = Array.isArray(mods) ? mods : []
    diagrams.value = Array.isArray(diags) ? diags : []
  } catch (e) {
    if (token !== requestSeq) return
    listsError.value = toApiError(e).message
  } finally {
    if (token === requestSeq) listsLoading.value = false
  }
}

function reload() {
  const projectId = store.activeProject?.id
  if (projectId) void loadCollections(projectId)
}

function rightTabLabel(tab: RightTab): string {
  return tab === 'ai' ? t('ai.architecture.aiTab') : t('architecture.tabs.' + tab)
}

function onDecisionFromMessage(message: architecture.Message) {
  const content = message.content.trim()
  const firstLine = content.split('\n')[0] ?? ''
  decisionDraft.value = {
    title: firstLine.replace(/[#>*`_-]/g, '').trim().slice(0, 200) || t('ai.architecture.decisionFromMessage'),
    description: content.slice(0, 4000),
    rationale: '',
  }
  rightTab.value = 'decisions'
}

async function runArchAi(action: 'extract_decisions' | 'generate_diagram') {
  const projectId = store.activeProject?.id
  if (!projectId || archAiBusy.value || !ai.configured) return
  archAiBusy.value = action
  archAiError.value = null
  archAiResult.value = null
  try {
    const request = {
      action,
      messageId: '',
      instruction: archAiInstruction.value.trim(),
      language: '',
    } as unknown as features.ArchitectureAiRequest
    const res = await call(ArchitectureAiGenerate, projectId, request)
    if (projectId !== store.activeProject?.id) return
    archAiResult.value = res
    if (res.valid) {
      await ai.refresh(projectId)
      reload()
    }
  } catch (e) {
    if (projectId === store.activeProject?.id) archAiError.value = toApiError(e).message
  } finally {
    if (archAiBusy.value === action) archAiBusy.value = null
  }
}

watch(
  () => store.activeProject?.id ?? null,
  (projectId) => {
    requestSeq++
    messages.value = []
    decisions.value = []
    modules.value = []
    diagrams.value = []
    listsError.value = null
    listsLoading.value = false
    decisionDraft.value = null
    archAiBusy.value = null
    archAiError.value = null
    archAiResult.value = null
    archAiInstruction.value = ''
    void ai.loadForProject(projectId ?? null, true)
    if (projectId) void loadCollections(projectId)
  },
  { immediate: true },
)
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.architecture.title')" :description="t('pages.architecture.description')" />

    <div v-if="pageLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('architecture.loading') }}
    </div>

    <div v-else-if="store.error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('architecture.loadError') }}</p>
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
      icon="bx-chat"
      :title="t('architecture.noProjectTitle')"
      :description="t('architecture.noProjectBody')"
    />

    <div
      v-else
      class="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,7fr)_minmax(340px,3fr)]"
    >
      <ChatPanel
        :key="'chat-' + project.id"
        :project-id="project.id"
        :messages="messages"
        :loading="listsLoading"
        :error="listsError"
        @changed="reload"
        @retry="reload"
        @decision-from-message="onDecisionFromMessage"
      />

      <aside class="flex min-w-0 flex-col rounded-lg border border-mf-border bg-mf-surface">
        <div
          role="tablist"
          :aria-label="t('architecture.rightPanelLabel')"
          class="flex flex-wrap gap-1 border-b border-mf-border p-2"
        >
          <button
            v-for="tab in RIGHT_TABS"
            :id="'arch-tab-' + tab"
            :key="tab"
            type="button"
            role="tab"
            :data-right-tab="tab"
            :aria-selected="rightTab === tab"
            :aria-controls="'arch-panel-' + tab"
            class="rounded-md px-2.5 py-1.5 text-[12px] font-medium transition-colors"
            :class="
              rightTab === tab
                ? 'bg-mf-primary/15 text-mf-primary'
                : 'text-mf-muted hover:bg-mf-app hover:text-mf-text'
            "
            @click="rightTab = tab"
          >
            {{ rightTabLabel(tab) }}
            <span
              v-if="tab === 'ai' && aiProposals.length > 0"
              data-arch-ai-badge
              class="ml-1 rounded-full bg-mf-app px-1.5 font-mono text-[10px] text-mf-muted"
            >
              {{ aiProposals.length }}
            </span>
          </button>
        </div>

        <div
          :id="'arch-panel-' + rightTab"
          role="tabpanel"
          :aria-labelledby="'arch-tab-' + rightTab"
          class="min-h-0 flex-1 p-4"
        >
          <DecisionsPanel
            v-if="rightTab === 'decisions'"
            :key="'dec-' + project.id"
            :project-id="project.id"
            :items="decisions"
            :loading="listsLoading"
            :error="listsError"
            :seed="decisionDraft"
            @changed="reload"
            @retry="reload"
            @seed-consumed="decisionDraft = null"
          />
          <ModulesPanel
            v-else-if="rightTab === 'modules'"
            :key="'mod-' + project.id"
            :project-id="project.id"
            :items="modules"
            :loading="listsLoading"
            :error="listsError"
            @changed="reload"
            @retry="reload"
          />
          <DiagramPanel
            v-else-if="rightTab === 'diagrams'"
            :key="'dg-' + project.id"
            :project-id="project.id"
            :items="diagrams"
            :loading="listsLoading"
            :error="listsError"
            @changed="reload"
            @retry="reload"
          />
          <ExportPanel v-else-if="rightTab === 'export'" :key="'exp-' + project.id" :project-id="project.id" />
          <div v-else data-arch-ai-panel class="flex flex-col gap-3">
            <h3 class="text-[13px] font-semibold text-mf-text">{{ t('ai.architecture.aiActionsLabel') }}</h3>
            <AiUnavailableNotice :status="ai.status" />
            <template v-if="ai.status && ai.configured">
              <label for="arch-ai-instruction" class="text-[11px] font-medium text-mf-muted">
                {{ t('ai.architecture.instructionLabel') }}
              </label>
              <textarea
                id="arch-ai-instruction"
                v-model="archAiInstruction"
                rows="2"
                :placeholder="t('ai.architecture.instructionPlaceholder')"
                class="rounded-md border border-mf-border bg-mf-app px-2.5 py-2 text-[12px] text-mf-text"
              ></textarea>
              <div class="flex flex-wrap gap-1.5">
                <button
                  type="button"
                  data-action="arch-ai-extract"
                  :disabled="archAiBusy !== null"
                  class="inline-flex items-center gap-1.5 rounded-md border border-mf-primary/50 bg-mf-primary/10 px-2.5 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-primary/20 disabled:opacity-60"
                  @click="runArchAi('extract_decisions')"
                >
                  <i class="bx bx-sparkles" aria-hidden="true"></i>
                  {{ t('ai.architecture.extract') }}
                </button>
                <button
                  type="button"
                  data-action="arch-ai-diagram"
                  :disabled="archAiBusy !== null"
                  class="inline-flex items-center gap-1.5 rounded-md border border-mf-primary/50 bg-mf-primary/10 px-2.5 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-primary/20 disabled:opacity-60"
                  @click="runArchAi('generate_diagram')"
                >
                  <i class="bx bx-network-chart" aria-hidden="true"></i>
                  {{ t('ai.architecture.diagram') }}
                </button>
              </div>
            </template>
            <AiGenerationNotice
              :loading="archAiBusy !== null"
              :error="archAiError"
              :result="archAiResult"
              :done-message="archAiDone"
              :loading-text="t('ai.architecture.running')"
            />
            <section class="flex flex-col gap-2 border-t border-mf-border pt-3">
              <h4 class="text-[12px] font-semibold text-mf-text">{{ t('ai.proposal.title') }}</h4>
              <AiProposalPanel
                :project-id="project.id"
                :proposals="aiProposals"
                :loading="ai.proposalsLoading"
                :error="ai.error"
                @decided="reload"
              />
            </section>
          </div>
        </div>
      </aside>
    </div>
  </section>
</template>
