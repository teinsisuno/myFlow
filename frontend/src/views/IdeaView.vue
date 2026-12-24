<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { AcceptanceCriteriaList, RequirementsList, UserStoriesList } from '../../wailsjs/go/main/App'
import type { idea } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import { t } from '../i18n'
import { useProjectStore } from '../stores/project'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import IdeaForm from '../components/idea/IdeaForm.vue'
import RequirementsPanel from '../components/idea/RequirementsPanel.vue'
import UserStoriesPanel from '../components/idea/UserStoriesPanel.vue'
import AcceptanceCriteriaPanel from '../components/idea/AcceptanceCriteriaPanel.vue'

type TabKey = 'idea' | 'requirements' | 'stories' | 'criteria'
const TABS: TabKey[] = ['idea', 'requirements', 'stories', 'criteria']

const store = useProjectStore()
const activeTab = ref<TabKey>('idea')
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
    if (projectId) void loadLists(projectId)
  },
  { immediate: true },
)

function tabCount(tab: TabKey): number | null {
  switch (tab) {
    case 'requirements':
      return requirements.value.length
    case 'stories':
      return stories.value.length
    case 'criteria':
      return criteria.value.length
    default:
      return null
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
          {{ t('idea.tabs.' + tab) }}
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
          v-else
          :project-id="project.id"
          :items="criteria"
          :requirements="requirements"
          :stories="stories"
          :loading="listsLoading"
          :error="listsError"
          @changed="reloadLists"
          @retry="reloadLists"
        />
      </div>
    </div>
  </section>
</template>
