<script setup lang="ts">
import { ref, watch } from 'vue'
import {
  DesignTokensCreate,
  DesignTokensDelete,
  DesignTokensUpdate,
} from '../../../wailsjs/go/main/App'
import type { design } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'

const props = defineProps<{
  projectId: string
  tokens: design.Token[]
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'retry'): void
}>()

const CATEGORIES = ['color', 'typography', 'spacing', 'radius', 'shadow', 'breakpoint', 'layout'] as const

const drafts = ref<Record<string, string>>({})
const serverValues = ref<Record<string, string>>({})
watch(
  () => props.tokens,
  (list) => {
    const nextDrafts: Record<string, string> = {}
    const nextServer: Record<string, string> = {}
    for (const tok of list) {
      nextServer[tok.id] = tok.value
      const prevServer = serverValues.value[tok.id]
      const prevDraft = drafts.value[tok.id]
      // Draf lokal yang belum disimpan dipertahankan bila nilai server belum
      // berubah; bila server berubah (mis. setelah simpan), ikuti nilai server.
      if (
        prevDraft !== undefined &&
        prevServer !== undefined &&
        tok.value === prevServer &&
        prevDraft !== prevServer
      ) {
        nextDrafts[tok.id] = prevDraft
      } else {
        nextDrafts[tok.id] = tok.value
      }
    }
    drafts.value = nextDrafts
    serverValues.value = nextServer
  },
  { immediate: true },
)

const savingId = ref<string | null>(null)
const deletingId = ref<string | null>(null)
const actionError = ref<string | null>(null)
const confirmDeleteId = ref<string | null>(null)

const addOpen = ref(false)
const addCategory = ref<string>('color')
const addKey = ref('')
const addValue = ref('')
const addNotes = ref('')
const addError = ref<string | null>(null)
const addSubmitting = ref(false)

function tokensFor(category: string): design.Token[] {
  return props.tokens.filter((tok) => tok.category === category)
}

function isDirty(tok: design.Token): boolean {
  return (drafts.value[tok.id] ?? '') !== tok.value
}

function toggleAdd() {
  addOpen.value = !addOpen.value
  addError.value = null
  if (addOpen.value) {
    addCategory.value = 'color'
    addKey.value = ''
    addValue.value = ''
    addNotes.value = ''
  }
}

async function saveToken(tok: design.Token) {
  if (savingId.value) return
  actionError.value = null
  const value = (drafts.value[tok.id] ?? '').trim()
  if (value === '') {
    actionError.value = t('design.tokens.valueRequired')
    return
  }
  savingId.value = tok.id
  try {
    await call(DesignTokensUpdate, props.projectId, tok.id, {
      category: tok.category,
      tokenKey: tok.tokenKey,
      value,
      notes: tok.notes,
    } as unknown as design.TokenInput)
    emit('changed')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    savingId.value = null
  }
}

async function submitAdd() {
  if (addSubmitting.value) return
  addError.value = null
  const tokenKey = addKey.value.trim()
  const value = addValue.value.trim()
  if (!tokenKey || !value) {
    const errors: string[] = []
    if (!tokenKey) errors.push(t('design.tokens.keyRequired'))
    if (!value) errors.push(t('design.tokens.valueRequired'))
    addError.value = errors.join(' ')
    return
  }
  addSubmitting.value = true
  try {
    await call(DesignTokensCreate, props.projectId, {
      category: addCategory.value,
      tokenKey,
      value,
      notes: addNotes.value.trim(),
    } as unknown as design.TokenInput)
    addOpen.value = false
    emit('changed')
  } catch (e) {
    addError.value = toApiError(e).message
  } finally {
    addSubmitting.value = false
  }
}

