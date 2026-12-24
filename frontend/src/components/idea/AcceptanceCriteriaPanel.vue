<script setup lang="ts">
import { ref } from 'vue'
import {
  AcceptanceCriteriaCreate,
  AcceptanceCriteriaDelete,
  AcceptanceCriteriaUpdate,
} from '../../../wailsjs/go/main/App'
import type { idea } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import {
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
  items: idea.AcceptanceCriterion[]
  requirements: idea.Requirement[]
  stories: idea.UserStory[]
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

function storyLabel(storyId: string): string {
  if (!storyId) return ''
  const found = props.stories.find((s) => s.id === storyId)
  if (!found) return t('idea.relations.unknown')
  if (found.title) return found.title
  return t('idea.stories.summary', { asA: found.asA, iWant: found.iWant, soThat: found.soThat })
}

const formOpen = ref(false)
const editing = ref<idea.AcceptanceCriterion | null>(null)
const formRequirementId = ref('')
const formStoryId = ref('')
const formGiven = ref('')
const formWhen = ref('')
const formThen = ref('')
const formError = ref<string | null>(null)
const submitting = ref(false)

const busyId = ref<string | null>(null)
const actionError = ref<string | null>(null)
const confirmDeleteId = ref<string | null>(null)

function openCreate() {
  editing.value = null
  formRequirementId.value = ''
  formStoryId.value = ''
  formGiven.value = ''
  formWhen.value = ''
  formThen.value = ''
  formError.value = null
  formOpen.value = true
}

function openEdit(item: idea.AcceptanceCriterion) {
  editing.value = item
  formRequirementId.value = item.requirementId
  formStoryId.value = item.storyId
  formGiven.value = item.given
  formWhen.value = item.when
  formThen.value = item.then
  formError.value = null
  formOpen.value = true
}

function closeForm() {
  if (!submitting.value) formOpen.value = false
}

async function submitForm() {
  if (submitting.value) return
  formError.value = null
  const given = formGiven.value.trim()
  const when = formWhen.value.trim()
  const then = formThen.value.trim()
  if (!given || !when || !then) {
    formError.value = t('idea.criteria.required')
    return
  }
  const payload = {
    requirementId: formRequirementId.value,
    storyId: formStoryId.value,
    given,
    when,
    then,
  }
  submitting.value = true
  try {
    if (editing.value) {
      await call(AcceptanceCriteriaUpdate, props.projectId, editing.value.id, {
        ...payload,
        status: editing.value.status,
      } as unknown as idea.AcceptanceCriterionUpdateInput)
    } else {
      await call(AcceptanceCriteriaCreate, props.projectId, {
        ...payload,
        source: 'user',
      } as unknown as idea.AcceptanceCriterionInput)
    }
    formOpen.value = false
    emit('changed')
  } catch (e) {
    formError.value = toApiError(e).message
  } finally {
    submitting.value = false
  }
}

async function runStatus(item: idea.AcceptanceCriterion, action: WorkflowAction) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(AcceptanceCriteriaUpdate, props.projectId, item.id, {
      requirementId: item.requirementId,
      storyId: item.storyId,
      given: item.given,
      when: item.when,
      then: item.then,
      status: WORKFLOW_TARGET[action],
    } as unknown as idea.AcceptanceCriterionUpdateInput)
    emit('changed')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}

async function deleteItem(item: idea.AcceptanceCriterion) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(AcceptanceCriteriaDelete, props.projectId, item.id)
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
        <h3 class="text-[15px] font-semibold text-mf-text">{{ t('idea.criteria.title') }}</h3>
        <span class="font-mono text-[11px] text-mf-muted">{{ items.length }}</span>
      </div>
      <button
        type="button"
        data-action="add"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
        @click="openCreate"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('idea.criteria.add') }}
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
      icon="bx-check-square"
      :title="t('idea.criteria.empty')"
      :description="t('idea.criteria.emptyHint')"
    />

    <div v-else class="flex flex-col gap-3">
      <article
        v-for="item in items"
        :key="item.id"
        :data-criterion-id="item.id"
        class="rounded-lg border border-mf-border bg-mf-surface p-4"
      >
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="min-w-0 flex-1">
            <div class="flex flex-col gap-1">
              <p class="text-[13px]">
                <span class="font-medium text-mf-muted">{{ t('idea.criteria.givenLabel') }}:</span>
                <span class="break-words text-mf-text"> {{ item.given }}</span>
              </p>
              <p class="text-[13px]">
                <span class="font-medium text-mf-muted">{{ t('idea.criteria.whenLabel') }}:</span>
                <span class="break-words text-mf-text"> {{ item.when }}</span>
              </p>
              <p class="text-[13px]">
                <span class="font-medium text-mf-muted">{{ t('idea.criteria.thenLabel') }}:</span>
                <span class="break-words text-mf-text"> {{ item.then }}</span>
              </p>
            </div>
          </div>
          <StatusBadge :status="item.status" :source="item.source" />
        </div>

        <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-mf-muted">
          <span v-if="item.requirementId" data-relation="requirement">
            {{ t('idea.criteria.requirementLabel') }}: {{ requirementTitle(item.requirementId) }}
          </span>
          <span v-if="item.storyId" data-relation="story">
            {{ t('idea.criteria.storyLabel') }}: {{ storyLabel(item.storyId) }}
          </span>
          <span class="font-mono">{{ t('idea.criteria.version', { version: item.version }) }}</span>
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
          <span class="text-mf-danger">{{ t('idea.criteria.deleteConfirm') }}</span>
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
      :title="editing ? t('idea.criteria.editTitle') : t('idea.criteria.createTitle')"
      @close="closeForm"
    >
      <form novalidate class="flex flex-col gap-4" @submit.prevent="submitForm">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="flex flex-col gap-1">
            <label for="criterion-requirement" class="text-[11px] font-medium text-mf-muted">
              {{ t('idea.criteria.requirementLabel') }}
            </label>
            <select
              id="criterion-requirement"
              v-model="formRequirementId"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
            >
              <option value="">{{ t('idea.criteria.none') }}</option>
              <option v-for="req in requirements" :key="req.id" :value="req.id">{{ req.title }}</option>
            </select>
          </div>
          <div class="flex flex-col gap-1">
            <label for="criterion-story" class="text-[11px] font-medium text-mf-muted">
              {{ t('idea.criteria.storyLabel') }}
            </label>
            <select
              id="criterion-story"
              v-model="formStoryId"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
            >
              <option value="">{{ t('idea.criteria.none') }}</option>
              <option v-for="s in stories" :key="s.id" :value="s.id">{{ storyLabel(s.id) }}</option>
            </select>
          </div>
        </div>
        <div class="flex flex-col gap-1">
          <label for="criterion-given" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.criteria.givenLabel') }}
          </label>
          <textarea
            id="criterion-given"
            v-model="formGiven"
            rows="2"
            maxlength="2000"
            :placeholder="t('idea.criteria.givenPlaceholder')"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex flex-col gap-1">
          <label for="criterion-when" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.criteria.whenLabel') }}
          </label>
          <textarea
            id="criterion-when"
            v-model="formWhen"
            rows="2"
            maxlength="2000"
            :placeholder="t('idea.criteria.whenPlaceholder')"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex flex-col gap-1">
          <label for="criterion-then" class="text-[11px] font-medium text-mf-muted">
            {{ t('idea.criteria.thenLabel') }}
          </label>
          <textarea
            id="criterion-then"
            v-model="formThen"
            rows="2"
            maxlength="2000"
            :placeholder="t('idea.criteria.thenPlaceholder')"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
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
