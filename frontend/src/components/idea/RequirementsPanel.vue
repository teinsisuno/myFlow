<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  RequirementsCreate,
  RequirementsDelete,
  RequirementsSetStatus,
  RequirementsUpdate,
} from '../../../wailsjs/go/main/App'
import type { idea } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import {
  REQUIREMENT_KINDS,
  WORKFLOW_ACTION_LABEL_KEYS,
  WORKFLOW_STATUSES,
  WORKFLOW_TARGET,
  workflowActions,
  type WorkflowAction,
} from '../../lib/idea'
import { t } from '../../i18n'
import EmptyState from '../common/EmptyState.vue'
import ModalDialog from '../common/ModalDialog.vue'
import StatusBadge from './StatusBadge.vue'

const props = defineProps<{
  projectId: string
  items: idea.Requirement[]
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'retry'): void
}>()

const filterStatus = ref('')
const filterKind = ref('')

const filtered = computed(() =>
  props.items.filter(
    (r) =>
      (filterStatus.value === '' || r.status === filterStatus.value) &&
      (filterKind.value === '' || r.kind === filterKind.value),
  ),
)

const formOpen = ref(false)
const editing = ref<idea.Requirement | null>(null)
const formTitle = ref('')
const formDescription = ref('')
const formKind = ref('functional')
const formError = ref<string | null>(null)
const submitting = ref(false)

const busyId = ref<string | null>(null)
const actionError = ref<string | null>(null)
const confirmDeleteId = ref<string | null>(null)

function openCreate() {
  editing.value = null
  formTitle.value = ''
  formDescription.value = ''
  formKind.value = 'functional'
  formError.value = null
  formOpen.value = true
}

function openEdit(item: idea.Requirement) {
  editing.value = item
  formTitle.value = item.title
  formDescription.value = item.description
  formKind.value = item.kind
  formError.value = null
  formOpen.value = true
}

function closeForm() {
  if (!submitting.value) formOpen.value = false
}

async function submitForm() {
  if (submitting.value) return
  formError.value = null
  const title = formTitle.value.trim()
  if (!title) {
    formError.value = t('idea.requirements.titleRequired')
    return
  }
  submitting.value = true
  try {
    if (editing.value) {
      await call(RequirementsUpdate, props.projectId, editing.value.id, {
        title,
        description: formDescription.value.trim(),
        kind: formKind.value,
      } as unknown as idea.RequirementUpdateInput)
    } else {
      await call(RequirementsCreate, props.projectId, {
        title,
        description: formDescription.value.trim(),
        kind: formKind.value,
        source: 'user',
      } as unknown as idea.RequirementInput)
    }
    formOpen.value = false
    emit('changed')
  } catch (e) {
    formError.value = toApiError(e).message
  } finally {
    submitting.value = false
  }
}

async function runStatus(item: idea.Requirement, action: WorkflowAction) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(RequirementsSetStatus, props.projectId, item.id, WORKFLOW_TARGET[action])
    emit('changed')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}

