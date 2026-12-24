<script setup lang="ts">
import { ref } from 'vue'
import { UserStoriesCreate, UserStoriesDelete, UserStoriesUpdate } from '../../../wailsjs/go/main/App'
import type { idea } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import {
  PRIORITIES,
  WORKFLOW_ACTION_LABEL_KEYS,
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
  items: idea.UserStory[]
  requirements: idea.Requirement[]
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'retry'): void
}>()

function requirementTitle(reqId: string): string {
  if (!reqId) return ''
  const found = props.requirements.find((r) => r.id === reqId)
  return found ? found.title : t('idea.relations.unknown')
}

const formOpen = ref(false)
const editing = ref<idea.UserStory | null>(null)
const formRequirementId = ref('')
const formTitle = ref('')
const formAsA = ref('')
const formIWant = ref('')
const formSoThat = ref('')
const formPriority = ref('medium')
const formError = ref<string | null>(null)
const submitting = ref(false)

const busyId = ref<string | null>(null)
const actionError = ref<string | null>(null)
const confirmDeleteId = ref<string | null>(null)

function openCreate() {
  editing.value = null
  formRequirementId.value = ''
  formTitle.value = ''
  formAsA.value = ''
  formIWant.value = ''
  formSoThat.value = ''
  formPriority.value = 'medium'
  formError.value = null
  formOpen.value = true
}

function openEdit(item: idea.UserStory) {
  editing.value = item
  formRequirementId.value = item.requirementId
  formTitle.value = item.title
  formAsA.value = item.asA
  formIWant.value = item.iWant
  formSoThat.value = item.soThat
  formPriority.value = item.priority
  formError.value = null
  formOpen.value = true
}

function closeForm() {
  if (!submitting.value) formOpen.value = false
}

async function submitForm() {
  if (submitting.value) return
  formError.value = null
  const asA = formAsA.value.trim()
  const iWant = formIWant.value.trim()
  const soThat = formSoThat.value.trim()
  if (!asA || !iWant || !soThat) {
    formError.value = t('idea.stories.required')
    return
  }
  const payload = {
    requirementId: formRequirementId.value,
    title: formTitle.value.trim(),
    asA,
    iWant,
    soThat,
    priority: formPriority.value,
  }
  submitting.value = true
  try {
    if (editing.value) {
      await call(UserStoriesUpdate, props.projectId, editing.value.id, {
        ...payload,
        status: editing.value.status,
      } as unknown as idea.UserStoryUpdateInput)
    } else {
      await call(UserStoriesCreate, props.projectId, {
        ...payload,
        source: 'user',
      } as unknown as idea.UserStoryInput)
    }
    formOpen.value = false
    emit('changed')
  } catch (e) {
    formError.value = toApiError(e).message
  } finally {
    submitting.value = false
  }
}

async function runStatus(item: idea.UserStory, action: WorkflowAction) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(UserStoriesUpdate, props.projectId, item.id, {
      requirementId: item.requirementId,
      title: item.title,
      asA: item.asA,
      iWant: item.iWant,
      soThat: item.soThat,
      priority: item.priority,
      status: WORKFLOW_TARGET[action],
    } as unknown as idea.UserStoryUpdateInput)
    emit('changed')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}

async function deleteItem(item: idea.UserStory) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(UserStoriesDelete, props.projectId, item.id)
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
        <h3 class="text-[15px] font-semibold text-mf-text">{{ t('idea.stories.title') }}</h3>
        <span class="font-mono text-[11px] text-mf-muted">{{ items.length }}</span>
      </div>
      <button
        type="button"
        data-action="add"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
        @click="openCreate"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('idea.stories.add') }}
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
      icon="bx-user-circle"
      :title="t('idea.stories.empty')"
      :description="t('idea.stories.emptyHint')"
    />

    <div v-else class="flex flex-col gap-3">
      <article
        v-for="item in items"
        :key="item.id"
        :data-story-id="item.id"
        class="rounded-lg border border-mf-border bg-mf-surface p-4"
      >
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="min-w-0 flex-1">
            <h4 v-if="item.title" class="break-words text-[13px] font-semibold text-mf-text">{{ item.title }}</h4>
            <p class="break-words text-[13px]" :class="item.title ? 'mt-1 text-mf-muted' : 'text-mf-text'">
              {{ t('idea.stories.summary', { asA: item.asA, iWant: item.iWant, soThat: item.soThat }) }}
            </p>
          </div>
          <StatusBadge :status="item.status" :source="item.source" :priority="item.priority" />
        </div>

        <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-mf-muted">
          <span v-if="item.requirementId" data-relation="requirement">
            {{ t('idea.stories.requirementLabel') }}: {{ requirementTitle(item.requirementId) }}
          </span>
          <span class="font-mono">{{ t('idea.stories.version', { version: item.version }) }}</span>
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
          <span class="text-mf-danger">{{ t('idea.stories.deleteConfirm') }}</span>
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
      :title="editing ? t('idea.stories.editTitle') : t('idea.stories.createTitle')"
      @close="closeForm"
    >
      <form novalidate class="flex flex-col gap-4" @submit.prevent="submitForm">
        <div class="flex flex-col gap-1">
          <label for="story-requirement" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.stories.requirementLabel') }}
          </label>
          <select
            id="story-requirement"
            v-model="formRequirementId"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option value="">{{ t('idea.stories.none') }}</option>
            <option v-for="req in requirements" :key="req.id" :value="req.id">{{ req.title }}</option>
          </select>
        </div>
        <div class="flex flex-col gap-1">
          <label for="story-title" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.stories.storyTitleLabel') }}
          </label>
          <input
            id="story-title"
            v-model="formTitle"
            type="text"
            maxlength="300"
            :placeholder="t('idea.stories.storyTitlePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="story-as-a" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.stories.asALabel') }}
          </label>
          <input
            id="story-as-a"
            v-model="formAsA"
            type="text"
            maxlength="2000"
            :placeholder="t('idea.stories.asAPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="story-i-want" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.stories.iWantLabel') }}
          </label>
          <input
            id="story-i-want"
            v-model="formIWant"
            type="text"
            maxlength="2000"
            :placeholder="t('idea.stories.iWantPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="story-so-that" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.stories.soThatLabel') }}
          </label>
          <input
            id="story-so-that"
            v-model="formSoThat"
            type="text"
            maxlength="2000"
            :placeholder="t('idea.stories.soThatPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="story-priority" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.stories.priorityLabel') }}
          </label>
          <select
            id="story-priority"
            v-model="formPriority"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option v-for="p in PRIORITIES" :key="p" :value="p">{{ t('idea.priority.' + p) }}</option>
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
