<script setup lang="ts">
import { ref } from 'vue'
import {
  ArchitectureDiagramCreate,
  ArchitectureDiagramDelete,
  ArchitectureDiagramUpdate,
} from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import EmptyState from '../common/EmptyState.vue'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{
  projectId: string
  items: architecture.Diagram[]
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'retry'): void
}>()

const formOpen = ref(false)
const editing = ref<architecture.Diagram | null>(null)
const formTitle = ref('')
const formKind = ref('mermaid')
const formSource = ref('')
const formError = ref<string | null>(null)
const submitting = ref(false)

const busyId = ref<string | null>(null)
const actionError = ref<string | null>(null)
const confirmDeleteId = ref<string | null>(null)

function kindLabel(kind: string): string {
  return kind === 'json' ? t('architecture.diagrams.kindJson') : t('architecture.diagrams.kindMermaid')
}

function openCreate() {
  editing.value = null
  formTitle.value = ''
  formKind.value = 'mermaid'
  formSource.value = ''
  formError.value = null
  formOpen.value = true
}

function openEdit(item: architecture.Diagram) {
  editing.value = item
  formTitle.value = item.title
  formKind.value = item.kind
  formSource.value = item.source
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
    formError.value = t('architecture.diagrams.titleRequired')
    return
  }
  const source = formSource.value.trim()
  if (!source) {
    formError.value = t('architecture.diagrams.sourceRequired')
    return
  }
  const payload = { title, kind: formKind.value, source }
  submitting.value = true
  try {
    if (editing.value) {
      await call(ArchitectureDiagramUpdate, props.projectId, editing.value.id, payload as unknown as architecture.DiagramInput)
    } else {
      await call(ArchitectureDiagramCreate, props.projectId, payload as unknown as architecture.DiagramInput)
    }
    formOpen.value = false
    emit('changed')
  } catch (e) {
    formError.value = toApiError(e).message
  } finally {
    submitting.value = false
  }
}

async function deleteItem(item: architecture.Diagram) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(ArchitectureDiagramDelete, props.projectId, item.id)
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
        <h3 class="text-[15px] font-semibold text-mf-text">{{ t('architecture.diagrams.title') }}</h3>
        <span class="font-mono text-[11px] text-mf-muted">{{ items.length }}</span>
      </div>
      <button
        type="button"
        data-action="add"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
        @click="openCreate"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('architecture.diagrams.add') }}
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
      icon="bx-sitemap"
      :title="t('architecture.diagrams.empty')"
      :description="t('architecture.diagrams.emptyHint')"
    />

    <div v-else class="flex flex-col gap-3">
      <article
        v-for="item in items"
        :key="item.id"
        :data-diagram-id="item.id"
        class="rounded-lg border border-mf-border bg-mf-surface p-4"
      >
        <div class="flex flex-wrap items-start justify-between gap-2">
          <h4 class="min-w-0 break-words text-[13px] font-semibold text-mf-text">{{ item.title }}</h4>
          <span class="inline-flex items-center rounded-full border border-mf-border bg-mf-app px-2 py-0.5 text-[11px] font-medium text-mf-muted">
            {{ kindLabel(item.kind) }}
          </span>
        </div>

        <p class="mt-2 text-[11px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('architecture.diagrams.previewLabel') }}
        </p>
        <pre
          data-diagram-source
          class="mt-1 max-h-48 overflow-auto rounded-md border border-mf-border bg-mf-app p-2.5 font-mono text-[12px] text-mf-text"
        >{{ item.source }}</pre>
        <p class="mt-1.5 text-[11px] text-mf-muted">{{ t('architecture.diagrams.previewNote') }}</p>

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
          <span class="text-mf-danger">{{ t('architecture.diagrams.deleteConfirm') }}</span>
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
      :title="editing ? t('architecture.diagrams.editTitle') : t('architecture.diagrams.createTitle')"
      @close="closeForm"
    >
      <form novalidate class="flex flex-col gap-4" @submit.prevent="submitForm">
        <div class="flex flex-col gap-1">
          <label for="diagram-title" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.diagrams.titleLabel') }}
          </label>
          <input
            id="diagram-title"
            v-model="formTitle"
            type="text"
            maxlength="200"
            :placeholder="t('architecture.diagrams.titlePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="diagram-kind" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.diagrams.kindLabel') }}
          </label>
          <select
            id="diagram-kind"
            v-model="formKind"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option value="mermaid">{{ t('architecture.diagrams.kindMermaid') }}</option>
            <option value="json">{{ t('architecture.diagrams.kindJson') }}</option>
          </select>
        </div>
        <div class="flex flex-col gap-1">
          <label for="diagram-source" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.diagrams.sourceLabel') }}
          </label>
          <textarea
            id="diagram-source"
            v-model="formSource"
            rows="6"
            spellcheck="false"
            :placeholder="t('architecture.diagrams.sourcePlaceholder')"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[12px] text-mf-text"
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
