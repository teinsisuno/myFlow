<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  DesignComponentVersionsList,
  DesignComponentVersionsRestore,
  DesignComponentsCloneBuiltin,
  DesignComponentsCreate,
  DesignComponentsDelete,
  DesignComponentsUpdate,
} from '../../../wailsjs/go/main/App'
import type { design } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{
  projectId: string
  component: design.Component | null
  builtin: design.Builtin | null
  creating: boolean
  versionsOpen: boolean
}>()

const emit = defineEmits<{
  (e: 'saved', component: design.Component): void
  (e: 'cloned', component: design.Component): void
  (e: 'deleted'): void
  (e: 'dirty', dirty: boolean): void
}>()

const CATEGORIES = [
  'button',
  'input',
  'card',
  'table',
  'modal',
  'dropdown',
  'navigation',
  'form',
  'feedback',
  'other',
] as const

const mode = computed<'empty' | 'create' | 'edit' | 'builtin'>(() => {
  if (props.creating) return 'create'
  if (props.component) return 'edit'
  if (props.builtin) return 'builtin'
  return 'empty'
})

const title = computed(() => {
  if (mode.value === 'create') return t('design.editor.createTitle')
  if (mode.value === 'builtin') return t('design.editor.builtinTitle')
  return t('design.editor.title')
})

// --- Form state ---
const formName = ref('')
const formCategory = ref<string>('button')
const formDescription = ref('')
const formHtml = ref('')
const formCss = ref('')
const formTailwind = ref('')
const formDimensions = ref('')
const formStates = ref('')
const formEvents = ref('')
const formAccessibility = ref('')
const formNote = ref('')
const formError = ref<string | null>(null)
const saving = ref(false)

// --- Versions state ---
const versions = ref<design.ComponentVersion[]>([])
const versionsLoading = ref(false)
const versionsError = ref<string | null>(null)
const expandedVersion = ref<number | null>(null)
const restoreTarget = ref<design.ComponentVersion | null>(null)
const restoreError = ref<string | null>(null)
const restoring = ref(false)

// --- Delete & clone state ---
const deleteConfirming = ref(false)
const deleting = ref(false)
const actionError = ref<string | null>(null)
const cloning = ref(false)
const cloneError = ref<string | null>(null)

function parseList(text: string): string[] {
  return text
    .split(',')
    .map((part) => part.trim())
    .filter((part) => part !== '')
}

function syncForm() {
  formError.value = null
  actionError.value = null
  deleteConfirming.value = false
  cloneError.value = null
  if (mode.value === 'edit' && props.component) {
    const c = props.component
    formName.value = c.name
    formCategory.value = c.category
    formDescription.value = c.description
    formHtml.value = c.htmlTemplate
    formCss.value = c.css
    formTailwind.value = c.tailwindClasses
    formDimensions.value = c.spec.dimensions
    formStates.value = c.spec.states.join(', ')
    formEvents.value = c.spec.events.join(', ')
    formAccessibility.value = c.spec.accessibility
    formNote.value = ''
  } else if (mode.value === 'create') {
    formName.value = ''
    formCategory.value = 'button'
    formDescription.value = ''
    formHtml.value = ''
    formCss.value = ''
    formTailwind.value = ''
    formDimensions.value = ''
    formStates.value = ''
    formEvents.value = ''
    formAccessibility.value = ''
    formNote.value = ''
  }
}

let versionSeq = 0

async function loadVersions() {
  const token = ++versionSeq
  expandedVersion.value = null
  if (mode.value !== 'edit' || !props.component) {
    versions.value = []
    versionsError.value = null
    versionsLoading.value = false
    return
  }
  versionsLoading.value = true
  versionsError.value = null
  try {
    const list = await call(DesignComponentVersionsList, props.projectId, props.component.id)
    if (token !== versionSeq) return
    versions.value = Array.isArray(list) ? list : []
  } catch (e) {
    if (token !== versionSeq) return
    versions.value = []
    versionsError.value = toApiError(e).message
  } finally {
    if (token === versionSeq) versionsLoading.value = false
  }
}

