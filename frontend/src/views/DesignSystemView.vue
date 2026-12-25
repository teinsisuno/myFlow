<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  DesignAiPatch,
  DesignBuiltinsList,
  DesignComponentsList,
  DesignPreviewHtml,
  DesignPreviewHtmlFor,
  DesignTokensList,
} from '../../wailsjs/go/main/App'
import type { design, features } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import type { InspectPayload, InspectorData } from '../lib/canvasBridge'
import { t } from '../i18n'
import { useAiFeaturesStore } from '../stores/aiFeatures'
import { useProjectStore } from '../stores/project'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import ModalDialog from '../components/common/ModalDialog.vue'
import SandboxFrame from '../components/canvas/SandboxFrame.vue'
import AiUnavailableNotice from '../components/ai/AiUnavailableNotice.vue'
import AiGenerationNotice from '../components/ai/AiGenerationNotice.vue'
import AiProposalPanel from '../components/ai/AiProposalPanel.vue'
import TokenPanel from '../components/design/TokenPanel.vue'
import ComponentEditor from '../components/design/ComponentEditor.vue'
import InspectorPopup from '../components/design/InspectorPopup.vue'

const store = useProjectStore()
const ai = useAiFeaturesStore()

// --- Aksi AI Design System (sesi 14): usulan patch token/komponen ---
const designAiInstruction = ref('')
const designAiBusy = ref(false)
const designAiError = ref<string | null>(null)
const designAiResult = ref<features.GenerationResult | null>(null)
const designAiDone = computed(() =>
  designAiResult.value?.valid ? t('ai.design.aiDone') : null,
)
const designProposals = computed(() =>
  ai.proposals.filter((p) => p.type === 'design_tokens_patch'),
)

async function runDesignAi() {
  const projectId = store.activeProject?.id
  const instruction = designAiInstruction.value.trim()
  if (!projectId || designAiBusy.value || !ai.configured || instruction === '') return
  designAiBusy.value = true
  designAiError.value = null
  designAiResult.value = null
  try {
    const request = { instruction, language: '' } as unknown as features.DesignAiRequest
    const res = await call(DesignAiPatch, projectId, request)
    if (projectId !== store.activeProject?.id) return
    designAiResult.value = res
    if (res.valid) {
      designAiInstruction.value = ''
      await ai.refresh(projectId)
    }
  } catch (e) {
    if (projectId === store.activeProject?.id) designAiError.value = toApiError(e).message
  } finally {
    designAiBusy.value = false
  }
}

function onDesignProposalDecided() {
  reload()
}

const tokens = ref<design.Token[]>([])
const components = ref<design.Component[]>([])
const builtins = ref<design.Builtin[]>([])
const previewHtml = ref('')
const listsLoading = ref(false)
const previewLoading = ref(false)
const listsError = ref<string | null>(null)

const selectedKey = ref<string | null>(null)
const creating = ref(false)
const inspector = ref<InspectorData | null>(null)
const previewFilter = ref('')
const versionsOpen = ref(true)
const previewHost = ref<HTMLElement | null>(null)
const editorDirty = ref(false)
const pendingSelection = ref<(() => void) | null>(null)

const project = computed(() => store.activeProject)
const pageLoading = computed(() => !store.loaded && !store.error)

const selectedComponent = computed(
  () => components.value.find((c) => c.componentKey === selectedKey.value) ?? null,
)
const selectedBuiltin = computed(
  () => builtins.value.find((b) => b.key === selectedKey.value) ?? null,
)

let requestSeq = 0
let previewSeq = 0

function allKeys(): string[] {
  return [...builtins.value.map((b) => b.key), ...components.value.map((c) => c.componentKey)]
}