async function deleteItem(item: idea.Requirement) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(RequirementsDelete, props.projectId, item.id)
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
        <h3 class="text-[15px] font-semibold text-mf-text">{{ t('idea.requirements.title') }}</h3>
        <span class="font-mono text-[11px] text-mf-muted">{{ items.length }}</span>
      </div>
      <button
        type="button"
        data-action="add"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
        @click="openCreate"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('idea.requirements.add') }}
      </button>
    </div>

    <div class="flex flex-wrap items-end gap-3">
      <div class="flex flex-col gap-1">
        <label for="requirements-filter-status" class="text-[11px] font-medium text-mf-muted">
          {{ t('idea.requirements.filterStatus') }}
        </label>
        <select
          id="requirements-filter-status"
          v-model="filterStatus"
          class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 text-[13px] text-mf-text"
        >
          <option value="">{{ t('idea.requirements.allStatuses') }}</option>
          <option v-for="s in WORKFLOW_STATUSES" :key="s" :value="s">{{ t('idea.status.' + s) }}</option>
        </select>
      </div>
      <div class="flex flex-col gap-1">
        <label for="requirements-filter-kind" class="text-[11px] font-medium text-mf-muted">
          {{ t('idea.requirements.filterKind') }}
        </label>
        <select
          id="requirements-filter-kind"
          v-model="filterKind"
          class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 text-[13px] text-mf-text"
        >
          <option value="">{{ t('idea.requirements.allKinds') }}</option>
          <option v-for="k in REQUIREMENT_KINDS" :key="k" :value="k">{{ t('idea.kind.' + k) }}</option>
        </select>
      </div>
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
      {{ t('idea.loading') }}
    </div>

    <div v-else-if="error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('idea.loadError') }}</p>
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
      icon="bx-list-ul"
      :title="t('idea.requirements.empty')"
      :description="t('idea.requirements.emptyHint')"
    />

    <p v-else-if="filtered.length === 0" class="text-[13px] text-mf-muted">
      {{ t('idea.requirements.emptyFiltered') }}
    </p>

    <div v-else class="flex flex-col gap-3">
      <article
        v-for="item in filtered"
        :key="item.id"
        :data-requirement-id="item.id"
        class="rounded-lg border border-mf-border bg-mf-surface p-4"
      >
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="min-w-0 flex-1">
            <h4 class="break-words text-[13px] font-semibold text-mf-text">{{ item.title }}</h4>
            <p v-if="item.description" class="mt-1 whitespace-pre-line break-words text-[13px] text-mf-muted">
              {{ item.description }}
            </p>
          </div>
          <StatusBadge :status="item.status" :source="item.source" />
        </div>

        <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-mf-muted">
          <span>{{ t('idea.kind.' + item.kind) }}</span>
          <span class="font-mono">{{ t('idea.requirements.version', { version: item.version }) }}</span>
        </div>

        <div class="mt-3 flex flex-wrap items-center gap-2">
          <button
            v-for="action in workflowActions(item.status)"
            :key="action"
            type="button"
            :data-action="action"
            :disabled="busyId === item.id"
            class="rounded-md px-2.5 py-1 text-[12px] font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-60"
            :class="
              action === 'approve'
                ? 'bg-mf-primary text-white hover:opacity-90'
                : action === 'reject'
                  ? 'border border-mf-danger/50 text-mf-danger hover:bg-mf-danger/10'
                  : 'border border-mf-border text-mf-text hover:bg-mf-app'
            "
            @click="runStatus(item, action)"
          >
            {{ t(WORKFLOW_ACTION_LABEL_KEYS[action]) }}
          </button>
          <button
            type="button"
            data-action="edit"
            :disabled="busyId === item.id"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
            @click="openEdit(item)"
          >
            {{ t('idea.actions.edit') }}
          </button>
          <button
            type="button"
            data-action="delete"
            :disabled="busyId === item.id"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-danger disabled:opacity-60"
            @click="confirmDeleteId = item.id"
          >
            {{ t('idea.actions.delete') }}
          </button>
        </div>

        <div
          v-if="confirmDeleteId === item.id"
          class="mt-2 flex flex-wrap items-center gap-2 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px]"
        >
          <span class="text-mf-danger">{{ t('idea.requirements.deleteConfirm') }}</span>
          <button
            type="button"
            data-action="confirm-delete"
            :disabled="busyId === item.id"
            class="rounded-md bg-mf-danger px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="deleteItem(item)"
          >
            {{ t('idea.actions.confirmDelete') }}
          </button>
          <button
            type="button"
            data-action="cancel-delete"
            :disabled="busyId === item.id"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text hover:bg-mf-app"
            @click="confirmDeleteId = null"
          >
            {{ t('idea.actions.cancel') }}
          </button>
        </div>
      </article>
    </div>

    <ModalDialog
      v-if="formOpen"
      :title="editing ? t('idea.requirements.editTitle') : t('idea.requirements.createTitle')"
      @close="closeForm"
    >
      <form novalidate class="flex flex-col gap-4" @submit.prevent="submitForm">
        <div class="flex flex-col gap-1">
          <label for="requirement-title" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.requirements.titleLabel') }}
          </label>
          <input
            id="requirement-title"
            v-model="formTitle"
            type="text"
            maxlength="300"
            :placeholder="t('idea.requirements.titlePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="requirement-description" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.requirements.descriptionLabel') }}
          </label>
          <textarea
            id="requirement-description"
            v-model="formDescription"
            rows="4"
            maxlength="10000"
            :placeholder="t('idea.requirements.descriptionPlaceholder')"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex flex-col gap-1">
          <label for="requirement-kind" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.requirements.kindLabel') }}
          </label>
          <select
            id="requirement-kind"
            v-model="formKind"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option v-for="k in REQUIREMENT_KINDS" :key="k" :value="k">{{ t('idea.kind.' + k) }}</option>
          </select>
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
            {{ t('idea.actions.cancel') }}
          </button>
          <button
            type="submit"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
            :disabled="submitting"
          >
            <i class="bx bx-save" aria-hidden="true"></i>
            {{ t('idea.actions.save') }}
          </button>
        </div>
      </form>
    </ModalDialog>
  </div>
</template>
