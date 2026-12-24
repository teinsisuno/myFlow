<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { IdeaGet, IdeaSave } from '../../../wailsjs/go/main/App'
import type { idea } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { useAutosave } from '../../composables/useAutosave'
import { t } from '../../i18n'
import StatusBadge from './StatusBadge.vue'

const props = defineProps<{
  projectId: string
}>()

const REQUIRED_FIELDS = ['whatToBuild', 'problem', 'solution', 'expectedOutcome'] as const
const ADDITIONAL_FIELDS = [
  'description',
  'targetUsers',
  'businessObjectives',
  'functionalRequirements',
  'nonFunctionalRequirements',
  'scope',
  'outOfScope',
  'constraints',
  'assumptions',
  'risks',
] as const
const ALL_FIELDS = [...REQUIRED_FIELDS, ...ADDITIONAL_FIELDS] as const

type RequiredField = (typeof REQUIRED_FIELDS)[number]
type IdeaField = (typeof ALL_FIELDS)[number]
type IdeaFormState = Record<IdeaField, string>

interface SavePayload {
  projectId: string
  input: IdeaFormState
}

function emptyState(): IdeaFormState {
  const state = {} as IdeaFormState
  for (const key of ALL_FIELDS) state[key] = ''
  return state
}

const form = reactive<IdeaFormState>(emptyState())
const loading = ref(true)
const loadError = ref<string | null>(null)
const additionalOpen = ref(false)
// Mencegah watcher form menjadwalkan autosave saat data dimuat/diisi dari backend.
let hydrating = false

const autosave = useAutosave<SavePayload>({
  save: async (payload) => {
    await call(IdeaSave, payload.projectId, { ...payload.input } as unknown as idea.IdeaInput)
  },
})
const saveStatus = autosave.status
const saveError = autosave.error

function snapshot(): IdeaFormState {
  const out = {} as IdeaFormState
  for (const key of ALL_FIELDS) out[key] = form[key]
  return out
}

function applyIdea(data: Partial<Record<IdeaField, unknown>>) {
  hydrating = true
  for (const key of ALL_FIELDS) {
    const value = data[key]
    form[key] = typeof value === 'string' ? value : ''
  }
  hydrating = false
}

async function load(projectId: string) {
  loading.value = true
  loadError.value = null
  try {
    const data = await call(IdeaGet, projectId)
    if (projectId !== props.projectId) return
    applyIdea(data as unknown as Record<IdeaField, unknown>)
  } catch (e) {
    if (projectId !== props.projectId) return
    loadError.value = toApiError(e).message
  } finally {
    if (projectId === props.projectId) loading.value = false
  }
}

onMounted(() => {
  void load(props.projectId)
})

watch(
  () => props.projectId,
  (projectId) => {
    autosave.cancel()
    applyIdea({})
    void load(projectId)
  },
)

watch(
  form,
  () => {
    if (hydrating || loading.value) return
    autosave.schedule({ projectId: props.projectId, input: snapshot() })
  },
  { deep: true, flush: 'sync' },
)

const missingRequired = computed<RequiredField[]>(() =>
  REQUIRED_FIELDS.filter((key) => form[key].trim() === ''),
)

const completeness = computed(() => (missingRequired.value.length === 0 ? 'complete' : 'draft'))

const missingText = computed(() =>
  missingRequired.value.map((key) => t(`idea.form.missing.${key}`)).join(', '),
)

const autosaveText = computed(() => {
  switch (saveStatus.value) {
    case 'saving':
      return t('idea.form.saving')
    case 'saved':
      return t('idea.form.saved')
    case 'error':
      return t('idea.form.saveError', { message: saveError.value ?? '' })
    default:
      return ''
  }
})

const autosaveTextClass = computed(() => {
  switch (saveStatus.value) {
    case 'saved':
      return 'text-mf-success'
    case 'error':
      return 'text-mf-danger'
    default:
      return 'text-mf-muted'
  }
})

