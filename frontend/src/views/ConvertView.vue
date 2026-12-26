<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { convert } from '../../wailsjs/go/models'
import { toApiError } from '../lib/api'
import { t } from '../i18n'
import { useConvertStore } from '../stores/convert'
import { useProjectStore } from '../stores/project'
import PageHeader from '../components/common/PageHeader.vue'
import ConvertWizard from '../components/convert/ConvertWizard.vue'
import ConvertProgress from '../components/convert/ConvertProgress.vue'
import ConvertResult from '../components/convert/ConvertResult.vue'

const store = useConvertStore()
const projectStore = useProjectStore()

const manualWizard = ref(false)
const wizardError = ref<string | null>(null)
const fieldErrors = ref<Record<string, string>>({})
let pollTimer: ReturnType<typeof setInterval> | null = null

const showWizard = computed(() => manualWizard.value || store.current === null)
const showResult = computed(
  () =>
    store.current !== null &&
    store.current.status !== 'preparing' &&
    store.current.status !== 'analyzing',
)
const projectName = computed(() => {
  const id = store.projectId
  if (!id) return ''
  return projectStore.projects.find((p) => p.id === id)?.name ?? ''
})

function stopPolling(): void {
  if (pollTimer !== null) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

function startPolling(): void {
  stopPolling()
  pollTimer = setInterval(() => {
    void store.fetchQuiet()
  }, 1000)
}

watch(
  () => projectStore.activeProjectId,
  (id) => {
    manualWizard.value = false
    wizardError.value = null
    fieldErrors.value = {}
    void store.load(id)
  },
  { immediate: true },
)

watch(
  () => store.running,
  (running) => {
    if (running) startPolling()
    else stopPolling()
  },
  { immediate: true },
)

onMounted(() => {
  store.subscribe()
})

onBeforeUnmount(() => {
  stopPolling()
  store.unsubscribe()
})

async function onSubmit(input: convert.StartInput): Promise<void> {
  wizardError.value = null
  fieldErrors.value = {}
  try {
    const res = await store.start(input)
    manualWizard.value = false
    await projectStore.reload()
    await projectStore.setActiveProject(res.project.id)
    store.current = res.conversion
  } catch (e) {
    const ae = toApiError(e)
    const field = typeof ae.details?.field === 'string' ? ae.details.field : ''
    if (field) {
      fieldErrors.value = { ...fieldErrors.value, [field]: ae.message }
    }
    wizardError.value = ae.message
  }
}

function openWizard(): void {
  wizardError.value = null
  fieldErrors.value = {}
  manualWizard.value = true
}

function closeWizard(): void {
  manualWizard.value = false
  wizardError.value = null
  fieldErrors.value = {}
}

async function onCancel(): Promise<void> {
  await store.cancel()
}

async function onRetry(step: string): Promise<void> {
  await store.retryStep(step)
}

async function onStartAnalysis(): Promise<void> {
  await store.startAnalysis()
}

async function onTogglePointers(module: string): Promise<void> {
  await store.loadPointers(module)
}
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.convert.title')" :description="t('pages.convert.description')" />

    <div
      v-if="store.error"
      class="max-w-2xl rounded-lg border border-mf-danger/40 bg-mf-surface p-4"
    >
      <p class="text-[13px] font-medium text-mf-danger">{{ t('convert.error.load') }}</p>
      <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ store.error }}</p>
      <button
        type="button"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="void store.load(projectStore.activeProjectId)"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <div
      v-else-if="store.loading && !store.current"
      role="status"
      class="flex items-center gap-2 text-[13px] text-mf-muted"
    >
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('convert.working') }}
    </div>

    <template v-else>
      <ConvertWizard
        v-if="showWizard"
        :submitting="store.starting"
        :error="wizardError"
        :field-errors="fieldErrors"
        @submit="onSubmit"
        @cancel="closeWizard"
      />

      <div v-else-if="store.current" class="flex max-w-3xl flex-col gap-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 class="text-[16px] font-semibold text-mf-text">{{ projectName || store.current.projectId }}</h2>
            <p class="text-[12px] text-mf-muted">{{ t('convert.subtitle') }}</p>
          </div>
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
            @click="openWizard"
          >
            <i class="bx bx-import" aria-hidden="true"></i>
            {{ t('convert.another') }}
          </button>
        </div>

        <ConvertProgress
          :conversion="store.current"
          :busy-action="store.busyAction"
          :action-error="store.actionError"
          @cancel="onCancel"
          @retry="onRetry"
          @start-analysis="onStartAnalysis"
        />

        <ConvertResult
          v-if="showResult"
          :conversion="store.current"
          :pointers="store.pointers"
          :pointers-loading="store.pointersLoading"
          :busy-action="store.busyAction"
          @rerun="onStartAnalysis"
          @toggle="onTogglePointers"
        />
      </div>
    </template>
  </section>
</template>
