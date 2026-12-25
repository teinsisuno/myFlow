<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  DecisionsCompare,
  DecisionsCreate,
  DecisionsDelete,
  DecisionsSetStatus,
  DecisionsUnlock,
  DecisionsUpdate,
} from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import EmptyState from '../common/EmptyState.vue'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{
  projectId: string
  items: architecture.Decision[]
  loading: boolean
  error: string | null
  /** Draf awal dari pesan chat ("Jadikan Keputusan"); membuka form keputusan draft. */
  seed?: { title: string; description: string; rationale: string } | null
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'retry'): void
  (e: 'seed-consumed'): void
}>()

const STATUSES = ['draft', 'approved', 'locked', 'superseded'] as const
const FIELD_LABEL_KEYS: Record<string, string> = {
  title: 'architecture.decisions.fieldTitle',
  description: 'architecture.decisions.fieldDescription',
  rationale: 'architecture.decisions.fieldRationale',
  alternatives: 'architecture.decisions.fieldAlternatives',
  status: 'architecture.decisions.fieldStatus',
}

const filterStatus = ref('')
const filtered = computed(() =>
  props.items.filter((d) => filterStatus.value === '' || d.status === filterStatus.value),
)

const selectedIds = ref<string[]>([])
const activeSelectedIds = computed(() =>
  props.items.filter((d) => selectedIds.value.includes(d.id)).map((d) => d.id),
)
const selectedCount = computed(() => activeSelectedIds.value.length)

const formOpen = ref(false)
const editing = ref<architecture.Decision | null>(null)
const formTitle = ref('')
const formDescription = ref('')
const formRationale = ref('')
const formAlternatives = ref('')
const formError = ref<string | null>(null)
const submitting = ref(false)

const busyId = ref<string | null>(null)
const actionError = ref<string | null>(null)
const confirmDeleteId = ref<string | null>(null)

const unlockTarget = ref<architecture.Decision | null>(null)
const unlockError = ref<string | null>(null)

const compareOpen = ref(false)
const compareLoading = ref(false)
const comparison = ref<architecture.DecisionComparison | null>(null)
const compareError = ref<string | null>(null)

const compareDisabled = computed(() => selectedCount.value < 2 || compareLoading.value)

function statusClass(status: string): string {
  switch (status) {
    case 'approved':
      return 'border-mf-success/40 bg-mf-success/15 text-mf-success'
    case 'locked':
      return 'border-mf-danger/60 bg-mf-danger/15 text-mf-danger'
    case 'superseded':
      return 'border-mf-border bg-mf-app text-mf-muted'
    default:
      return 'border-mf-inspect/40 bg-mf-inspect/15 text-mf-inspect'
  }
}

function fieldLabel(field: string): string {
  return t(FIELD_LABEL_KEYS[field] ?? field)
}

function parseAlternatives(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '')
}

function openCreate() {
  editing.value = null
  formTitle.value = ''
  formDescription.value = ''
  formRationale.value = ''
  formAlternatives.value = ''
  formError.value = null
  formOpen.value = true
}

function openEdit(item: architecture.Decision) {
  if (item.status === 'locked') return
  editing.value = item
  formTitle.value = item.title
  formDescription.value = item.description
  formRationale.value = item.rationale
  formAlternatives.value = item.alternatives.join('\n')
  formError.value = null
  formOpen.value = true
}

function closeForm() {
  if (!submitting.value) formOpen.value = false
}

watch(
  () => props.seed,
  (seed) => {
    if (!seed) return
    editing.value = null
    formTitle.value = seed.title
    formDescription.value = seed.description
    formRationale.value = seed.rationale
    formAlternatives.value = ''
    formError.value = null
    formOpen.value = true
    emit('seed-consumed')
  },
  { immediate: true },
)

async function submitForm() {
  if (submitting.value) return
  formError.value = null
  const title = formTitle.value.trim()
  if (!title) {
    formError.value = t('architecture.decisions.titleRequired')
    return
  }
  const payload = {
    title,
    description: formDescription.value.trim(),
    rationale: formRationale.value.trim(),
    alternatives: parseAlternatives(formAlternatives.value),
  }
  submitting.value = true
  try {
    if (editing.value) {
      await call(DecisionsUpdate, props.projectId, editing.value.id, payload as unknown as architecture.DecisionUpdateInput)
    } else {
      await call(DecisionsCreate, props.projectId, payload as unknown as architecture.DecisionInput)
    }
    formOpen.value = false
    emit('changed')
  } catch (e) {
    formError.value = toApiError(e).message
  } finally {
    submitting.value = false
  }
}

