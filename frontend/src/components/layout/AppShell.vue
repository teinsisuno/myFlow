<script setup lang="ts">
import { onBeforeUnmount, onMounted, watch } from 'vue'
import { RouterView } from 'vue-router'
import Sidebar from './Sidebar.vue'
import Header from './Header.vue'
import ActivityPanel from './ActivityPanel.vue'
import GitDialog from '../git/GitDialog.vue'
import SnapshotsDialog from '../versioning/SnapshotsDialog.vue'
import ProjectSwitcher from '../project/ProjectSwitcher.vue'
import { useUiStore } from '../../stores/ui'
import { useProjectStore } from '../../stores/project'
import { useTasksStore } from '../../stores/tasks'

const ui = useUiStore()
const projectStore = useProjectStore()
const tasksStore = useTasksStore()

watch(
  () => projectStore.activeProjectId,
  (id) => {
    ui.gitDialogOpen = false
    ui.snapshotsOpen = false
    void tasksStore.loadProject(id)
  },
  { immediate: true },
)

watch(
  () => tasksStore.badgeCount,
  (count) => {
    ui.activityCount = count
  },
  { immediate: true },
)

onMounted(() => {
  tasksStore.subscribe()
  void ui.loadPreferences()
  void projectStore.loadProjects()
})

onBeforeUnmount(() => {
  tasksStore.unsubscribe()
})
</script>

<template>
  <div class="flex h-full overflow-hidden bg-mf-app text-mf-text">
    <Sidebar>
      <template #project-switcher>
        <ProjectSwitcher />
      </template>
    </Sidebar>

    <div class="flex min-w-0 flex-1 flex-col">
      <Header />
      <main class="min-h-0 flex-1 overflow-y-auto">
        <RouterView />
      </main>
    </div>

    <ActivityPanel v-if="ui.activityPanelOpen" />

    <GitDialog
      v-if="ui.gitDialogOpen && projectStore.activeProject"
      :project-id="projectStore.activeProject.id"
      @close="ui.gitDialogOpen = false"
    />

    <SnapshotsDialog
      v-if="ui.snapshotsOpen && projectStore.activeProject"
      :project-id="projectStore.activeProject.id"
      @close="ui.snapshotsOpen = false"
    />
  </div>
</template>
