<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { t } from '../../i18n'
import { useProjectStore } from '../../stores/project'
import {
  EXPORT_FORMATS,
  EXPORT_SECTIONS,
  useImportExportStore,
  type ExportFormat,
} from '../../stores/exportImport'
import ModalDialog from '../common/ModalDialog.vue'

const store = useImportExportStore()
const projectStore = useProjectStore()

const confirmOpen = ref(false)
const resultOpen = ref(false)

const activeProject = computed(() => projectStore.activeProject)

const SECTION_LABEL_KEYS: Record<string, string> = {
  entire: 'settings.io.sectionEntire',
  requirements: 'settings.io.sectionRequirements',
  architecture: 'settings.io.sectionArchitecture',
  design: 'settings.io.sectionDesign',
  uiux: 'settings.io.sectionUiux',
  backend: 'settings.io.sectionBackend',
  ai_context: 'settings.io.sectionAiContext',
  knowledge: 'settings.io.sectionKnowledge',
}

const FORMAT_LABEL_KEYS: Record<string, string> = {
  json: 'settings.io.formatJson',
  markdown: 'settings.io.formatMarkdown',
  html: 'settings.io.formatHtml',
  zip: 'settings.io.formatZip',
  sql: 'settings.io.formatSql',
  openapi: 'settings.io.formatOpenapi',
  git: 'settings.io.formatGit',
}

onMounted(() => {
  if (!projectStore.loaded && !projectStore.loading) {
    void projectStore.loadProjects()
  }
})

const exportErrorText = computed(() => {
  if (!store.exportError) return null
  if (store.exportError === 'NO_SECTIONS') return t('settings.io.exportNoSections')
  return `${t('settings.io.exportError')} ${store.exportError}`
})

function formatDate(iso: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString()
}

async function runExport() {
  if (!activeProject.value) return
  await store.runExport(activeProject.value.id)
}

async function pickImport() {
  resultOpen.value = false
  await store.pickPreview()
}

function openImportConfirm() {
  if (!store.preview?.importable) return
  confirmOpen.value = true
}

async function submitImport() {
  const ok = await store.confirmImport()
  if (ok) {
    confirmOpen.value = false
    resultOpen.value = true
    try {
      await projectStore.loadProjects()
    } catch {
      // daftar proyek dimuat ulang best-effort; hasil import tetap ditampilkan
    }
  }
}

function closeResult() {
  resultOpen.value = false
  store.clearImport()
}

function onFormatChange(e: Event) {
  store.format = (e.target as HTMLSelectElement).value as ExportFormat
}
</script>

