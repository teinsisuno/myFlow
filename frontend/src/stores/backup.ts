import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  BackupCreate,
  BackupDelete,
  BackupPickFile,
  BackupRestore,
  BackupSettingsGet,
  BackupSettingsSet,
  BackupsList,
  BackupValidate,
} from '../../wailsjs/go/main/App'
import type { backup } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

export const useBackupStore = defineStore('backup', () => {
  const backups = ref<backup.Item[]>([])
  const settings = ref<backup.Settings | null>(null)
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref<string | null>(null)

  const creating = ref(false)
  const deletingFile = ref<string | null>(null)
  const actionError = ref<string | null>(null)

  const savingSettings = ref(false)
  const settingsError = ref<string | null>(null)
  const settingsSaved = ref(false)

  const validating = ref(false)
  const validation = ref<backup.Validation | null>(null)
  const validateError = ref<string | null>(null)

  const restoring = ref(false)
  const restoreError = ref<string | null>(null)
  const restoreResult = ref<backup.RestoreResult | null>(null)

  async function load(force = false): Promise<void> {
    if (loading.value || (loaded.value && !force)) return
    loading.value = true
    error.value = null
    try {
      const [list, st] = await Promise.all([call(BackupsList), call(BackupSettingsGet)])
      backups.value = Array.isArray(list) ? list : []
      settings.value = st
      loaded.value = true
    } catch (e) {
      error.value = toApiError(e).message
    } finally {
      loading.value = false
    }
  }

  async function create(): Promise<backup.Item | null> {
    if (creating.value) return null
    creating.value = true
    actionError.value = null
    try {
      const item = await call(BackupCreate)
      await refreshList()
      return item
    } catch (e) {
      actionError.value = toApiError(e).message
      return null
    } finally {
      creating.value = false
    }
  }

  async function refreshList(): Promise<void> {
    try {
      const [list, st] = await Promise.all([call(BackupsList), call(BackupSettingsGet)])
      backups.value = Array.isArray(list) ? list : []
      settings.value = st
    } catch (e) {
      actionError.value = toApiError(e).message
    }
  }

  async function remove(file: string, confirm: boolean): Promise<boolean> {
    if (deletingFile.value) return false
    deletingFile.value = file
    actionError.value = null
    try {
      await call(BackupDelete, file, confirm)
      await refreshList()
      return true
    } catch (e) {
      actionError.value = toApiError(e).message
      return false
    } finally {
      deletingFile.value = null
    }
  }

  function clearValidation(): void {
    validation.value = null
    validateError.value = null
    restoreError.value = null
    restoreResult.value = null
  }

  async function validate(path: string): Promise<boolean> {
    if (validating.value) return false
    clearValidation()
    validating.value = true
    try {
      validation.value = await call(BackupValidate, path)
      return true
    } catch (e) {
      validateError.value = toApiError(e).message
      return false
    } finally {
      validating.value = false
    }
  }

  async function pickAndValidate(): Promise<string | null> {
    clearValidation()
    try {
      const path = await call(BackupPickFile)
      if (!path) return null
      await validate(path)
      return path
    } catch (e) {
      validateError.value = toApiError(e).message
      return null
    }
  }

  async function restore(path: string, confirm: string): Promise<boolean> {
    if (restoring.value) return false
    restoring.value = true
    restoreError.value = null
    restoreResult.value = null
    try {
      restoreResult.value = await call(BackupRestore, path, confirm)
      return true
    } catch (e) {
      restoreError.value = toApiError(e).message
      return false
    } finally {
      restoring.value = false
    }
  }

  async function saveSettings(input: backup.SettingsInput): Promise<boolean> {
    if (savingSettings.value) return false
    savingSettings.value = true
    settingsError.value = null
    settingsSaved.value = false
    try {
      settings.value = await call(BackupSettingsSet, input)
      settingsSaved.value = true
      return true
    } catch (e) {
      settingsError.value = toApiError(e).message
      return false
    } finally {
      savingSettings.value = false
    }
  }

  function reset(): void {
    backups.value = []
    settings.value = null
    loading.value = false
    loaded.value = false
    error.value = null
    creating.value = false
    deletingFile.value = null
    actionError.value = null
    savingSettings.value = false
    settingsError.value = null
    settingsSaved.value = false
    validating.value = false
    validation.value = null
    validateError.value = null
    restoring.value = false
    restoreError.value = null
    restoreResult.value = null
  }

  return {
    backups, settings, loading, loaded, error,
    creating, deletingFile, actionError,
    savingSettings, settingsError, settingsSaved,
    validating, validation, validateError,
    restoring, restoreError, restoreResult,
    load, create, refreshList, remove, clearValidation, validate, pickAndValidate, restore, saveSettings, reset,
  }
})