async function runStatus(item: architecture.Decision, target: string) {
  if (busyId.value) return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(DecisionsSetStatus, props.projectId, item.id, target)
    emit('changed')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}

function openUnlock(item: architecture.Decision) {
  unlockError.value = null
  unlockTarget.value = item
}

async function confirmUnlock() {
  const target = unlockTarget.value
  if (!target || busyId.value) return
  unlockError.value = null
  busyId.value = target.id
  try {
    await call(DecisionsUnlock, props.projectId, target.id)
    unlockTarget.value = null
    emit('changed')
  } catch (e) {
    unlockError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}

async function deleteItem(item: architecture.Decision) {
  if (busyId.value || item.status === 'locked') return
  actionError.value = null
  busyId.value = item.id
  try {
    await call(DecisionsDelete, props.projectId, item.id)
    confirmDeleteId.value = null
    emit('changed')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    busyId.value = null
  }
}

async function runCompare() {
  const ids = activeSelectedIds.value
  if (ids.length < 2 || compareLoading.value) return
  compareError.value = null
  compareLoading.value = true
  try {
    comparison.value = await call(DecisionsCompare, props.projectId, ids)
    compareOpen.value = true
  } catch (e) {
    compareError.value = toApiError(e).message
  } finally {
    compareLoading.value = false
  }
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <h3 class="text-[15px] font-semibold text-mf-text">{{ t('architecture.decisions.title') }}</h3>
        <span class="font-mono text-[11px] text-mf-muted">{{ items.length }}</span>
      </div>
      <button
        type="button"
        data-action="add"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
        @click="openCreate"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('architecture.decisions.add') }}
      </button>
    </div>

    <div class="flex flex-wrap items-end justify-between gap-3">
      <div class="flex flex-col gap-1">
        <label for="decisions-filter-status" class="text-[11px] font-medium text-mf-muted">
          {{ t('architecture.decisions.filterLabel') }}
        </label>
        <select
          id="decisions-filter-status"
          v-model="filterStatus"
          class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 text-[13px] text-mf-text"
        >
          <option value="">{{ t('architecture.decisions.all') }}</option>
          <option v-for="s in STATUSES" :key="s" :value="s">{{ t('architecture.status.' + s) }}</option>
        </select>
      </div>
      <button
        type="button"
        data-action="compare"
        :disabled="compareDisabled"
        class="rounded-md border border-mf-border px-2.5 py-1.5 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-50"
        @click="runCompare"
      >
        {{ t('architecture.decisions.compare', { count: selectedCount }) }}
      </button>
    </div>
    <p class="text-[11px] text-mf-muted">{{ t('architecture.decisions.compareHint') }}</p>

    <p
      v-if="actionError"
      role="alert"
      class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ actionError }}
    </p>
    <p
      v-if="compareError"
      role="alert"
      class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ compareError }}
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
      icon="bx-shield-quarter"
      :title="t('architecture.decisions.empty')"
      :description="t('architecture.decisions.emptyHint')"
    />

    <p v-else-if="filtered.length === 0" class="text-[13px] text-mf-muted">
      {{ t('architecture.decisions.emptyFiltered') }}
    </p>

    <div v-else class="flex flex-col gap-3">
      <article
        v-for="item in filtered"
        :key="item.id"
        :data-decision-id="item.id"
        class="rounded-lg border bg-mf-surface p-4"
        :class="item.status === 'locked' ? 'border-mf-danger/60' : 'border-mf-border'"
      >
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <input
                v-model="selectedIds"
                type="checkbox"
                :value="item.id"
                :data-compare-select="item.id"
                :aria-label="t('architecture.decisions.compareSelect', { code: item.decisionCode })"
                :title="t('architecture.decisions.compareSelect', { code: item.decisionCode })"
                class="h-3.5 w-3.5 accent-[var(--mf-primary)]"
              />
              <span class="font-mono text-[11px] font-medium text-mf-muted">{{ item.decisionCode }}</span>
              <span
                class="inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium"
                :class="statusClass(item.status)"
              >
                {{ t('architecture.status.' + item.status) }}
              </span>
              <span
                v-if="item.status === 'locked'"
                data-locked="true"
                class="inline-flex items-center gap-1 rounded-full border border-mf-danger/60 bg-mf-danger/15 px-2 py-0.5 text-[11px] font-bold tracking-wide text-mf-danger"
              >
                <i class="bx bx-lock-alt" aria-hidden="true"></i>
                {{ t('architecture.decisions.lockedBadge') }}
              </span>
            </div>

            <h4 class="mt-1.5 break-words text-[13px] font-semibold text-mf-text">{{ item.title }}</h4>
            <p v-if="item.description" class="mt-1 whitespace-pre-line break-words text-[13px] text-mf-muted">
              {{ item.description }}
            </p>
            <p v-if="item.rationale" class="mt-1 break-words text-[13px] text-mf-text">
              <span class="font-medium text-mf-muted">{{ t('architecture.decisions.rationaleLabel') }}:</span>
              {{ item.rationale }}
            </p>
            <div v-if="item.alternatives.length > 0" class="mt-2">
              <p class="text-[11px] font-medium text-mf-muted">{{ t('architecture.decisions.alternativesLabel') }}</p>
              <ul class="mt-0.5 flex list-disc flex-col gap-0.5 pl-4 text-[13px] text-mf-text">
                <li v-for="(alt, idx) in item.alternatives" :key="idx" class="break-words">{{ alt }}</li>
              </ul>
            </div>
            <p v-if="item.status === 'locked'" class="mt-2 text-[11px] font-medium text-mf-danger">
              {{ t('architecture.decisions.lockedHint') }}
            </p>
          </div>
        </div>

        <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-mf-muted">
          <span class="font-mono">{{ t('architecture.decisions.version', { version: item.version }) }}</span>
          <span v-if="item.approvedAt">{{ t('architecture.decisions.approvedAt', { time: item.approvedAt }) }}</span>
          <span v-if="item.lockedAt">{{ t('architecture.decisions.lockedAt', { time: item.lockedAt }) }}</span>
        </div>

        <div class="mt-3 flex flex-wrap items-center gap-2">
          <button
            v-if="item.status === 'draft'"
            type="button"
            data-action="approve"
            :disabled="busyId === item.id"
            class="rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="runStatus(item, 'approved')"
          >
            {{ t('architecture.decisions.approve') }}
          </button>
          <button
            v-if="item.status === 'approved'"
            type="button"
            data-action="lock"
            :disabled="busyId === item.id"
            class="inline-flex items-center gap-1 rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="runStatus(item, 'locked')"
          >
            <i class="bx bx-lock-alt" aria-hidden="true"></i>
            {{ t('architecture.decisions.lock') }}
          </button>
          <button
            v-if="item.status === 'draft' || item.status === 'approved'"
            type="button"
            data-action="supersede"
            :disabled="busyId === item.id"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
            @click="runStatus(item, 'superseded')"
          >
            {{ t('architecture.decisions.supersede') }}
          </button>
          <button
            v-if="item.status === 'locked'"
            type="button"
            data-action="unlock"
            :disabled="busyId === item.id"
            class="inline-flex items-center gap-1 rounded-md border border-mf-danger/50 px-2.5 py-1 text-[12px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
            @click="openUnlock(item)"
          >
            <i class="bx bx-lock-open-alt" aria-hidden="true"></i>
            {{ t('architecture.decisions.unlock') }}
          </button>
          <button
            v-if="item.status !== 'locked'"
            type="button"
            data-action="edit"
            :disabled="busyId === item.id"
            class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
            @click="openEdit(item)"
          >
            {{ t('architecture.common.edit') }}
          </button>
          <button
            v-if="item.status !== 'locked'"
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
          <span class="text-mf-danger">{{ t('architecture.decisions.deleteConfirm') }}</span>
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

    <!-- Dialog konfirmasi buka kunci -->
    <ModalDialog
      v-if="unlockTarget"
      :title="t('architecture.decisions.unlockTitle')"
      @close="unlockTarget = null"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">
          {{ t('architecture.decisions.unlockConfirm', { code: unlockTarget.decisionCode }) }}
        </p>
        <p
          v-if="unlockError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ unlockError }}
        </p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
            @click="unlockTarget = null"
          >
            {{ t('architecture.common.cancel') }}
          </button>
          <button
            type="button"
            data-action="confirm-unlock"
            :disabled="busyId === unlockTarget.id"
            class="rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="confirmUnlock"
          >
            {{ t('architecture.decisions.unlockSubmit') }}
          </button>
        </div>
      </div>
    </ModalDialog>

    <!-- Dialog form tambah/ubah -->
    <ModalDialog
      v-if="formOpen"
      :title="editing ? t('architecture.decisions.editTitle') : t('architecture.decisions.createTitle')"
      @close="closeForm"
    >
      <form novalidate class="flex flex-col gap-4" @submit.prevent="submitForm">
        <div class="flex flex-col gap-1">
          <label for="decision-title" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.decisions.titleLabel') }}
          </label>
          <input
            id="decision-title"
            v-model="formTitle"
            type="text"
            maxlength="300"
            :placeholder="t('architecture.decisions.titlePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="decision-description" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.decisions.descriptionLabel') }}
          </label>
          <textarea
            id="decision-description"
            v-model="formDescription"
            rows="3"
            maxlength="10000"
            :placeholder="t('architecture.decisions.descriptionPlaceholder')"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex flex-col gap-1">
          <label for="decision-rationale" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.decisions.rationaleLabel') }}
          </label>
          <textarea
            id="decision-rationale"
            v-model="formRationale"
            rows="3"
            maxlength="10000"
            :placeholder="t('architecture.decisions.rationalePlaceholder')"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
        </div>
        <div class="flex flex-col gap-1">
          <label for="decision-alternatives" class="text-[11px] font-medium text-mf-muted">
            {{ t('architecture.decisions.alternativesLabel') }}
          </label>
          <textarea
            id="decision-alternatives"
            v-model="formAlternatives"
            rows="3"
            :placeholder="t('architecture.decisions.alternativesPlaceholder')"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
          <p class="text-[11px] text-mf-muted">{{ t('architecture.decisions.alternativesHint') }}</p>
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

    <!-- Dialog perbandingan -->
    <ModalDialog
      v-if="compareOpen && comparison"
      :title="t('architecture.decisions.compareTitle')"
      @close="compareOpen = false"
    >
      <div class="overflow-x-auto">
        <table class="w-full min-w-[420px] border-collapse text-left text-[13px]">
          <thead>
            <tr>
              <th class="border-b border-mf-border px-2 py-1.5 text-[11px] font-medium text-mf-muted">
                {{ t('architecture.decisions.fieldColumn') }}
              </th>
              <th v-for="d in comparison.decisions" :key="d.id" class="border-b border-mf-border px-2 py-1.5 align-top">
                <span class="font-mono text-[11px] text-mf-muted">{{ d.decisionCode }}</span>
                <div class="font-medium text-mf-text">{{ d.title }}</div>
                <div class="text-[11px] text-mf-muted">{{ t('architecture.status.' + d.status) }}</div>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="f in comparison.fields"
              :key="f.field"
              :data-compare-field="f.field"
              :data-same="f.same ? 'true' : 'false'"
              :class="f.same ? '' : 'bg-mf-inspect/5'"
            >
              <th class="border-b border-mf-border px-2 py-1.5 align-top text-[11px] font-medium text-mf-muted">
                <div>{{ fieldLabel(f.field) }}</div>
                <span
                  class="mt-0.5 inline-flex rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
                  :class="
                    f.same
                      ? 'border-mf-success/40 bg-mf-success/10 text-mf-success'
                      : 'border-mf-inspect/40 bg-mf-inspect/10 text-mf-inspect'
                  "
                >
                  {{ f.same ? t('architecture.decisions.same') : t('architecture.decisions.different') }}
                </span>
              </th>
              <td
                v-for="(val, idx) in f.values"
                :key="idx"
                class="whitespace-pre-line break-words border-b border-mf-border px-2 py-1.5 align-top text-mf-text"
              >
                {{ val || '—' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </ModalDialog>
  </div>
</template>