<template>
  <div role="tabpanel" :aria-label="t('settings.tabs.io')" class="flex max-w-5xl flex-col gap-5">
    <div>
      <h3 class="text-[15px] font-semibold text-mf-text">{{ t('settings.io.title') }}</h3>
      <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.io.description') }}</p>
    </div>

    <!-- Export -->
    <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
      <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.io.exportTitle') }}</h4>
      <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.io.exportDesc') }}</p>

      <div
        v-if="!projectStore.loaded && projectStore.loading"
        role="status"
        class="mt-4 flex items-center gap-2 text-[13px] text-mf-muted"
      >
        <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
        {{ t('common.loading') }}
      </div>

      <div v-else-if="!activeProject" class="mt-4 rounded-md border border-dashed border-mf-border px-4 py-6 text-center" data-io-no-project>
        <p class="text-[13px] font-medium text-mf-text">{{ t('settings.io.noProjectTitle') }}</p>
        <p class="mt-1 text-[12px] text-mf-muted">{{ t('settings.io.noProjectDesc') }}</p>
      </div>

      <div v-else class="mt-4 flex flex-col gap-4">
        <p class="text-[12.5px] text-mf-muted">
          {{ t('settings.io.projectLabel') }}: <span class="font-medium text-mf-text" data-export-project-name>{{ activeProject.name }}</span>
        </p>
        <fieldset>
          <legend class="text-[12px] font-medium text-mf-muted">{{ t('settings.io.sectionsLabel') }}</legend>
          <div class="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
            <label
              v-for="sec in EXPORT_SECTIONS"
              :key="sec"
              class="flex cursor-pointer items-center gap-2 rounded-md border border-mf-border bg-mf-app/40 px-2.5 py-1.5 text-[13px] text-mf-text"
            >
              <input
                type="checkbox"
                :data-export-section="sec"
                class="h-4 w-4 accent-[var(--mf-primary)]"
                :checked="store.isSectionSelected(sec)"
                @change="store.toggleSection(sec)"
              />
              {{ t(SECTION_LABEL_KEYS[sec]) }}
            </label>
          </div>
        </fieldset>
        <div class="flex flex-wrap items-end gap-3">
          <label class="flex flex-col gap-1 text-[13px] text-mf-text">
            <span class="text-[12px] font-medium text-mf-muted">{{ t('settings.io.formatLabel') }}</span>
            <select
              data-export-format
              class="w-72 rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 text-[13px] text-mf-text"
              :value="store.format"
              @change="onFormatChange"
            >
              <option v-for="f in EXPORT_FORMATS" :key="f" :value="f">{{ t(FORMAT_LABEL_KEYS[f]) }}</option>
            </select>
          </label>
          <button
            type="button"
            data-action="export-run"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-50"
            :disabled="store.exporting"
            @click="runExport"
          >
            <i class="bx bx-export" aria-hidden="true"></i>
            {{ store.exporting ? t('settings.io.exporting') : t('settings.io.exportButton') }}
          </button>
        </div>
        <p
          v-if="store.exportCanceled"
          role="status"
          data-export-canceled
          class="text-[13px] text-mf-muted"
        >
          {{ t('settings.io.exportCanceled') }}
        </p>
        <p
          v-if="store.lastExportPath"
          role="status"
          data-export-success
          class="break-all rounded-md border border-mf-success/40 bg-mf-success/10 px-3 py-2 font-mono text-[12px] text-mf-success"
        >
          {{ t('settings.io.exportSuccess', { path: store.lastExportPath }) }}
        </p>
        <p
          v-if="exportErrorText"
          role="alert"
          data-export-error
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ exportErrorText }}
        </p>
      </div>
    </section>

    <!-- Import -->
    <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
      <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.io.importTitle') }}</h4>
      <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.io.importDesc') }}</p>
      <div class="mt-3">
        <button
          type="button"
          data-action="import-pick"
          class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-50"
          :disabled="store.previewLoading || store.importing"
          @click="pickImport"
        >
          <i class="bx bx-folder-open" aria-hidden="true"></i>
          {{ store.previewLoading ? t('settings.io.previewLoading') : t('settings.io.pickImport') }}
        </button>
      </div>

      <p
        v-if="store.previewError"
        role="alert"
        data-import-preview-error
        class="mt-3 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ store.previewError }}
      </p>

      <div
        v-if="store.preview"
        data-import-preview
        class="mt-4 rounded-md border border-mf-border bg-mf-app/30 p-4"
      >
        <h5 class="text-[13.5px] font-semibold text-mf-text">{{ t('settings.io.previewTitle') }}</h5>
        <dl class="mt-2 grid grid-cols-1 gap-x-6 gap-y-2 text-[13px] sm:grid-cols-[170px_1fr]">
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.previewFile') }}</dt>
          <dd class="break-all font-mono text-[12px] text-mf-text" data-import-file>{{ store.preview.fileName }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.previewFormat') }}</dt>
          <dd class="text-mf-text">{{ store.preview.format }} · v{{ store.preview.formatVersion }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.previewAppVersion') }}</dt>
          <dd class="text-mf-text">{{ store.preview.appVersion || '—' }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.previewExportedAt') }}</dt>
          <dd class="text-mf-text">{{ formatDate(store.preview.exportedAt) }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.previewProjectName') }}</dt>
          <dd class="font-medium text-mf-text" data-import-project-name>{{ store.preview.project.name }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.previewSections') }}</dt>
          <dd class="flex flex-wrap gap-1.5">
            <span
              v-for="sec in store.preview.sections"
              :key="sec"
              class="rounded bg-mf-primary/15 px-1.5 py-0.5 text-[11px] font-medium text-mf-primary"
            >
              {{ sec }} ({{ store.preview.counts[sec] ?? 0 }})
            </span>
          </dd>
        </dl>

        <div v-if="store.preview.warnings.length > 0" data-import-warnings class="mt-3">
          <p class="text-[12px] font-medium text-mf-muted">{{ t('settings.io.warningsTitle') }}</p>
          <ul class="mt-1 list-disc pl-5 text-[12.5px] text-mf-text">
            <li v-for="(w, idx) in store.preview.warnings" :key="idx">{{ w }}</li>
          </ul>
        </div>

        <div
          v-if="store.preview.conflicts.length > 0"
          data-import-conflicts
          class="mt-3 rounded-md border border-mf-danger/40 bg-mf-danger/10 p-3"
        >
          <p class="text-[13px] font-medium text-mf-danger">{{ t('settings.io.conflictsTitle') }}</p>
          <p class="mt-0.5 text-[12px] text-mf-text">{{ t('settings.io.conflictsDesc') }}</p>
          <table class="mt-2 w-full text-left text-[12px]">
            <thead>
              <tr class="text-mf-muted">
                <th class="py-1 pr-2 font-medium">{{ t('settings.io.conflictEntity') }}</th>
                <th class="py-1 pr-2 font-medium">{{ t('settings.io.conflictValue') }}</th>
                <th class="py-1 font-medium">{{ t('settings.io.conflictReason') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(c, idx) in store.preview.conflicts" :key="idx" data-import-conflict-row>
                <td class="py-1 pr-2 font-mono text-mf-danger">{{ c.entity }}</td>
                <td class="py-1 pr-2 break-all font-mono text-mf-text">{{ c.value }}</td>
                <td class="py-1 text-mf-muted">{{ c.reason }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="mt-4 flex flex-wrap items-center gap-3">
          <button
            type="button"
            data-action="import-open"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-50"
            :disabled="!store.preview.importable || store.importing"
            @click="openImportConfirm"
          >
            <i class="bx bx-import" aria-hidden="true"></i>
            {{ store.preview.importable ? t('settings.io.importButton') : t('settings.io.importBlocked') }}
          </button>
        </div>

        <p
          v-if="store.importError"
          role="alert"
          data-import-error
          class="mt-3 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ t('settings.io.importError') }} {{ store.importError }}
        </p>
      </div>
    </section>

    <!-- Modal konfirmasi import -->
    <ModalDialog
      v-if="confirmOpen && store.preview"
      :title="t('settings.io.importConfirmTitle')"
      @close="confirmOpen = false"
    >
      <div class="flex flex-col gap-3 text-[13px] text-mf-text">
        <p>{{ t('settings.io.importConfirmBody', { name: store.preview.project.name }) }}</p>
        <p class="break-all font-mono text-[12px] text-mf-muted">{{ store.preview.sourcePath }}</p>
        <p
          v-if="store.importError"
          role="alert"
          data-import-error
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ t('settings.io.importError') }} {{ store.importError }}
        </p>
      </div>
      <template #footer>
        <button
          type="button"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
          :disabled="store.importing"
          @click="confirmOpen = false"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          data-action="import-confirm-submit"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-50"
          :disabled="store.importing"
          @click="submitImport"
        >
          {{ store.importing ? t('settings.io.importing') : t('settings.io.importConfirmButton') }}
        </button>
      </template>
    </ModalDialog>

    <!-- Modal hasil import -->
    <ModalDialog
      v-if="resultOpen && store.importResult"
      :title="t('settings.io.importSuccessTitle')"
      @close="closeResult"
    >
      <div class="flex flex-col gap-3 text-[13px] text-mf-text" data-import-result>
        <p class="text-mf-success">
          {{ t('settings.io.importSuccessDesc', { name: store.importResult.projectName }) }}
        </p>
        <dl class="grid grid-cols-1 gap-x-6 gap-y-2 sm:grid-cols-[170px_1fr]">
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.previewProjectName') }}</dt>
          <dd class="text-mf-text">{{ store.importResult.projectName }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.importResultCounts') }}</dt>
          <dd class="flex flex-wrap gap-1.5">
            <span
              v-for="(count, sec) in store.importResult.counts"
              :key="sec"
              class="rounded bg-mf-primary/15 px-1.5 py-0.5 text-[11px] font-medium text-mf-primary"
            >
              {{ sec }} ({{ count }})
            </span>
          </dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.io.importResultReindex') }}</dt>
          <dd class="text-mf-text">
            {{ store.importResult.reindexed ? t('settings.io.importReindexed') : t('settings.io.importReindexSkipped') }}
          </dd>
        </dl>
        <ul v-if="store.importResult.warnings.length > 0" class="list-disc pl-5 text-[12.5px] text-mf-muted">
          <li v-for="(w, idx) in store.importResult.warnings" :key="idx">{{ w }}</li>
        </ul>
      </div>
      <template #footer>
        <button
          type="button"
          data-action="import-result-close"
          class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90"
          @click="closeResult"
        >
          {{ t('common.close') }}
        </button>
      </template>
    </ModalDialog>
  </div>
</template>
