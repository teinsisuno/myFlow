<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { projects } from '../../../wailsjs/go/models'
import { toApiError } from '../../lib/api'
import { t } from '../../i18n'
import { useProjectStore } from '../../stores/project'
import ProjectFormModal from './ProjectFormModal.vue'
import ManageProjectsModal from './ManageProjectsModal.vue'

const store = useProjectStore()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const actionError = ref<string | null>(null)
const busyId = ref<string | null>(null)
const formOpen = ref(false)
const formProject = ref<projects.Project | null>(null)
const manageOpen = ref(false)

const activeName = computed(() => store.activeProject?.name ?? t('projectSwitcher.noProject'))

function toggle() {
  actionError.value = null
  open.value = !open.value
}

function close() {
  open.value = false
}

async function choose(id: string) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = id
  try {
    await store.setActiveProject(id)
    close()
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}

async function restoreArchived(project: projects.Project) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = project.id
  try {
    await store.restore(project.id)
    close()
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}

function openCreate() {
  open.value = false
  formProject.value = null
  formOpen.value = true
}

function openManage() {
  open.value = false
  manageOpen.value = true
}

function onFormClose() {
  formOpen.value = false
  formProject.value = null
}

function onFormSaved() {
  formOpen.value = false
  formProject.value = null
}

function onEdit(project: projects.Project) {
  manageOpen.value = false
  formProject.value = project
  formOpen.value = true
}

function onDocumentClick(event: MouseEvent) {
  if (!open.value) return
  if (root.value && !root.value.contains(event.target as Node)) {
    close()
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && open.value) {
    close()
  }
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  document.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div ref="root" class="relative">
    <button
      type="button"
      class="flex w-full items-center gap-2 rounded-md border border-mf-border bg-mf-app px-2.5 py-2 text-left text-[13px] text-mf-text transition-colors hover:border-mf-primary/60"
      :aria-label="t('projectSwitcher.toggleAria')"
      aria-haspopup="menu"
      :aria-expanded="open ? 'true' : 'false'"
      @click="toggle"
    >
      <i class="bx bx-folder-open shrink-0 text-mf-muted" aria-hidden="true"></i>
      <span class="min-w-0 flex-1 truncate">{{ activeName }}</span>
      <i
        class="bx shrink-0 text-base text-mf-muted"
        :class="open ? 'bx-chevron-up' : 'bx-chevron-down'"
        aria-hidden="true"
      ></i>
    </button>

    <div
      v-if="open"
      role="menu"
      class="absolute left-0 top-full z-30 mt-1 flex w-64 flex-col rounded-md border border-mf-border bg-mf-surface p-1 shadow-xl"
    >
      <p v-if="actionError" role="alert" class="px-2 py-1.5 text-[11px] text-mf-danger">{{ actionError }}</p>

      <div v-if="store.loading && !store.loaded" class="px-2 py-2 text-[13px] text-mf-muted">
        {{ t('projectSwitcher.loading') }}
      </div>
      <div v-else-if="store.error" class="flex flex-col gap-1 px-2 py-2">
        <p role="alert" class="text-[11px] text-mf-danger">{{ store.error }}</p>
        <button
          type="button"
          class="self-start rounded border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-app"
          @click="store.loadProjects()"
        >
          {{ t('common.retry') }}
        </button>
      </div>

      <template v-else>
        <p class="px-2 pb-1 pt-1.5 text-[11px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('projectSwitcher.activeSection') }}
        </p>
        <p v-if="store.activeProjects.length === 0" class="px-2 py-1 text-[11px] text-mf-muted">
          {{ t('projectSwitcher.noProjectHint') }}
        </p>
        <button
          v-for="p in store.activeProjects"
          :key="p.id"
          type="button"
          role="menuitemradio"
          :aria-checked="p.id === store.activeProjectId ? 'true' : 'false'"
          class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px] transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
          :class="p.id === store.activeProjectId ? 'font-medium text-mf-primary' : 'text-mf-text'"
          :disabled="busyId !== null"
          @click="choose(p.id)"
        >
          <i
            class="bx w-4 shrink-0 text-base"
            :class="p.id === store.activeProjectId ? 'bx-check-circle' : 'bx-circle text-mf-muted'"
            aria-hidden="true"
          ></i>
          <span class="min-w-0 flex-1 truncate">{{ p.name }}</span>
        </button>

        <template v-if="store.archivedProjects.length > 0">
          <p
            class="mt-1 border-t border-mf-border px-2 pb-1 pt-2 text-[11px] font-medium uppercase tracking-wide text-mf-muted"
          >
            {{ t('projectSwitcher.archivedSection') }}
          </p>
          <div v-for="p in store.archivedProjects" :key="p.id" class="flex items-center gap-1 px-2 py-1">
            <span class="min-w-0 flex-1 truncate text-[13px] text-mf-muted">{{ p.name }}</span>
            <button
              type="button"
              class="rounded px-1.5 py-0.5 text-[11px] font-medium text-mf-primary transition-colors hover:bg-mf-app disabled:opacity-60"
              :disabled="busyId !== null"
              @click="restoreArchived(p)"
            >
              {{ t('projectManage.restore') }}
            </button>
          </div>
        </template>

        <div class="mt-1 border-t border-mf-border pt-1">
          <button
            type="button"
            role="menuitem"
            class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px] text-mf-text transition-colors hover:bg-mf-app"
            @click="openCreate"
          >
            <i class="bx bx-plus" aria-hidden="true"></i>{{ t('projectSwitcher.newProject') }}
          </button>
          <button
            type="button"
            role="menuitem"
            class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px] text-mf-text transition-colors hover:bg-mf-app"
            @click="openManage"
          >
            <i class="bx bx-detail" aria-hidden="true"></i>{{ t('projectSwitcher.manageProjects') }}
          </button>
        </div>
      </template>
    </div>

    <ProjectFormModal v-if="formOpen" :project="formProject" @close="onFormClose" @saved="onFormSaved" />
    <ManageProjectsModal v-if="manageOpen" @close="manageOpen = false" @edit="onEdit" />
  </div>
</template>
