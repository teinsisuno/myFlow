<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  ArchitectureDocumentMessagesList,
  ArchitectureDocumentsGet,
  ArchitectureMessagesList,
  ArchitectureReset,
  DecisionsList,
} from '../../wailsjs/go/main/App'
import type { architecture } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import { t } from '../i18n'
import { useAiFeaturesStore } from '../stores/aiFeatures'
import { useProjectStore } from '../stores/project'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import ModalDialog from '../components/common/ModalDialog.vue'
import ChatPanel from '../components/architecture/ChatPanel.vue'
import ArchitectureDocumentPanel from '../components/architecture/ArchitectureDocumentPanel.vue'
import ExportPanel from '../components/architecture/ExportPanel.vue'

type RightTab = 'decisions' | 'structure' | 'db_diagram' | 'export'
const RIGHT_TABS: RightTab[] = ['decisions', 'structure', 'db_diagram', 'export']

const store = useProjectStore()
const ai = useAiFeaturesStore()
const router = useRouter()
const rightTab = ref<RightTab>('decisions')
const messages = ref<architecture.Message[]>([])
const documents = ref<architecture.Document[]>([])
const docMessages = ref<architecture.DocumentMessage[]>([])
const lockedDecisions = ref<architecture.Decision[]>([])
const listsLoading = ref(false)
const docMessagesLoading = ref(false)
const listsError = ref<string | null>(null)
const resetOpen = ref(false)
const resetting = ref(false)
const resetError = ref<string | null>(null)

const project = computed(() => store.activeProject)
const pageLoading = computed(() => !store.loaded && !store.error)
const activeDoc = computed(() => documents.value.find((d) => d.tab === rightTab.value) ?? null)
const finalCount = computed(() => documents.value.filter((d) => d.status === 'final').length)
const canContinue = computed(() => documents.value.length === 3 && finalCount.value === 3)

let requestSeq = 0
let docMsgSeq = 0

function rightTabLabel(tab: RightTab): string {
  switch (tab) {
    case 'decisions':
      return t('architecture.tabs.decisions')
    case 'structure':
      return t('architecture.tabs.structure')
    case 'db_diagram':
      return t('architecture.tabs.dbDiagram')
    default:
      return t('architecture.tabs.export')
  }
}

async function loadDocMessages(projectId: string, tab: RightTab) {
  const token = ++docMsgSeq
  if (tab === 'export') {
    docMessages.value = []
    return
  }
  docMessagesLoading.value = true
  try {
    const msgs = await call(ArchitectureDocumentMessagesList, projectId, tab)
    if (token !== docMsgSeq || projectId !== store.activeProject?.id) return
    docMessages.value = Array.isArray(msgs) ? msgs : []
  } catch (e) {
    if (token === docMsgSeq && projectId === store.activeProject?.id) {
      listsError.value = toApiError(e).message
    }
  } finally {
    if (token === docMsgSeq) docMessagesLoading.value = false
  }
}

async function loadCollections(projectId: string) {
  const token = ++requestSeq
  listsLoading.value = true
  listsError.value = null
  try {
    const [msgs, docs, locks] = await Promise.all([
      call(ArchitectureMessagesList, projectId, ''),
      call(ArchitectureDocumentsGet, projectId),
      call(DecisionsList, projectId, 'locked'),
    ])
    if (token !== requestSeq) return
    messages.value = Array.isArray(msgs) ? msgs : []
    documents.value = Array.isArray(docs) ? docs : []
    lockedDecisions.value = Array.isArray(locks) ? locks : []
    docMessagesLoading.value = rightTab.value !== 'export'
    await loadDocMessages(projectId, rightTab.value)
  } catch (e) {
    if (token !== requestSeq) return
    listsError.value = toApiError(e).message
  } finally {
    if (token === requestSeq) listsLoading.value = false
  }
}

function reload() {
  const projectId = store.activeProject?.id
  if (projectId) void loadCollections(projectId)
}

function selectTab(tab: RightTab) {
  if (rightTab.value === tab) return
  rightTab.value = tab
  docMessages.value = []
  const projectId = store.activeProject?.id
  if (projectId) void loadDocMessages(projectId, tab)
}

function openReset() {
  resetError.value = null
  resetOpen.value = true
}

function closeReset() {
  if (resetting.value) return
  resetOpen.value = false
  resetError.value = null
}

async function confirmReset() {
  const projectId = store.activeProject?.id
  if (!projectId || resetting.value) return
  resetting.value = true
  resetError.value = null
  try {
    await call(ArchitectureReset, projectId)
    resetOpen.value = false
    rightTab.value = 'decisions'
    await loadCollections(projectId)
  } catch (e) {
    resetError.value = toApiError(e).message
  } finally {
    resetting.value = false
  }
}

function continueToDesignSystem() {
  if (!canContinue.value) return
  void router.push({ name: 'design-system' })
}

