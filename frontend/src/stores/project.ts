import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  GetSetting,
  ProjectArchive,
  ProjectCreate,
  ProjectDelete,
  ProjectDuplicate,
  ProjectPurge,
  ProjectRestore,
  ProjectUpdate,
  ProjectsList,
  ProjectsTemplates,
  SetSetting,
} from '../../wailsjs/go/main/App'
import type { projects } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

/** Key `app_settings` untuk proyek aktif terakhir (PRD sesi_05). */
export const LAST_PROJECT_SETTING_KEY = 'ui.last_project_id'

export const useProjectStore = defineStore('project', () => {
  const projects = ref<projects.Project[]>([])
  const templates = ref<projects.Template[]>([])
  const activeProjectId = ref<string | null>(null)
  const loaded = ref(false)
  const loading = ref(false)
  const error = ref<string | null>(null)
  const templatesLoaded = ref(false)
  const templatesLoading = ref(false)
  const templatesError = ref<string | null>(null)

  const activeProjects = computed(() => projects.value.filter((p) => p.status === 'active'))
  const archivedProjects = computed(() => projects.value.filter((p) => p.status === 'archived'))
  const activeProject = computed(
    () => activeProjects.value.find((p) => p.id === activeProjectId.value) ?? null,
  )

  function applyList(list: projects.Project[], preferredId?: string | null) {
    const items = Array.isArray(list) ? list : []
    projects.value = items
    const activeList = items.filter((p) => p.status === 'active')
    if (preferredId && activeList.some((p) => p.id === preferredId)) {
      activeProjectId.value = preferredId
      return
    }
    activeProjectId.value = activeList.length > 0 ? activeList[0].id : null
  }

  async function persistActive(id: string | null): Promise<void> {
    try {
      await call(SetSetting, LAST_PROJECT_SETTING_KEY, id ?? '')
    } catch {
      // Preferensi proyek terakhir bersifat best-effort; tidak memblokir alur proyek.
    }
  }

  async function reload(): Promise<void> {
    const list = await call(ProjectsList, '')
    applyList(Array.isArray(list) ? list : [], activeProjectId.value)
    loaded.value = true
  }

  /** Memuat daftar proyek + memulihkan proyek aktif terakhir. */
  async function loadProjects(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const list = await call(ProjectsList, '')
      let saved = ''
      try {
        saved = await call(GetSetting, LAST_PROJECT_SETTING_KEY)
      } catch {
        saved = ''
      }
      applyList(Array.isArray(list) ? list : [], saved)
      loaded.value = true
      if (activeProjectId.value && activeProjectId.value !== saved) {
        await persistActive(activeProjectId.value)
      }
    } catch (e) {
      error.value = toApiError(e).message
    } finally {
      loading.value = false
    }
  }

  async function setActiveProject(id: string | null): Promise<void> {
    if (id !== null && !activeProjects.value.some((p) => p.id === id)) return
    activeProjectId.value = id
    await persistActive(id)
  }

  async function create(input: projects.ProjectInput): Promise<projects.ProjectDetail> {
    const detail = await call(ProjectCreate, input)
    await reload()
    activeProjectId.value = detail.project.id
    await persistActive(detail.project.id)
    return detail
  }

  async function update(id: string, input: projects.ProjectUpdateInput): Promise<projects.Project> {
    const updated = await call(ProjectUpdate, id, input)
    await reload()
    return updated
  }

  async function archive(id: string): Promise<void> {
    await call(ProjectArchive, id)
    const before = activeProjectId.value
    await reload()
    if (activeProjectId.value !== before) {
      await persistActive(activeProjectId.value)
    }
  }

  async function restore(id: string): Promise<void> {
    await call(ProjectRestore, id)
    await reload()
    activeProjectId.value = id
    await persistActive(id)
  }

  async function duplicate(id: string): Promise<projects.Project> {
    const copy = await call(ProjectDuplicate, id)
    await reload()
    activeProjectId.value = copy.id
    await persistActive(copy.id)
    return copy
  }

  async function softDelete(id: string): Promise<void> {
    await call(ProjectDelete, id)
    const before = activeProjectId.value
    await reload()
    if (activeProjectId.value !== before) {
      await persistActive(activeProjectId.value)
    }
  }

  async function purge(id: string, confirmName: string): Promise<void> {
    await call(ProjectPurge, id, confirmName)
    const before = activeProjectId.value
    await reload()
    if (activeProjectId.value !== before) {
      await persistActive(activeProjectId.value)
    }
  }

  async function loadTemplates(force = false): Promise<void> {
    if (templatesLoaded.value && !force) return
    templatesLoading.value = true
    templatesError.value = null
    try {
      templates.value = await call(ProjectsTemplates)
      templatesLoaded.value = true
    } catch (e) {
      templatesError.value = toApiError(e).message
    } finally {
      templatesLoading.value = false
    }
  }

  /** Membersihkan state saat logout. */
  function reset() {
    projects.value = []
    templates.value = []
    activeProjectId.value = null
    loaded.value = false
    loading.value = false
    error.value = null
    templatesLoaded.value = false
    templatesLoading.value = false
    templatesError.value = null
  }

  return {
    projects,
    templates,
    activeProjectId,
    loaded,
    loading,
    error,
    templatesLoaded,
    templatesLoading,
    templatesError,
    activeProjects,
    archivedProjects,
    activeProject,
    reload,
    loadProjects,
    setActiveProject,
    create,
    update,
    archive,
    restore,
    duplicate,
    softDelete,
    purge,
    loadTemplates,
    reset,
  }
})
