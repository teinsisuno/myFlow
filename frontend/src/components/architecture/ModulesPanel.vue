<script setup lang="ts">
import { ref } from 'vue'
import {
  ArchitectureModuleCreate,
  ArchitectureModuleDelete,
  ArchitectureModuleUpdate,
} from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import EmptyState from '../common/EmptyState.vue'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{
  projectId: string
  items: architecture.Module[]
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'retry'): void
}>()

const formOpen = ref(false)
const editing = ref<architecture.Module | null>(null)
const formName = ref('')
const formDescription = ref('')
const formResponsibility = ref('')
const formDependsOn = ref('')
const formError = ref<string | null>(null)
const submitting = ref(false)

const busyId = ref<string | null>(null)
const actionError = ref<string | null>(null)
const confirmDeleteId = ref<string | null>(null)

function parseDependsOn(text: string): string[] {
  return text
    .split(',')
    .map((part) => part.trim())
    .filter((part) => part !== '')
}

function openCreate() {
  editing.value = null
  formName.value = ''
  formDescription.value = ''
  formResponsibility.value = ''
  formDependsOn.value = ''
  formError.value = null
  formOpen.value = true
}

function openEdit(item: architecture.Module) {
  editing.value = item
  formName.value = item.name
  formDescription.value = item.description
  formResponsibility.value = item.responsibility
  formDependsOn.value = item.dependsOn.join(', ')
  formError.value = null
  formOpen.value = true
}

function closeForm() {
  if (!submitting.value) formOpen.value = false
}

async function submitForm() {
  if (submitting.value) return
  formError.value = null
  const name = formName.value.trim()
  if (!name) {
    formError.value = t('architecture.modules.nameRequired')
    return
  }
  const payload = {
    name,
    description: formDescription.value.trim(),
    responsibility: formResponsibility.value.trim(),
    dependsOn: parseDependsOn(formDependsOn.value),
  }
  submitting.value = true
  try {
    if (editing.value) {
      await call(ArchitectureModuleUpdate, props.projectId, editing.value.id, payload as unknown as architecture.ModuleInput)
    } else {
      await call(ArchitectureModuleCreate, props.projectId, payload as unknown as architecture.ModuleInput)
    }
    formOpen.value = false
    emit('changed')
  } catch (e) {
    formError.value = toApiError(e).message
  } finally {
    submitting.value = false
  }
}

async function deleteItem(item: architecture.Module) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(ArchitectureModuleDelete, props.projectId, item.id)
    confirmDeleteId.value = null
    emit('changed')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <h3 class="text-[15px] font-semibold text-mf-text">{{ t('architecture.modules.title') }}</h3>
        <span class="font-mono text-[11px] text-mf-muted">{{ items.length }}</span>
      </div>
      <button
        type="button"
        data-action="add"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
        @click="openCreate"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('architecture.modules.add') }}
      </button>
    </div>

    <p
      v-if="actionError"
      role="alert"
      class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ actionError }}
    </p>

    <div v-if="loading && items.length === 0" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('architecture.loading') }}
    </div>

    <div v-else-if="error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('architecture.loadError') }}</p>
      <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ error }}</p>
      <button
        type="button"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="emit('retry')"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <EmptyState
      v-else-if="items.length === 0"
      icon="bx-cube"
      :title="t('architecture.modules.empty')"
      :description="t('architecture.modules.emptyHint')"
    />

    <div v-else class="flex flex-col gap-3">
      <article
        v-for="item in items"
        :key="item.id"
        :data-module-id="item.id"
        class="rounded-lg border border-mf-border bg-mf-surface p-4"
      >
        <h4 class="break-words text-[13px] font-semibold text-mf-text">{{ item.name }}</h4>
        <p v-if="item.description" class="mt-1 whitespace-pre-line break-words text-[13px] text-mf-muted">
          {{ item.description }}
        </p>
        <p v-if="item.responsibility" class="mt-1 break-words text-[13px] text-mf-text">
          <span class="font-medium text-mf-muted">{{ t('architecture.modules.responsibilityLabel') }}:</span>
          {{ item.responsibility }}
        </p>
        <p v-if="item.dependsOn.length > 0" class="mt-1 text-[11px] text-mf-muted">
          {{ t('architecture.modules.dependsLine', { deps: item.dependsOn.join(', ') }) }}
        </p>

        <div class="mt-3 flex flex-wrap items-center gap-2">
          <button
            type="button"
            data-action="edit"
            :disabled="busyId === item.id"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
            @click="openEdit(item)"
          >
            {{ t('architecture.common.edit') }}
          </button>
          <button
            type="button"
            data-action="delete"
            :disabled="busyId === item.id"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-danger disabled:opacity-60"
            @click="confirmDeleteId = item.id"
          >
            {{ t('architecture.common.delete') }}
          </button>
        </div>

        <div
          v-if="confirmDeleteId === item.id"
          class="mt-2 flex flex-wrap items-center gap-2 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px]"
        >
          <span class="text-mf-danger">{{ t('architecture.modules.deleteConfirm') }}</span>
          <button
            type="button"
            data-action="confirm-delete"
            :disabled="busyId === item.id"
            class="rounded-md bg-mf-danger px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="deleteItem(item)"
          >
            {{ t('architecture.common.confirmDelete') }}
          </button>
          <button
            type="button"
            data-action="cancel-delete"
            :disabled="busyId === item.id"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text hover:bg-mf-app"
            @click="confirmDeleteId = null"
          >
            {{ t('architecture.common.cancel') }}
          </button>
        </div>
      </article>
    </div>

    <ModalDialog
      v-if="formOpen"
      :title="editing ? t('architecture.modules.editTitle') : t('architecture.modules.createTitle')"
      @close="closeForm"
    >
      <form novalidate class="flex flex-col gap-4" @submit.prevent="submitForm">
        <div class="flex flex-col gap-1">
          <label for="module-name" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.modules.nameLabel') }}
          </label>
          <input
            id="module-name"
            v-model="formName"
            type="text"
            maxlength="120"
            :placeholder="t('architecture.modules.namePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="module-description" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.modules.descriptionLabel') }}
          </label>
          <textarea
            id="module-description"
            v-model="formDescription"
            rows="2"
            maxlength="4000"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex flex-col gap-1">
          <label for="module-responsibility" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.modules.responsibilityLabel') }}
          </label>
          <textarea
            id="module-responsibility"
            v-model="formResponsibility"
            rows="2"
            maxlength="4000"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex flex-col gap-1">
          <label for="module-depends-on" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.modules.dependsOnLabel') }}
          </label>
          <input
            id="module-depends-on"
            v-model="formDependsOn"
            type="text"
            :placeholder="t('architecture.modules.dependsOnPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
          <p class="text-[11px] text-mf-muted">{{ t('architecture.modules.dependsOnHint') }}</p>
        </div>

        <p
          v-if="formError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ formError }}
        </p>

        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
            :disabled="submitting"
            @click="closeForm"
          >
            {{ t('architecture.common.cancel') }}
          </button>
          <button
            type="submit"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
            :disabled="submitting"
          >
            <i class="bx bx-save" aria-hidden="true"></i>
            {{ t('architecture.common.save') }}
          </button>
        </div>
      </form>
    </ModalDialog>
  </div>
</template>