async function saveNow() {
  if (loading.value || loadError.value || saveStatus.value === 'saving') return
  autosave.schedule({ projectId: props.projectId, input: snapshot() })
  await autosave.flush()
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <div v-if="loading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('idea.form.loading') }}
    </div>

    <div v-else-if="loadError" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('idea.form.loadError') }}</p>
      <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ loadError }}</p>
      <button
        type="button"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="load(projectId)"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else>
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <span class="text-[11px] font-medium uppercase tracking-wide text-mf-muted">
            {{ t('idea.form.statusLabel') }}
          </span>
          <span data-completeness>
            <StatusBadge :status="completeness" />
          </span>
        </div>
        <div class="flex items-center gap-3">
          <span
            data-autosave-status
            role="status"
            aria-live="polite"
            class="inline-flex items-center gap-1.5 text-[13px]"
            :class="autosaveTextClass"
          >
            <template v-if="autosaveText">
              <i
                class="bx text-base"
                :class="
                  saveStatus === 'saving'
                    ? 'bx-loader-alt bx-spin'
                    : saveStatus === 'error'
                      ? 'bx-error-circle'
                      : 'bx-check-circle'
                "
                aria-hidden="true"
              ></i>
              {{ autosaveText }}
            </template>
          </span>
          <button
            type="button"
            data-action="save"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
            :disabled="saveStatus === 'saving'"
            @click="saveNow"
          >
            <i class="bx bx-save" aria-hidden="true"></i>
            {{ t('idea.actions.save') }}
          </button>
        </div>
      </div>

      <p
        v-if="missingRequired.length > 0"
        data-warning="required"
        role="status"
        class="flex items-start gap-2 rounded-md border border-mf-inspect/40 bg-mf-inspect/10 px-3 py-2 text-[13px] text-mf-inspect"
      >
        <i class="bx bx-error-circle mt-0.5 shrink-0" aria-hidden="true"></i>
        <span>{{ t('idea.form.missingRequired', { fields: missingText }) }}</span>
      </p>

      <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div v-for="key in REQUIRED_FIELDS" :key="key" class="flex flex-col gap-1.5">
          <label :for="'idea-field-' + key" class="text-[13px] font-medium text-mf-text">
            {{ t('idea.form.' + key + 'Label') }}
          </label>
          <textarea
            :id="'idea-field-' + key"
            v-model="form[key]"
            rows="5"
            maxlength="20000"
            :placeholder="t('idea.form.' + key + 'Placeholder')"
            class="min-h-[140px] w-full resize-y rounded-md border border-mf-border bg-mf-app px-3 py-2 text-[13px] text-mf-text placeholder:text-mf-muted"
          ></textarea>
        </div>
      </div>

      <section class="rounded-lg border border-mf-border bg-mf-surface">
        <button
          type="button"
          data-additional-toggle
          :aria-expanded="additionalOpen"
          aria-controls="idea-additional-fields"
          class="flex w-full items-center justify-between gap-2 px-4 py-3 text-left"
          @click="additionalOpen = !additionalOpen"
        >
          <span class="flex flex-col">
            <span class="text-[13px] font-semibold text-mf-text">{{ t('idea.form.additionalTitle') }}</span>
            <span class="text-[11px] text-mf-muted">{{ t('idea.form.additionalDesc') }}</span>
          </span>
          <span class="flex items-center gap-1 text-[11px] text-mf-muted">
            <span class="sr-only">
              {{ additionalOpen ? t('idea.form.hideAdditional') : t('idea.form.showAdditional') }}
            </span>
            <i class="bx text-lg" :class="additionalOpen ? 'bx-chevron-up' : 'bx-chevron-down'" aria-hidden="true"></i>
          </span>
        </button>
        <div v-show="additionalOpen" id="idea-additional-fields" class="border-t border-mf-border p-4">
          <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
            <div v-for="key in ADDITIONAL_FIELDS" :key="key" class="flex flex-col gap-1">
              <label :for="'idea-field-' + key" class="text-[11px] font-medium text-mf-muted">
                {{ t('idea.form.fields.' + key) }}
              </label>
              <textarea
                :id="'idea-field-' + key"
                v-model="form[key]"
                rows="2"
                maxlength="20000"
                class="w-full resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
              ></textarea>
            </div>
          </div>
        </div>
      </section>

      <section class="flex items-start gap-2.5 rounded-lg border border-mf-border bg-mf-surface p-4">
        <i class="bx bx-bulb mt-0.5 text-base text-mf-muted" aria-hidden="true"></i>
        <div>
          <h3 class="text-[13px] font-semibold text-mf-text">{{ t('idea.aiTitle') }}</h3>
          <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('idea.aiNote') }}</p>
        </div>
      </section>
    </template>
  </div>
</template>
