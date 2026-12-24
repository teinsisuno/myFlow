<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  ArchitectureDiagramsList,
  ArchitectureMessagesList,
  ArchitectureModulesList,
  DecisionsList,
} from '../../wailsjs/go/main/App'
import type { architecture } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import { t } from '../i18n'
import { useProjectStore } from '../stores/project'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import ChatPanel from '../components/architecture/ChatPanel.vue'
import DecisionsPanel from '../components/architecture/DecisionsPanel.vue'
import ModulesPanel from '../components/architecture/ModulesPanel.vue'
import DiagramPanel from '../components/architecture/DiagramPanel.vue'
import ExportPanel from '../components/architecture/ExportPanel.vue'

type RightTab = 'decisions' | 'modules' | 'diagrams' | 'export'
const RIGHT_TABS: RightTab[] = ['decisions', 'modules', 'diagrams', 'export']

const store = useProjectStore()
const rightTab = ref<RightTab>('decisions')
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
            {{ t('architecture.tabs.' + tab) }}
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
            @changed="reload"
            @retry="reload"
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
          <ExportPanel v-else :key="'exp-' + project.id" :project-id="project.id" />
        </div>
      </aside>
    </div>
  </section>
</template>
