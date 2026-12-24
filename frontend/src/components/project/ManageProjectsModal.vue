<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { projects } from '../../../wailsjs/go/models'
import { toApiError } from '../../lib/api'
import { t } from '../../i18n'
import { useProjectStore } from '../../stores/project'
import ModalDialog from '../common/ModalDialog.vue'

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'edit', project: projects.Project): void
}>()

const store = useProjectStore()
const deleteTarget = ref<projects.Project | null>(null)
const confirmName = ref('')
const busy = ref<string | null>(null)
const actionError = ref<string | null>(null)

const deleteMatches = computed(
  () => deleteTarget.value != null && confirmName.value.trim() === deleteTarget.value.name,
)
const deleteMismatch = computed(
  () => deleteTarget.value != null && confirmName.value.length > 0 && !deleteMatches.value,
)

onMounted(() => {
  if (!store.loaded) {
    void store.loadProjects()
  }
})

function startDelete(project: projects.Project) {
  actionError.value = null
  confirmName.value = ''
  deleteTarget.value = project
}

function backToList() {
  deleteTarget.value = null
  confirmName.value = ''
  actionError.value = null
}

async function run(actionKey: string, fn: () => Promise<void>) {
  if (busy.value) return
  actionError.value = null
  busy.value = actionKey
  try {
    await fn()
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busy.value = null
  }
}

function onArchive(project: projects.Project) {
  void run(`archive:${project.id}`, () => store.archive(project.id))
}

function onRestore(project: projects.Project) {
  void run(`restore:${project.id}`, () => store.restore(project.id))
}

function onDuplicate(project: projects.Project) {
  void run(`duplicate:${project.id}`, async () => {
    await store.duplicate(project.id)
  })
}

function onEdit(project: projects.Project) {
  emit('edit', project)
}

async function confirmDelete() {
  const target = deleteTarget.value
  if (!target || !deleteMatches.value || busy.value) return
  busy.value = 'delete'
  actionError.value = null
  try {
    await store.purge(target.id, confirmName.value.trim())
    emit('close')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busy.value = null
  }
}

const actionButtonClass =
  'inline-flex items-center gap-1 rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-surface disabled:cursor-not-allowed disabled:opacity-60'
</script>

