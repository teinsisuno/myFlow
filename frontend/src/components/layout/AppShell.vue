<script setup lang="ts">
import { onMounted } from 'vue'
import { RouterView } from 'vue-router'
import Sidebar from './Sidebar.vue'
import Header from './Header.vue'
import ActivityPanel from './ActivityPanel.vue'
import ProjectSwitcher from '../project/ProjectSwitcher.vue'
import { useUiStore } from '../../stores/ui'
import { useProjectStore } from '../../stores/project'

const ui = useUiStore()
const projectStore = useProjectStore()

onMounted(() => {
  void ui.loadPreferences()
  void projectStore.loadProjects()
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
  </div>
</template>