// Signature primitif: reload daftar karena aksi lain (objek komponen baru
// dengan id & versi sama) tidak boleh me-reset draf form yang sedang diedit.
const syncKey = computed(() =>
  [
    props.component?.id ?? '',
    props.component?.version ?? 0,
    props.creating ? '1' : '0',
    props.builtin?.key ?? '',
  ].join('|'),
)
watch(
  syncKey,
  () => {
    syncForm()
    void loadVersions()
  },
  { immediate: true },
)

function formSnapshotOf(c: design.Component | null) {
  if (!c) {
    return {
      name: '',
      category: 'button',
      description: '',
      htmlTemplate: '',
      css: '',
      tailwindClasses: '',
      dimensions: '',
      states: '',
      events: '',
      accessibility: '',
    }
  }
  return {
    name: c.name,
    category: c.category,
    description: c.description,
    htmlTemplate: c.htmlTemplate,
    css: c.css,
    tailwindClasses: c.tailwindClasses,
    dimensions: c.spec.dimensions,
    states: c.spec.states.join(', '),
    events: c.spec.events.join(', '),
    accessibility: c.spec.accessibility,
  }
}

const dirty = computed(() => {
  if (mode.value !== 'edit' && mode.value !== 'create') return false
  const base = formSnapshotOf(mode.value === 'edit' ? props.component : null)
  return (
    formName.value !== base.name ||
    formCategory.value !== base.category ||
    formDescription.value !== base.description ||
    formHtml.value !== base.htmlTemplate ||
    formCss.value !== base.css ||
    formTailwind.value !== base.tailwindClasses ||
    formDimensions.value !== base.dimensions ||
    formStates.value !== base.states ||
    formEvents.value !== base.events ||
    formAccessibility.value !== base.accessibility
  )
})

watch(
  dirty,
  (value) => emit('dirty', value),
  { immediate: true },
)

async function save() {
  if (saving.value) return
  formError.value = null
  const name = formName.value.trim()
  if (!name) {
    formError.value = t('design.editor.nameRequired')
    return
  }
  const html = formHtml.value.trim()
  if (!html) {
    formError.value = t('design.editor.htmlRequired')
    return
  }
  const payload = {
    name,
    category: formCategory.value,
    description: formDescription.value.trim(),
    htmlTemplate: html,
    css: formCss.value.trim(),
    tailwindClasses: formTailwind.value.trim(),
    spec: {
      dimensions: formDimensions.value.trim(),
      states: parseList(formStates.value),
      events: parseList(formEvents.value),
      accessibility: formAccessibility.value.trim(),
    },
    note: formNote.value.trim(),
  }
  saving.value = true
  try {
    if (mode.value === 'edit' && props.component) {
      const updated = await call(
        DesignComponentsUpdate,
        props.projectId,
        props.component.id,
        payload as unknown as design.ComponentUpdateInput,
      )
      emit('saved', updated)
    } else {
      const created = await call(
        DesignComponentsCreate,
        props.projectId,
        payload as unknown as design.ComponentInput,
      )
      emit('saved', created)
    }
  } catch (e) {
    formError.value = toApiError(e).message
  } finally {
    saving.value = false
  }
}

async function cloneBuiltin() {
  if (!props.builtin || cloning.value) return
  cloneError.value = null
  cloning.value = true
  try {
    const created = await call(DesignComponentsCloneBuiltin, props.projectId, props.builtin.key)
    emit('cloned', created)
  } catch (e) {
    cloneError.value = toApiError(e).message
  } finally {
    cloning.value = false
  }
}

async function deleteComponent() {
  if (!props.component || deleting.value) return
  actionError.value = null
  deleting.value = true
  try {
    await call(DesignComponentsDelete, props.projectId, props.component.id)
    deleteConfirming.value = false
    emit('deleted')
  } catch (e) {
    actionError.value = toApiError(e).message
  } finally {
    deleting.value = false
  }
}

function toggleView(version: number) {
  expandedVersion.value = expandedVersion.value === version ? null : version
}

function openRestore(v: design.ComponentVersion) {
  restoreError.value = null
  restoreTarget.value = v
}

async function confirmRestore() {
  const target = restoreTarget.value
  if (!target || !props.component || restoring.value) return
  restoreError.value = null
  restoring.value = true
  try {
    const restored = await call(
      DesignComponentVersionsRestore,
      props.projectId,
      props.component.id,
      target.version,
    )
    restoreTarget.value = null
    emit('saved', restored)
  } catch (e) {
    restoreError.value = toApiError(e).message
  } finally {
    restoring.value = false
  }
}

