<script setup lang="ts">
import { ref } from 'vue'
import { ArchitectureExport, ArchitectureExportSave } from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'

const props = defineProps<{
  projectId: string
}>()

const busy = ref<'markdown' | 'json' | null>(null)
const saveBusy = ref<'markdown' | 'json' | null>(null)
const savedPath = ref<string | null>(null)
const error = ref<string | null>(null)
const result = ref<architecture.ExportResult | null>(null)

async function runSave(format: 'markdown' | 'json') {
  if (busy.value || saveBusy.value) return
  error.value = null
  saveBusy.value = format
  try {
    const path = await call(ArchitectureExportSave, props.projectId, format)
    savedPath.value = path && path.trim() !== '' ? path : null
  } catch (e) {
    error.value = toApiError(e).message
    savedPath.value = null
  } finally {
    saveBusy.value = null
  }
}

async function runExport(format: 'markdown' | 'json') {
  if (busy.value) return
  error.value = null
  busy.value = format
  try {
    result.value = await call(ArchitectureExport, props.projectId, format)
  } catch (e) {
    error.value = toApiError(e).message
    result.value = null
  } finally {
    busy.value = null
  }
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <div>
      <h3 class="text-[15px] font-semibold text-mf-text">{{ t('architecture.export.title') }}</h3>
      <p class="mt-1 text-[13px] text-mf-muted">{{ t('architecture.export.description') }}</p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        data-export="markdown"
        :disabled="busy !== null"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
        @click="runExport('markdown')"
      >
        <i class="bx bx-file" aria-hidden="true"></i>
        {{ t('architecture.export.markdown') }}
      </button>
      <button
        type="button"
        data-export="json"
        :disabled="busy !== null"
        class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
        @click="runExport('json')"
      >
        <i class="bx bx-code-alt" aria-hidden="true"></i>
        {{ t('architecture.export.json') }}
      </button>
      <button
        type="button"
        data-export-save="markdown"
        :disabled="busy !== null || saveBusy !== null"
        class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
        @click="runSave('markdown')"
      >
        <i class="bx bx-save" aria-hidden="true"></i>
        {{ t('architecture.export.saveMarkdown') }}
      </button>
      <button
        type="button"
        data-export-save="json"
        :disabled="busy !== null || saveBusy !== null"
        class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
        @click="runSave('json')"
      >
        <i class="bx bx-save" aria-hidden="true"></i>
        {{ t('architecture.export.saveJson') }}
      </button>
      <span v-if="busy" role="status" class="inline-flex items-center gap-1.5 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
        {{ t('architecture.export.generating') }}
      </span>
    </div>

    <p
      v-if="error"
      role="alert"
      class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ error }}
    </p>
    <p v-if="savedPath" data-export-saved class="break-all text-[12px] text-mf-muted">
      {{ t('architecture.export.savedAt', { path: savedPath }) }}
    </p>

    <div v-if="result" class="flex flex-col gap-2">
      <p class="text-[11px] text-mf-muted">
        {{ t('architecture.export.filename') }}:
        <span data-export-filename class="font-mono text-[12px] text-mf-text">{{ result.filename }}</span>
      </p>
      <label for="export-output" class="text-[11px] font-medium text-mf-muted">
        {{ t('architecture.export.outputLabel') }}
      </label>
      <pre
        id="export-output"
        data-export-output
        class="max-h-80 overflow-auto rounded-md border border-mf-border bg-mf-app p-3 font-mono text-[12px] text-mf-text"
      >{{ result.content }}</pre>
    </div>
  </div>
</template>