async function loadAll(projectId: string) {
  const token = ++requestSeq
  listsLoading.value = true
  listsError.value = null
  try {
    const filterKey = previewFilter.value
    const previewCall = filterKey
      ? call(DesignPreviewHtmlFor, projectId, filterKey)
      : call(DesignPreviewHtml, projectId)
    const [toks, comps, built, html] = await Promise.all([
      call(DesignTokensList, projectId),
      call(DesignComponentsList, projectId),
      call(DesignBuiltinsList, projectId),
      previewCall,
    ])
    if (token !== requestSeq) return
    tokens.value = Array.isArray(toks) ? toks : []
    components.value = Array.isArray(comps) ? comps : []
    builtins.value = Array.isArray(built) ? built : []
    previewHtml.value = typeof html === 'string' ? html : ''
    // Filter/pilihan yang komponennya sudah tidak ada dikembalikan ke "semua".
    if (previewFilter.value && !allKeys().includes(previewFilter.value)) {
      previewFilter.value = ''
      const full = await call(DesignPreviewHtml, projectId)
      if (token === requestSeq && typeof full === 'string') previewHtml.value = full
    }
    if (selectedKey.value && !allKeys().includes(selectedKey.value)) {
      selectedKey.value = null
    }
  } catch (e) {
    if (token !== requestSeq) return
    listsError.value = toApiError(e).message
  } finally {
    if (token === requestSeq) listsLoading.value = false
  }
}

async function loadPreview() {
  const projectId = store.activeProject?.id
  if (!projectId) return
  const token = ++previewSeq
  previewLoading.value = true
  listsError.value = null
  try {
    const filterKey = previewFilter.value
    const html = filterKey
      ? await call(DesignPreviewHtmlFor, projectId, filterKey)
      : await call(DesignPreviewHtml, projectId)
    if (token !== previewSeq || projectId !== store.activeProject?.id) return
    previewHtml.value = typeof html === 'string' ? html : ''
  } catch (e) {
    if (token !== previewSeq) return
    listsError.value = toApiError(e).message
  } finally {
    if (token === previewSeq) previewLoading.value = false
  }
}

function reload() {
  const projectId = store.activeProject?.id
  if (projectId) void loadAll(projectId)
}

function onFilterChange(event: Event) {
  previewFilter.value = (event.target as HTMLSelectElement).value
  void loadPreview()
}

function onInspect(payload: InspectPayload) {
  const selectionChanges = selectedKey.value !== payload.id || creating.value
  if (selectionChanges && editorDirty.value) {
    pendingSelection.value = () => applyInspect(payload)
    return
  }
  applyInspect(payload)
}

function applyInspect(payload: InspectPayload) {
  const comp = components.value.find((c) => c.componentKey === payload.id)
  const built = builtins.value.find((b) => b.key === payload.id)
  if (!comp && !built) return
  const source = comp ?? built!
  // Koordinat klik relatif terhadap iframe → koordinat viewport untuk popup fixed.
  const rect = previewHost.value?.getBoundingClientRect()
  const baseX = rect ? rect.left : 0
  const baseY = rect ? rect.top : 0
  const designTokens = payload.tokens || (built ? built.tokens.join(' ') : '')
  inspector.value = {
    id: payload.id,
    tag: payload.tag,
    cssClass: payload.classes,
    tailwindClass: payload.tailwind || source.tailwindClasses,
    designToken: designTokens,
    dimensions: source.spec.dimensions,
    states: [...source.spec.states],
    events: [...source.spec.events],
    accessibility: source.spec.accessibility,
    description: source.description,
    x: baseX + payload.x,
    y: baseY + payload.y,
  }
  selectedKey.value = payload.id
  creating.value = false
}

function newComponentImmediate() {
  creating.value = true
  selectedKey.value = null
  inspector.value = null
}

function newComponent() {
  if (editorDirty.value) {
    pendingSelection.value = () => newComponentImmediate()
    return
  }
  newComponentImmediate()
}

function confirmDiscard() {
  const action = pendingSelection.value
  pendingSelection.value = null
  if (action) action()
}

function cancelDiscard() {
  pendingSelection.value = null
}

function onSaved(component: design.Component) {
  inspector.value = null
  creating.value = false
  selectedKey.value = component.componentKey
  reload()
}

function onCloned(component: design.Component) {
  inspector.value = null
  creating.value = false
  selectedKey.value = component.componentKey
  reload()
}

function onDeleted() {
  inspector.value = null
  creating.value = false
  selectedKey.value = null
  reload()
}