function snapshotText(v: design.ComponentVersion): string {
  const s = v.snapshot
  return [
    t('design.versions.snapshotTitle', { version: v.version }),
    `${t('design.editor.nameLabel')}: ${s.name}`,
    `${t('design.editor.categoryLabel')}: ${s.category}`,
    `${t('design.editor.descriptionLabel')}: ${s.description || '—'}`,
    `${t('design.editor.htmlLabel')}:`,
    s.htmlTemplate,
    `${t('design.editor.cssLabel')}:`,
    s.css || '—',
    `${t('design.editor.tailwindLabel')}: ${s.tailwindClasses || '—'}`,
    `${t('design.editor.dimensionsLabel')}: ${s.spec.dimensions || '—'}`,
    `${t('design.editor.statesLabel')}: ${s.spec.states.join(', ') || '—'}`,
    `${t('design.editor.eventsLabel')}: ${s.spec.events.join(', ') || '—'}`,
    `${t('design.editor.accessibilityLabel')}: ${s.spec.accessibility || '—'}`,
  ].join('\n')
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <h3 class="text-[15px] font-semibold text-mf-text">{{ title }}</h3>

    <p v-if="mode === 'empty'" class="text-[13px] text-mf-muted">{{ t('design.editor.empty') }}</p>

    <!-- Mode builtin: read-only + salin ke proyek -->
    <template v-else-if="mode === 'builtin' && builtin">
      <div class="flex flex-col gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <h4 class="break-words text-[13px] font-semibold text-mf-text">{{ builtin.name }}</h4>
          <span class="rounded-full border border-mf-border bg-mf-app px-2 py-0.5 text-[11px] font-medium text-mf-muted">
            {{ t('design.editor.categories.' + builtin.category) }}
          </span>
        </div>
        <p class="break-all font-mono text-[12px] text-mf-muted">{{ builtin.key }}</p>
        <p class="break-words text-[13px] text-mf-text">{{ builtin.description }}</p>
        <dl class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-3 text-[12px]">
          <div class="flex gap-2">
            <dt class="shrink-0 text-mf-muted">{{ t('design.inspector.designToken') }}:</dt>
            <dd class="break-all font-mono text-mf-text">{{ builtin.tokens.join(' ') || '—' }}</dd>
          </div>
          <div class="flex gap-2">
            <dt class="shrink-0 text-mf-muted">{{ t('design.editor.dimensionsLabel') }}:</dt>
            <dd class="text-mf-text">{{ builtin.spec.dimensions || '—' }}</dd>
          </div>
          <div class="flex gap-2">
            <dt class="shrink-0 text-mf-muted">{{ t('design.editor.statesLabel') }}:</dt>
            <dd class="text-mf-text">{{ builtin.spec.states.join(', ') || '—' }}</dd>
          </div>
          <div class="flex gap-2">
            <dt class="shrink-0 text-mf-muted">{{ t('design.editor.eventsLabel') }}:</dt>
            <dd class="text-mf-text">{{ builtin.spec.events.join(', ') || '—' }}</dd>
          </div>
          <div class="flex gap-2">
            <dt class="shrink-0 text-mf-muted">{{ t('design.editor.accessibilityLabel') }}:</dt>
            <dd class="text-mf-text">{{ builtin.spec.accessibility || '—' }}</dd>
          </div>
        </dl>
        <p class="text-[11px] text-mf-muted">{{ t('design.editor.builtinHint') }}</p>
        <p
          v-if="cloneError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ cloneError }}
        </p>
        <button
          type="button"
          data-action="clone-builtin"
          :disabled="cloning"
          class="inline-flex items-center justify-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
          @click="cloneBuiltin"
        >
          <i class="bx bx-copy" aria-hidden="true"></i>
          {{ cloning ? t('design.editor.cloning') : t('design.editor.cloneButton') }}
        </button>
      </div>
    </template>

    <!-- Mode create / edit -->
    <template v-else>
      <form novalidate class="flex flex-col gap-3" @submit.prevent="save">
        <div class="flex flex-col gap-1">
          <span class="text-[11px] font-medium text-mf-muted">{{ t('design.editor.keyLabel') }}</span>
          <code
            v-if="mode === 'edit' && component"
            data-component-key
            class="break-all rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 font-mono text-[12px] text-mf-text"
          >{{ component.componentKey }}</code>
          <span v-else class="text-[12px] italic text-mf-muted">{{ t('design.editor.keyAuto') }}</span>
        </div>

        <div class="flex flex-col gap-1">
          <label for="component-name" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.editor.nameLabel') }}
          </label>
          <input
            id="component-name"
            v-model="formName"
            type="text"
            maxlength="120"
            :placeholder="t('design.editor.namePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>

        <div class="flex flex-col gap-1">
          <label for="component-category" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.editor.categoryLabel') }}
          </label>
          <select
            id="component-category"
            v-model="formCategory"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option v-for="cat in CATEGORIES" :key="cat" :value="cat">
              {{ t('design.editor.categories.' + cat) }}
            </option>
          </select>
        </div>

        <div class="flex flex-col gap-1">
          <label for="component-description" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.editor.descriptionLabel') }}
          </label>
          <textarea
            id="component-description"
            v-model="formDescription"
            rows="2"
            maxlength="2000"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          ></textarea>
        </div>

        <div class="flex flex-col gap-1">
          <label for="component-html" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.editor.htmlLabel') }}
          </label>
          <textarea
            id="component-html"
            v-model="formHtml"
            rows="5"
            spellcheck="false"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[12px] text-mf-text"
          ></textarea>
        </div>

        <div class="flex flex-col gap-1">
          <label for="component-css" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.editor.cssLabel') }}
          </label>
          <textarea
            id="component-css"
            v-model="formCss"
            rows="4"
            spellcheck="false"
            class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[12px] text-mf-text"
          ></textarea>
        </div>

        <div class="flex flex-col gap-1">
          <label for="component-tailwind" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.editor.tailwindLabel') }}
          </label>
          <input
            id="component-tailwind"
            v-model="formTailwind"
            type="text"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[12px] text-mf-text"
          />
        </div>

        <fieldset class="flex flex-col gap-2 rounded-md border border-mf-border p-3">
          <legend class="px-1 text-[11px] font-medium text-mf-muted">{{ t('design.editor.specTitle') }}</legend>
          <div class="flex flex-col gap-1">
            <label for="component-dimensions" class="text-[11px] font-medium text-mf-muted">
              {{ t('design.editor.dimensionsLabel') }}
            </label>
            <input
              id="component-dimensions"
              v-model="formDimensions"
              type="text"
              class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1 text-[12px] text-mf-text"
            />
          </div>
          <div class="flex flex-col gap-1">
            <label for="component-states" class="text-[11px] font-medium text-mf-muted">
              {{ t('design.editor.statesLabel') }}
            </label>
            <input
              id="component-states"
              v-model="formStates"
              type="text"
              class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1 text-[12px] text-mf-text"
            />
            <p class="text-[10px] text-mf-muted">{{ t('design.editor.statesHint') }}</p>
          </div>
          <div class="flex flex-col gap-1">
            <label for="component-events" class="text-[11px] font-medium text-mf-muted">
              {{ t('design.editor.eventsLabel') }}
            </label>
            <input
              id="component-events"
              v-model="formEvents"
              type="text"
              class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1 text-[12px] text-mf-text"
            />
            <p class="text-[10px] text-mf-muted">{{ t('design.editor.eventsHint') }}</p>
          </div>
          <div class="flex flex-col gap-1">
            <label for="component-accessibility" class="text-[11px] font-medium text-mf-muted">
              {{ t('design.editor.accessibilityLabel') }}
            </label>
            <input
              id="component-accessibility"
              v-model="formAccessibility"
              type="text"
              class="rounded-md border border-mf-border bg-mf-app px-2.5 py-1 text-[12px] text-mf-text"
            />
          </div>
        </fieldset>

        <div class="flex flex-col gap-1">
          <label for="component-note" class="text-[11px] font-medium text-mf-muted">
            {{ t('design.editor.noteLabel') }}
          </label>
          <input
            id="component-note"
            v-model="formNote"
            type="text"
            :placeholder="t('design.editor.notePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>

        <p
          v-if="formError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ formError }}
        </p>

        <button
          type="submit"
          data-action="save-component"
          :disabled="saving"
          class="inline-flex items-center justify-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
        >
          <i class="bx bx-save" aria-hidden="true"></i>
          {{ saving ? t('design.editor.saving') : t('design.editor.save') }}
        </button>
      </form>

      <template v-if="mode === 'edit' && component">
        <div class="flex flex-col gap-2 border-t border-mf-border pt-3">
          <p
            v-if="actionError"
            role="alert"
            class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
          >
            {{ actionError }}
          </p>
          <button
            type="button"
            data-action="delete-component"
            :disabled="deleting"
            class="inline-flex items-center justify-center gap-1.5 rounded-md border border-mf-danger/50 px-3 py-1.5 text-[13px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
            @click="deleteConfirming = true"
          >
            <i class="bx bx-trash" aria-hidden="true"></i>
            {{ t('design.editor.deleteButton') }}
          </button>
          <div
            v-if="deleteConfirming"
            class="flex flex-wrap items-center gap-2 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px]"
          >
            <span class="text-mf-danger">{{ t('design.editor.deleteConfirm') }}</span>
            <button
              type="button"
              data-action="confirm-delete-component"
              :disabled="deleting"
              class="rounded-md bg-mf-danger px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
              @click="deleteComponent"
            >
              {{ t('design.tokens.confirmDelete') }}
            </button>
            <button
              type="button"
              data-action="cancel-delete-component"
              :disabled="deleting"
              class="rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text hover:bg-mf-app"
              @click="deleteConfirming = false"
            >
              {{ t('common.cancel') }}
            </button>
          </div>
        </div>

        <section v-if="versionsOpen" class="flex flex-col gap-2 border-t border-mf-border pt-3">
          <h4 class="text-[13px] font-semibold text-mf-text">{{ t('design.versions.title') }}</h4>
          <div v-if="versionsLoading" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
            <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
            {{ t('design.loading') }}
          </div>
          <p
            v-else-if="versionsError"
            role="alert"
            class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
          >
            {{ versionsError }}
          </p>
          <p v-else-if="versions.length === 0" class="text-[12px] text-mf-muted">
            {{ t('design.versions.empty') }}
          </p>
          <ul v-else class="flex flex-col gap-2">
            <li
              v-for="v in versions"
              :key="v.id"
              :data-version="v.version"
              class="rounded-md border border-mf-border bg-mf-app p-2.5"
            >
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="min-w-0">
                  <p class="text-[12px] font-semibold text-mf-text">
                    {{ t('design.versions.version', { version: v.version }) }}
                  </p>
                  <p class="break-words text-[11px] text-mf-muted">
                    {{ v.note || '—' }} · {{ t('design.versions.author', { author: v.author }) }} ·
                    {{ v.createdAt }}
                  </p>
                </div>
                <div class="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    data-action="view-version"
                    class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-surface"
                    @click="toggleView(v.version)"
                  >
                    {{ expandedVersion === v.version ? t('design.versions.hide') : t('design.versions.view') }}
                  </button>
                  <button
                    type="button"
                    data-action="restore-version"
                    class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-surface"
                    @click="openRestore(v)"
                  >
                    {{ t('design.versions.restore') }}
                  </button>
                </div>
              </div>
              <pre
                v-if="expandedVersion === v.version"
                data-version-snapshot
                class="mt-2 max-h-48 overflow-auto rounded bg-mf-surface p-2 font-mono text-[11px] text-mf-text"
              >{{ snapshotText(v) }}</pre>
            </li>
          </ul>
        </section>
      </template>
    </template>

    <ModalDialog
      v-if="restoreTarget"
      :title="t('design.versions.restoreTitle')"
      @close="restoreTarget = null"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">
          {{ t('design.versions.restoreConfirm', { version: restoreTarget.version }) }}
        </p>
        <p
          v-if="restoreError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ restoreError }}
        </p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
            @click="restoreTarget = null"
          >
            {{ t('design.versions.cancel') }}
          </button>
          <button
            type="button"
            data-action="confirm-restore"
            :disabled="restoring"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="confirmRestore"
          >
            {{ t('design.versions.restoreSubmit') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </div>
</template>