watch(
  () => store.activeProject?.id ?? null,
  (projectId) => {
    requestSeq++
    docMsgSeq++
    messages.value = []
    documents.value = []
    docMessages.value = []
    lockedDecisions.value = []
    listsLoading.value = false
    docMessagesLoading.value = false
    listsError.value = null
    rightTab.value = 'decisions'
    resetOpen.value = false
    resetError.value = null
    resetting.value = false
    void ai.loadForProject(projectId, true)
    if (projectId) void loadCollections(projectId)
  },
  { immediate: true },
)
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.architecture.title')" :description="t('pages.architecture.description')" />

    <div v-if="pageLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('architecture.loading') }}
    </div>

    <div v-else-if="store.error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
      <p class="text-[13px] font-medium text-mf-danger">{{ t('architecture.loadError') }}</p>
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
      icon="bx-chat"
      :title="t('architecture.noProjectTitle')"
      :description="t('architecture.noProjectBody')"
    />

    <div
      v-else
      class="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,7fr)_minmax(340px,3fr)]"
    >
      <ChatPanel
        :key="'chat-' + project.id"
        :project-id="project.id"
        :messages="messages"
        :loading="listsLoading"
        :error="listsError"
        @changed="reload"
        @retry="reload"
      />

      <aside class="flex min-w-0 flex-col rounded-lg border border-mf-border bg-mf-surface">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-mf-border p-2">
          <div
            role="tablist"
            :aria-label="t('architecture.rightPanelLabel')"
            class="flex flex-wrap gap-1"
          >
            <button
              v-for="tab in RIGHT_TABS"
              :id="'arch-tab-' + tab"
              :key="tab"
              type="button"
              role="tab"
              :data-right-tab="tab"
              :aria-selected="rightTab === tab"
              :aria-controls="'arch-panel-' + tab"
              class="rounded-md px-2.5 py-1.5 text-[12px] font-medium transition-colors"
              :class="
                rightTab === tab
                  ? 'bg-mf-primary/15 text-mf-primary'
                  : 'text-mf-muted hover:bg-mf-app hover:text-mf-text'
              "
              @click="selectTab(tab)"
            >
              {{ rightTabLabel(tab) }}
            </button>
          </div>
          <button
            type="button"
            data-action="reset-architecture"
            :disabled="resetting"
            class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2.5 py-1.5 text-[12px] font-medium text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text disabled:cursor-not-allowed disabled:opacity-60"
            @click="openReset"
          >
            <i class="bx bx-reset" aria-hidden="true"></i>
            {{ t('architecture.reset.button') }}
          </button>
        </div>

        <div
          :id="'arch-panel-' + rightTab"
          role="tabpanel"
          :aria-labelledby="'arch-tab-' + rightTab"
          class="min-h-0 flex-1 p-4"
        >
          <ArchitectureDocumentPanel
            v-if="rightTab !== 'export' && activeDoc"
            :key="project.id + '-' + activeDoc.tab"
            :project-id="project.id"
            :doc="activeDoc"
            :messages="docMessages"
            :locked-decisions="lockedDecisions"
            :loading="listsLoading || docMessagesLoading"
            :error="listsError"
            @changed="reload"
            @retry="reload"
          />
          <ExportPanel v-else-if="rightTab === 'export'" :key="'exp-' + project.id" :project-id="project.id" />
        </div>

        <div class="flex flex-col gap-2 border-t border-mf-border p-3">
          <p class="text-[11px] text-mf-muted">{{ t('architecture.continue.hint') }}</p>
          <button
            type="button"
            data-action="continue-design-system"
            :disabled="!canContinue"
            class="inline-flex items-center justify-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
            @click="continueToDesignSystem"
          >
            <i class="bx bx-right-arrow-alt" aria-hidden="true"></i>
            {{ t('architecture.continue.button') }}
            <span class="rounded-full bg-black/20 px-1.5 text-[11px]">
              {{ t('architecture.continue.progress', { done: finalCount, total: 3 }) }}
            </span>
          </button>
        </div>
      </aside>
    </div>

    <ModalDialog
      v-if="resetOpen"
      :title="t('architecture.reset.title')"
      @close="closeReset"
    >
      <p class="text-[13px] text-mf-text">{{ t('architecture.reset.body') }}</p>
      <p
        v-if="resetError"
        role="alert"
        class="mt-3 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ resetError }}
      </p>
      <template #footer>
        <button
          type="button"
          data-action="cancel-reset"
          :disabled="resetting"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
          @click="closeReset"
        >
          {{ t('architecture.reset.cancel') }}
        </button>
        <button
          type="button"
          data-action="confirm-reset"
          :disabled="resetting"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
          @click="confirmReset"
        >
          {{ resetting ? t('architecture.reset.working') : t('architecture.reset.confirm') }}
        </button>
      </template>
    </ModalDialog>
  </section>
</template>