<template>
  <ModalDialog v-if="deleteTarget" :title="t('projectManage.deleteTitle')" @close="backToList">
    <div class="flex flex-col gap-3">
      <p class="text-[13px] text-mf-text">
        {{ t('projectManage.deleteConfirm', { name: deleteTarget.name }) }}
      </p>
      <p class="text-[11px] text-mf-muted">{{ t('projectManage.deleteNote') }}</p>

      <div class="flex flex-col gap-1">
        <label for="delete-confirm-name" class="text-[11px] font-medium text-mf-muted">
          {{ t('projectManage.deleteInputLabel') }}
        </label>
        <input
          id="delete-confirm-name"
          v-model="confirmName"
          type="text"
          autocomplete="off"
          class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
        />
        <p v-if="deleteMismatch" role="alert" class="text-[11px] text-mf-danger">
          {{ t('projectManage.deleteMismatch') }}
        </p>
      </div>

      <p
        v-if="actionError"
        role="alert"
        class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ actionError }}
      </p>

      <div class="flex justify-end gap-2">
        <button
          type="button"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
          :disabled="busy === 'delete'"
          @click="backToList"
        >
          {{ t('projectManage.cancel') }}
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          :disabled="!deleteMatches || busy === 'delete'"
          @click="confirmDelete"
        >
          <i class="bx bx-trash" aria-hidden="true"></i>
          {{ busy === 'delete' ? t('projectManage.deleting') : t('projectManage.deleteSubmit') }}
        </button>
      </div>
    </div>
  </ModalDialog>

  <ModalDialog v-else :title="t('projectManage.title')" @close="emit('close')">
    <p
      v-if="actionError"
      role="alert"
      class="mb-3 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ actionError }}
    </p>

    <p v-if="store.loading && !store.loaded" role="status" class="text-[13px] text-mf-muted">
      {{ t('common.loading') }}
    </p>
    <p v-else-if="store.projects.length === 0" class="text-[13px] text-mf-muted">
      {{ t('projectManage.empty') }}
    </p>
    <div v-else class="flex flex-col gap-4">
      <section>
        <h3 class="mb-2 text-[11px] font-semibold uppercase tracking-wide text-mf-muted">
          {{ t('projectManage.activeSection') }}
        </h3>
        <p v-if="store.activeProjects.length === 0" class="text-[13px] text-mf-muted">
          {{ t('projectManage.empty') }}
        </p>
        <ul class="flex flex-col gap-2">
          <li
            v-for="p in store.activeProjects"
            :key="p.id"
            :data-project-id="p.id"
            class="rounded-md border border-mf-border bg-mf-app/40 p-3"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span class="min-w-0 flex-1 truncate text-[13px] font-medium text-mf-text">{{ p.name }}</span>
              <span
                v-if="p.id === store.activeProjectId"
                class="rounded-md bg-mf-primary/15 px-2 py-0.5 text-[11px] font-medium text-mf-primary"
              >
                {{ t('projectManage.current') }}
              </span>
            </div>
            <p class="mt-0.5 text-[11px] text-mf-muted">{{ p.templateName }}</p>
            <p class="mt-0.5 break-all font-mono text-[11px] text-mf-muted">
              {{ p.folder ? p.folder.path : t('projectManage.folderNone') }}
            </p>
            <p v-if="p.folder?.isNetwork" class="mt-0.5 text-[11px] text-mf-inspect">
              {{ t('projectManage.folderNetwork') }}
            </p>
            <div class="mt-2 flex flex-wrap gap-1.5">
              <button type="button" :class="actionButtonClass" :disabled="busy !== null" @click="onEdit(p)">
                <i class="bx bx-edit" aria-hidden="true"></i>{{ t('projectManage.edit') }}
              </button>
              <button type="button" :class="actionButtonClass" :disabled="busy !== null" @click="onArchive(p)">
                <i class="bx bx-archive" aria-hidden="true"></i>{{ t('projectManage.archive') }}
              </button>
              <button type="button" :class="actionButtonClass" :disabled="busy !== null" @click="onDuplicate(p)">
                <i class="bx bx-copy" aria-hidden="true"></i>{{ t('projectManage.duplicate') }}
              </button>
              <button
                type="button"
                :class="[actionButtonClass, 'text-mf-danger']"
                :disabled="busy !== null"
                @click="startDelete(p)"
              >
                <i class="bx bx-trash" aria-hidden="true"></i>{{ t('projectManage.delete') }}
              </button>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="store.archivedProjects.length > 0">
        <h3 class="mb-2 text-[11px] font-semibold uppercase tracking-wide text-mf-muted">
          {{ t('projectManage.archivedSection') }}
        </h3>
        <ul class="flex flex-col gap-2">
          <li
            v-for="p in store.archivedProjects"
            :key="p.id"
            :data-project-id="p.id"
            class="rounded-md border border-mf-border bg-mf-app/40 p-3"
          >
            <p class="truncate text-[13px] font-medium text-mf-text">{{ p.name }}</p>
            <p class="mt-0.5 break-all font-mono text-[11px] text-mf-muted">
              {{ p.folder ? p.folder.path : t('projectManage.folderNone') }}
            </p>
            <div class="mt-2 flex flex-wrap gap-1.5">
              <button type="button" :class="actionButtonClass" :disabled="busy !== null" @click="onEdit(p)">
                <i class="bx bx-edit" aria-hidden="true"></i>{{ t('projectManage.edit') }}
              </button>
              <button type="button" :class="actionButtonClass" :disabled="busy !== null" @click="onRestore(p)">
                <i class="bx bx-reset" aria-hidden="true"></i>{{ t('projectManage.restore') }}
              </button>
              <button type="button" :class="actionButtonClass" :disabled="busy !== null" @click="onDuplicate(p)">
                <i class="bx bx-copy" aria-hidden="true"></i>{{ t('projectManage.duplicate') }}
              </button>
              <button
                type="button"
                :class="[actionButtonClass, 'text-mf-danger']"
                :disabled="busy !== null"
                @click="startDelete(p)"
              >
                <i class="bx bx-trash" aria-hidden="true"></i>{{ t('projectManage.delete') }}
              </button>
            </div>
          </li>
        </ul>
      </section>
    </div>
  </ModalDialog>
</template>