async function deleteToken(tok: design.Token) {
  if (deletingId.value) return
  actionError.value = null
  deletingId.value = tok.id
  try {
    await call(DesignTokensDelete, props.projectId, tok.id)
    confirmDeleteId.value = null
    emit('changed')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    deletingId.value = null
  }
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <h3 class="text-[15px] font-semibold text-mf-text">{{ t('design.tokens.title') }}</h3>
        <span class="font-mono text-[11px] text-mf-muted">{{ tokens.length }}</span>
      </div>
      <button
        type="button"
        data-action="add-token"
        class="inline-flex items-center gap-1 rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white transition-opacity hover:opacity-90"
        @click="toggleAdd"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('design.tokens.add') }}
      </button>
    </div>

    <p
      v-if="actionError"
      role="alert"
      class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ actionError }}
    </p>

    <div v-if="loading && tokens.length === 0" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('design.loading') }}
    </div>

    <div v-else-if="error" class="rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('design.loadError') }}</p>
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

    <template v-else>
      <p v-if="tokens.length === 0" class="text-[13px] text-mf-muted">{{ t('design.tokens.empty') }}</p>

      <section v-for="cat in CATEGORIES" v-show="tokensFor(cat).length > 0" :key="cat" class="flex flex-col gap-2">
        <h4 class="text-[11px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.tokens.categories.' + cat) }}
        </h4>
        <div
          v-for="tok in tokensFor(cat)"
          :key="tok.id"
          :data-token-id="tok.id"
          class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-surface p-2.5"
        >
          <div class="flex items-center justify-between gap-2">
            <code class="break-all font-mono text-[12px] font-medium text-mf-text">{{ tok.tokenKey }}</code>
            <button
              type="button"
              data-action="delete-token"
              :aria-label="t('design.tokens.deleteAria', { key: tok.tokenKey })"
              :title="t('design.tokens.deleteAria', { key: tok.tokenKey })"
              class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-danger"
              @click="confirmDeleteId = tok.id"
            >
              <i class="bx bx-trash text-sm" aria-hidden="true"></i>
            </button>
          </div>
          <div class="flex items-center gap-1.5">
            <input
              v-model="drafts[tok.id]"
              type="text"
              :data-token-value="tok.tokenKey"
              :aria-label="t('design.tokens.valueLabel') + ' ' + tok.tokenKey"
              :title="t('design.tokens.valueLabel') + ' ' + tok.tokenKey"
              class="min-w-0 flex-1 rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[12px] text-mf-text"
              @keydown.enter.prevent="isDirty(tok) && saveToken(tok)"
            />
            <button
              type="button"
              data-action="save-token"
              :disabled="!isDirty(tok) || savingId !== null"
              :aria-label="t('design.tokens.saveAria', { key: tok.tokenKey })"
              :title="t('design.tokens.saveAria', { key: tok.tokenKey })"
              class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-mf-primary text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-40"
              @click="saveToken(tok)"
            >
              <i class="bx bx-save text-sm" aria-hidden="true"></i>
            </button>
          </div>
          <p v-if="tok.notes" class="text-[11px] text-mf-muted">{{ tok.notes }}</p>

          <div
            v-if="confirmDeleteId === tok.id"
            class="flex flex-wrap items-center gap-2 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2 py-1.5 text-[12px]"
          >
            <span class="text-mf-danger">{{ t('design.tokens.deleteConfirm', { key: tok.tokenKey }) }}</span>
            <button
              type="button"
              data-action="confirm-delete"
              :disabled="deletingId === tok.id"
              class="rounded-md bg-mf-danger px-2 py-0.5 text-[11px] font-medium text-white hover:opacity-90 disabled:opacity-60"
              @click="deleteToken(tok)"
            >
              {{ t('design.tokens.confirmDelete') }}
            </button>
            <button
              type="button"
              data-action="cancel-delete"
              class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-app"
              @click="confirmDeleteId = null"
            >
              {{ t('design.tokens.cancel') }}
            </button>
          </div>
        </div>
      </section>

      <form
        v-if="addOpen"
        novalidate
        class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-surface p-3"
        @submit.prevent="submitAdd"
      >
        <div class="flex flex-col gap-1">
          <label for="token-category" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.tokens.categoryLabel') }}
          </label>
          <select
            id="token-category"
            v-model="addCategory"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
          >
            <option v-for="cat in CATEGORIES" :key="cat" :value="cat">{{ t('design.tokens.categories.' + cat) }}</option>
          </select>
        </div>
        <div class="flex flex-col gap-1">
          <label for="token-key" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.tokens.keyLabel') }}
          </label>
          <input
            id="token-key"
            v-model="addKey"
            type="text"
            :placeholder="t('design.tokens.keyPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[12px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="token-value" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.tokens.valueLabel') }}
          </label>
          <input
            id="token-value"
            v-model="addValue"
            type="text"
            :placeholder="t('design.tokens.valuePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 font-mono text-[12px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="token-notes" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.tokens.notesLabel') }}
          </label>
          <input
            id="token-notes"
            v-model="addNotes"
            type="text"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
          />
        </div>
        <p
          v-if="addError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2 py-1.5 text-[12px] text-mf-danger"
        >
          {{ addError }}
        </p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text hover:bg-mf-app"
            @click="addOpen = false"
          >
            {{ t('design.tokens.cancel') }}
          </button>
          <button
            type="submit"
            :disabled="addSubmitting"
            class="rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
          >
            {{ t('design.tokens.submit') }}
          </button>
        </div>
      </form>
    </template>
  </div>
</template>
