<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../i18n'
import { useProjectStore } from '../stores/project'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import AgentConsole from '../components/agent/AgentConsole.vue'

const store = useProjectStore()
const project = computed(() => store.activeProject)
const pageLoading = computed(() => !store.loaded && !store.error)
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.agent.title')" :description="t('pages.agent.description')" />

    <div v-if="pageLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('common.loading') }}
    </div>

    <div v-else-if="store.error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('dashboard.loadError') }}</p>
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
      icon="bx-bot"
      :title="t('idea.noProjectTitle')"
      :description="t('idea.noProjectBody')"
    />

    <AgentConsole v-else :key="'agent-' + project.id" :project-id="project.id" />
  </section>
</template>