watch(
  () => store.activeProject?.id ?? null,
  (projectId) => {
    requestSeq++
    previewSeq++
    tokens.value = []
    components.value = []
    builtins.value = []
    previewHtml.value = ''
    listsError.value = null
    listsLoading.value = false
    previewLoading.value = false
    selectedKey.value = null
    creating.value = false
    inspector.value = null
    previewFilter.value = ''
    versionsOpen.value = true
    designAiInstruction.value = ''
    designAiBusy.value = false
    designAiError.value = null
    designAiResult.value = null
    void ai.loadForProject(projectId ?? null, true)
    if (projectId) void loadAll(projectId)
  },
  { immediate: true },
)
</script>

<template>
  <section class="p-6">
    <PageHeader
      :title="t('pages.designSystem.title')"
      :description="t('pages.designSystem.description')"
    />

    <div v-if="pageLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('design.loading') }}
    </div>

    <div v-else-if="store.error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('design.loadError') }}</p>
      <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ store.error }}</p>
      <button
        type="button"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="store.loadProjects()"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <EmptyState
      v-else-if="!project"
      icon="bx-palette"
      :title="t('design.noProjectTitle')"
      :description="t('design.noProjectBody')"
    />

    <div
      v-else
      data-design-grid
      class="grid grid-cols-1 gap-4 lg:grid-cols-[240px_minmax(0,1fr)] xl:grid-cols-[250px_minmax(0,1fr)_330px]"
    >
      <!-- Panel kiri: design token -->
      <aside class="min-w-0 rounded-lg border border-mf-border bg-mf-surface p-3">
        <TokenPanel
          :key="'tok-' + project.id"
          :project-id="project.id"
          :tokens="tokens"
          :loading="listsLoading"
          :error="listsError"
          @changed="reload"
          @retry="reload"
        />
      </aside>

      <!-- Area utama: galeri komponen dalam iframe sandbox -->
      <div class="flex min-w-0 flex-col gap-3">
        <section class="flex min-w-0 flex-col rounded-lg border border-mf-border bg-mf-surface">
          <header class="flex flex-wrap items-end justify-between gap-3 border-b border-mf-border px-4 py-3">
            <div class="min-w-0">
              <h3 class="text-[15px] font-semibold text-mf-text">{{ t('design.previewTitle') }}</h3>
              <p class="mt-0.5 text-[11px] text-mf-muted">{{ t('design.previewHint') }}</p>
            </div>
            <div class="flex flex-wrap items-end gap-2">
              <div class="flex flex-col gap-1">
                <label for="preview-filter" class="text-[10px] font-medium text-mf-muted">
                  {{ t('design.previewFilterLabel') }}
                </label>
                <select
                  id="preview-filter"
                  :value="previewFilter"
                  class="max-w-[180px] rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
                  @change="onFilterChange"
                >
                  <option value="">{{ t('design.allComponents') }}</option>
                  <optgroup :label="t('design.builtinSection')">
                    <option v-for="b in builtins" :key="b.key" :value="b.key">{{ b.name }}</option>
                  </optgroup>
                  <optgroup v-if="components.length > 0" :label="t('design.projectSection')">
                    <option v-for="c in components" :key="c.id" :value="c.componentKey">{{ c.name }}</option>
                  </optgroup>
                </select>
              </div>
              <button
                type="button"
                data-action="new-component"
                class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-2.5 py-1.5 text-[12px] font-medium text-white transition-opacity hover:opacity-90"
                @click="newComponent"
              >
                <i class="bx bx-plus" aria-hidden="true"></i>
                {{ t('design.newComponent') }}
              </button>
              <button
                type="button"
                data-action="versions"
                :disabled="!selectedComponent"
                :aria-pressed="versionsOpen"
                class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-2.5 py-1.5 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-50"
                @click="versionsOpen = !versionsOpen"
              >
                <i class="bx bx-history" aria-hidden="true"></i>
                {{ t('design.versionsButton') }}
              </button>
            </div>
          </header>

          <div class="p-4">
            <div
              ref="previewHost"
              class="relative h-[520px] overflow-hidden rounded-md border border-mf-border bg-mf-canvas"
            >
              <SandboxFrame
                v-if="previewHtml"
                :srcdoc="previewHtml"
                :title="t('design.previewTitle')"
                @inspect="onInspect"
              />
              <div
                v-else-if="listsLoading || previewLoading"
                role="status"
                class="flex h-full items-center justify-center gap-2 text-[13px] text-mf-muted"
              >
                <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
                {{ t('design.previewLoading') }}
              </div>
              <div v-else class="flex h-full items-center justify-center p-4 text-[13px] text-mf-muted">
                {{ t('design.previewEmpty') }}
              </div>
            </div>
            <InspectorPopup v-if="inspector" :data="inspector" @close="inspector = null" />
          </div>
        </section>

        <section
          data-design-ai-section
          class="flex items-start gap-2.5 rounded-lg border border-mf-border bg-mf-surface p-4"
        >
          <i class="bx bx-bulb mt-0.5 text-base text-mf-primary" aria-hidden="true"></i>
          <div class="flex min-w-0 flex-1 flex-col gap-2">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h3 class="text-[13px] font-semibold text-mf-text">{{ t('design.aiTitle') }}</h3>
              <span
                v-if="ai.status"
                data-design-ai-version
                class="rounded-full border border-mf-border bg-mf-app px-2 py-0.5 text-[11px] text-mf-muted"
              >
                {{ t('ai.design.aiVersion', { version: ai.status.designVersion }) }}
              </span>
            </div>
            <AiUnavailableNotice :status="ai.status" />
            <template v-if="ai.status && ai.configured">
              <label for="design-ai-instruction" class="text-[11px] font-medium text-mf-muted">
                {{ t('ai.design.aiPromptLabel') }}
              </label>
              <textarea
                id="design-ai-instruction"
                v-model="designAiInstruction"
                rows="2"
                :placeholder="t('ai.design.aiPromptPlaceholder')"
                class="rounded-md border border-mf-border bg-mf-app px-2.5 py-2 text-[12px] text-mf-text"
              ></textarea>
              <div>
                <button
                  type="button"
                  data-action="design-ai-patch"
                  :disabled="designAiBusy || designAiInstruction.trim() === ''"
                  class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
                  @click="runDesignAi"
                >
                  <i class="bx bx-sparkles" aria-hidden="true"></i>
                  {{ designAiBusy ? t('ai.design.aiRunning') : t('ai.design.aiSubmit') }}
                </button>
              </div>
            </template>
            <AiGenerationNotice
              :loading="designAiBusy"
              :error="designAiError"
              :result="designAiResult"
              :done-message="designAiDone"
              :loading-text="t('ai.design.aiRunning')"
            />
            <section class="flex flex-col gap-2 border-t border-mf-border pt-3">
              <h4 class="text-[12px] font-semibold text-mf-text">{{ t('ai.design.aiProposalsTitle') }}</h4>
              <AiProposalPanel
                :project-id="project.id"
                :proposals="designProposals"
                :loading="ai.proposalsLoading"
                :error="ai.error"
                :empty-text="t('ai.design.aiProposalsEmpty')"
                @decided="onDesignProposalDecided"
              />
            </section>
          </div>
        </section>
      </div>

      <!-- Panel kanan: editor komponen + riwayat versi (menumpuk di bawah galeri pada lg, kolom ke-3 pada xl) -->
      <aside
        data-editor-panel
        class="min-w-0 rounded-lg border border-mf-border bg-mf-surface p-4 lg:col-span-2 xl:col-span-1"
      >
        <ComponentEditor
          :key="'editor-' + project.id"
          :project-id="project.id"
          :component="selectedComponent"
          :builtin="selectedBuiltin"
          :creating="creating"
          :versions-open="versionsOpen"
          @saved="onSaved"
          @cloned="onCloned"
          @deleted="onDeleted"
          @dirty="editorDirty = $event"
        />
      </aside>
    </div>

    <ModalDialog
      v-if="pendingSelection"
      :title="t('design.editor.unsavedTitle')"
      @close="cancelDiscard"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">{{ t('design.editor.unsavedConfirm') }}</p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
            @click="cancelDiscard"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-action="discard-changes"
            class="rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90"
            @click="confirmDiscard"
          >
            {{ t('design.editor.discard') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </section>
</template>
