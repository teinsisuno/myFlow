import { defineStore } from 'pinia'
import { ref } from 'vue'
import { ExportProject, ImportProject, ImportProjectPreview } from '../../wailsjs/go/main/App'
import type { exportx } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

/** ID section export (selaras `internal/exportx`). */
export const EXPORT_SECTIONS = [
  'entire',
  'requirements',
  'architecture',
  'design',
  'uiux',
  'backend',
  'ai_context',
  'knowledge',
] as const

/** Format export yang didukung. */
export const EXPORT_FORMATS = ['json', 'markdown', 'html', 'zip', 'sql', 'openapi', 'git'] as const

export type ExportFormat = (typeof EXPORT_FORMATS)[number]

export const useImportExportStore = defineStore('exportImport', () => {
  const selectedSections = ref<string[]>(['entire'])
  const format = ref<ExportFormat>('json')

  const exporting = ref(false)
  const exportError = ref<string | null>(null)
  const lastExportPath = ref<string | null>(null)
  const exportCanceled = ref(false)

  const preview = ref<exportx.ImportPreview | null>(null)
  const previewLoading = ref(false)
  const previewError = ref<string | null>(null)
  const importing = ref(false)
  const importError = ref<string | null>(null)
  const importResult = ref<exportx.ImportResult | null>(null)

  /** Checkbox bagian: `entire` eksklusif terhadap bagian lain. */
  function toggleSection(section: string): void {
    if (section === 'entire') {
      selectedSections.value = selectedSections.value.includes('entire') ? [] : ['entire']
      return
    }
    const current = selectedSections.value.filter((s) => s !== 'entire')
    if (current.includes(section)) {
      selectedSections.value = current.filter((s) => s !== section)
    } else {
      selectedSections.value = [...current, section]
    }
  }

  function isSectionSelected(section: string): boolean {
    return selectedSections.value.includes(section)
  }

  async function runExport(projectID: string): Promise<boolean> {
    if (exporting.value) return false
    exportError.value = null
    lastExportPath.value = null
    exportCanceled.value = false
    const sections = selectedSections.value.includes('entire')
      ? ['entire']
      : [...selectedSections.value]
    if (sections.length === 0) {
      exportError.value = 'NO_SECTIONS'
      return false
    }
    exporting.value = true
    try {
      const path = await call(ExportProject, projectID, sections, format.value)
      if (!path) {
        exportCanceled.value = true
        return false
      }
      lastExportPath.value = path
      return true
    } catch (e) {
      exportError.value = toApiError(e).message
      return false
    } finally {
      exporting.value = false
    }
  }

  function clearImport(): void {
    preview.value = null
    previewError.value = null
    importError.value = null
    importResult.value = null
  }

  async function pickPreview(): Promise<boolean> {
    if (previewLoading.value) return false
    clearImport()
    previewLoading.value = true
    try {
      const p = await call(ImportProjectPreview, '')
      if (!p || !p.sourcePath) {
        return false
      }
      preview.value = p
      return true
    } catch (e) {
      previewError.value = toApiError(e).message
      return false
    } finally {
      previewLoading.value = false
    }
  }

  async function confirmImport(): Promise<boolean> {
    if (importing.value || !preview.value) return false
    importing.value = true
    importError.value = null
    importResult.value = null
    try {
      importResult.value = await call(ImportProject, preview.value.sourcePath)
      return true
    } catch (e) {
      importError.value = toApiError(e).message
      return false
    } finally {
      importing.value = false
    }
  }

  function reset(): void {
    selectedSections.value = ['entire']
    format.value = 'json'
    exporting.value = false
    exportError.value = null
    lastExportPath.value = null
    exportCanceled.value = false
    previewLoading.value = false
    importing.value = false
    clearImport()
  }

  return {
    selectedSections, format,
    exporting, exportError, lastExportPath, exportCanceled,
    preview, previewLoading, previewError, importing, importError, importResult,
    toggleSection, isSectionSelected, runExport, clearImport, pickPreview, confirmImport, reset,
  }
})
