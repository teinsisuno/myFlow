import type { Page } from '@playwright/test'

/**
 * Data awal opsional untuk mock. Semua hitungan dashboard dihitung mock dengan
 * rumus yang sama seperti `internal/projects.DashboardSummary` (PRD §4.2).
 */
export interface MockSeedProject {
  id: string
  name: string
  description?: string
  status?: 'active' | 'archived'
  ideaComplete?: boolean
  approvedRequirements?: number
  draftRequirements?: number
  lockedDecisions?: number
  draftDecisions?: number
  tokens?: number
  components?: number
  pages?: number
  nodesWithKey?: number
  nodesMissingKey?: number
  endpoints?: number
  connectedBindings?: number
  tasksCompleted?: number
  tasksRunning?: number
  tasksWaitingApproval?: number
  gitRepos?: number
  gitCommits?: number
  openIssues?: number
  activities?: string[]
}

export interface MockSeed {
  projects?: MockSeedProject[]
  settings?: Record<string, string>
}

/**
 * Meng-inject mock `window.go.main.App` sebelum modul frontend dieksekusi.
 * Mock meniru kontrak binding Go (PRD §19: E2E memakai Vite dev server + mock
 * di boundary `window.go`, bukan WebView2).
 */
export async function installWailsMock(page: Page, seed: MockSeed = {}): Promise<void> {
  await page.addInitScript((seedArg: MockSeed) => {
    interface MockProject {
      id: string
      userId: string
      name: string
      description: string
      status: string
      templateId: string
      templateKey: string
      templateName: string
      deletedAt: string
      createdAt: string
      updatedAt: string
      folder?: Record<string, unknown>
    }

    interface MockDomain {
      ideas: Array<{ whatToBuild: string; problem: string; solution: string; expectedOutcome: string }>
      requirements: Array<{ status: string }>
      decisions: Array<{ status: string }>
      tokens: number
      components: number
      pages: number
      nodes: Array<{ nodeKey: string }>
      endpoints: number
      bindings: number
      tasks: Array<{ status: string }>
      gitRepos: number
      gitCommits: number
      openIssues: number
    }

    const w = window as unknown as { go: unknown }
    const nowIso = () => new Date().toISOString()
    const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value)) as T

    const settings: Record<string, string> = { ...(seedArg.settings ?? {}) }
    const templates = [
      { id: 'tpl-blank', templateKey: 'blank', name: 'Blank Project', description: '', kind: 'builtin', stackNote: '', createdAt: nowIso(), updatedAt: nowIso() },
      { id: 'tpl-web', templateKey: 'web-app', name: 'Web Application', description: '', kind: 'builtin', stackNote: 'Catatan awal web', createdAt: nowIso(), updatedAt: nowIso() },
      { id: 'tpl-admin', templateKey: 'admin-dashboard', name: 'Admin Dashboard', description: '', kind: 'builtin', stackNote: '', createdAt: nowIso(), updatedAt: nowIso() },
      { id: 'tpl-saas', templateKey: 'saas-app', name: 'SaaS Application', description: '', kind: 'builtin', stackNote: '', createdAt: nowIso(), updatedAt: nowIso() },
      { id: 'tpl-api', templateKey: 'rest-api', name: 'REST API', description: '', kind: 'builtin', stackNote: '', createdAt: nowIso(), updatedAt: nowIso() },
      { id: 'tpl-full', templateKey: 'fullstack-app', name: 'Full-stack Application', description: '', kind: 'builtin', stackNote: '', createdAt: nowIso(), updatedAt: nowIso() },
    ]
    const projects: MockProject[] = []
    const domain: Record<string, MockDomain> = {}
    const activities: Record<string, Array<Record<string, unknown>>> = {}
    const projectSettings: Record<string, Record<string, string>> = {}
    let seq = 0
    const nextId = (prefix: string) => `${prefix}-${++seq}`

    const emptyDomain = (): MockDomain => ({
      ideas: [],
      requirements: [],
      decisions: [],
      tokens: 0,
      components: 0,
      pages: 0,
      nodes: [],
      endpoints: 0,
      bindings: 0,
      tasks: [],
      gitRepos: 0,
      gitCommits: 0,
      openIssues: 0,
    })

    for (const sp of seedArg.projects ?? []) {
      const now = nowIso()
      projects.push({
        id: sp.id,
        userId: '',
        name: sp.name,
        description: sp.description ?? '',
        status: sp.status ?? 'active',
        templateId: 'tpl-blank',
        templateKey: 'blank',
        templateName: 'Blank Project',
        deletedAt: '',
        createdAt: now,
        updatedAt: now,
      })
      const d = emptyDomain()
      if (sp.ideaComplete) {
        d.ideas.push({ whatToBuild: 'A', problem: 'B', solution: 'C', expectedOutcome: 'D' })
      }
      for (let i = 0; i < (sp.approvedRequirements ?? 0); i++) d.requirements.push({ status: 'approved' })
      for (let i = 0; i < (sp.draftRequirements ?? 0); i++) d.requirements.push({ status: 'draft' })
      for (let i = 0; i < (sp.lockedDecisions ?? 0); i++) d.decisions.push({ status: 'locked' })
      for (let i = 0; i < (sp.draftDecisions ?? 0); i++) d.decisions.push({ status: 'draft' })
      d.tokens = sp.tokens ?? 0
      d.components = sp.components ?? 0
      d.pages = sp.pages ?? 0
      for (let i = 0; i < (sp.nodesWithKey ?? 0); i++) d.nodes.push({ nodeKey: `node-${i + 1}` })
      for (let i = 0; i < (sp.nodesMissingKey ?? 0); i++) d.nodes.push({ nodeKey: '' })
      d.endpoints = sp.endpoints ?? 0
      d.bindings = sp.connectedBindings ?? 0
      for (let i = 0; i < (sp.tasksCompleted ?? 0); i++) d.tasks.push({ status: 'completed' })
      for (let i = 0; i < (sp.tasksRunning ?? 0); i++) d.tasks.push({ status: 'running' })
      for (let i = 0; i < (sp.tasksWaitingApproval ?? 0); i++) d.tasks.push({ status: 'waiting_approval' })
      d.gitRepos = sp.gitRepos ?? 0
      d.gitCommits = sp.gitCommits ?? 0
      d.openIssues = sp.openIssues ?? 0
      domain[sp.id] = d

      const acts = sp.activities ?? ['project.create']
      activities[sp.id] = acts
        .map((action, idx) => ({
          id: nextId('act'),
          actor: 'user',
          action,
          entityType: 'project',
          entityId: sp.id,
          createdAt: new Date(Date.UTC(2026, 0, 1, 0, 0, idx)).toISOString(),
        }))
        .reverse()
    }

    const fail = (code: string, message: string, details: Record<string, unknown> = {}) => {
      throw JSON.stringify({ code, message, details })
    }

    const findProject = (id: string, includeDeleted = false): MockProject => {
      const found = projects.find((p) => p.id === id)
      if (!found || (!includeDeleted && found.deletedAt)) return fail('MF-DB-404', 'Proyek tidak ditemukan.')
      return found
    }

    const addActivity = (projectId: string, action: string) => {
      if (!activities[projectId]) activities[projectId] = []
      activities[projectId].unshift({
        id: nextId('act'),
        actor: 'user',
        action,
        entityType: 'project',
        entityId: projectId,
        createdAt: nowIso(),
      })
    }

    const summaryFor = (project: MockProject) => {
      const d = domain[project.id] ?? emptyDomain()
      const approvedRequirements = d.requirements.filter((r) => r.status === 'approved').length
      const lockedDecisions = d.decisions.filter((x) => x.status === 'locked').length
      const missingNodeKeys = d.nodes.filter((n) => n.nodeKey.trim() === '').length
      const completedTasks = d.tasks.filter((t) => t.status === 'completed').length
      const runningTasks = d.tasks.filter((t) => t.status === 'running').length
      const waitingTasks = d.tasks.filter((t) => t.status === 'waiting_approval').length
      const ideaComplete = d.ideas.some(
        (i) =>
          i.whatToBuild.trim() !== '' &&
          i.problem.trim() !== '' &&
          i.solution.trim() !== '' &&
          i.expectedOutcome.trim() !== '',
      )
      const checks = [
        { key: 'idea', weight: 10, achieved: ideaComplete },
        { key: 'requirements', weight: 10, achieved: approvedRequirements >= 1 },
        { key: 'architecture', weight: 10, achieved: lockedDecisions >= 1 },
        { key: 'designSystem', weight: 10, achieved: d.tokens >= 1 && d.components >= 1 },
        { key: 'uiux', weight: 20, achieved: d.pages >= 1 && missingNodeKeys === 0 },
        { key: 'backend', weight: 15, achieved: d.bindings >= 1 },
        { key: 'aiTasks', weight: 15, achieved: completedTasks >= 1 },
        { key: 'git', weight: 10, achieved: d.gitRepos >= 1 && d.gitCommits >= 1 },
      ]
      const overallProgress = checks.reduce((sum, c) => sum + (c.achieved ? c.weight : 0), 0)
      return {
        activeProjects: projects.filter((p) => !p.deletedAt && p.status === 'active').length,
        overallProgress,
        checklist: checks,
        architecture: { decisions: d.decisions.length, locked: lockedDecisions },
        designSystem: { tokens: d.tokens, components: d.components },
        uiux: { pages: d.pages, nodes: d.nodes.length, missingNodeKeys },
        backend: { endpoints: d.endpoints, bindings: d.bindings, connectedBindings: d.bindings },
        ai: { tasks: d.tasks.length, running: runningTasks, waitingApproval: waitingTasks, completed: completedTasks },
        git: { repositories: d.gitRepos, commits: d.gitCommits },
        recentActivities: clone(activities[project.id] ?? []).slice(0, 10),
        openIssues: d.openIssues,
      }
    }

    const api = {
      AuthStatus: async () => ({ needsSetup: false, authenticated: true, username: 'tengku' }),
      AuthLogin: async (username: string) => ({ needsSetup: false, authenticated: true, username }),
      AuthSetup: async (username: string) => ({ needsSetup: false, authenticated: true, username }),
      AuthLogout: async () => undefined,
      Health: async () => ({ status: 'ok', version: 'test', dbOk: true, schemaVersion: 13, platform: 'windows/amd64', time: nowIso() }),
      GetAppInfo: async () => ({
        name: 'MyFlow',
        version: 'test',
        platform: 'windows/amd64',
        dataDir: 'C:/mock/data',
        dbPath: 'C:/mock/data/myflow.db',
        logsDir: 'C:/mock/logs',
        schemaVersion: 13,
        dbOk: true,
      }),
      GetSetting: async (key: string) => settings[key] ?? '',
      SetSetting: async (key: string, value: string) => {
        settings[key] = value
      },
      ProjectsTemplates: async () => clone(templates),
      ProjectsList: async (status: string) => {
        let list = projects.filter((p) => !p.deletedAt)
        if (status === 'active' || status === 'archived') list = list.filter((p) => p.status === status)
        return clone(list)
      },
      ProjectGet: async (id: string) => {
        const p = findProject(id)
        return { project: clone(p), settings: clone(projectSettings[id] ?? {}) }
      },
      ProjectCreate: async (input: {
        name: string
        description: string
        templateKey: string
        folderMode: string
        folderPath: string
      }) => {
        if (!input.name || !input.name.trim()) fail('MF-VAL-400', 'Nama proyek wajib diisi.', { field: 'name' })
        const tpl = templates.find((t) => t.templateKey === (input.templateKey || 'blank')) ?? templates[0]
        const id = nextId('proj')
        const now = nowIso()
        const project: MockProject = {
          id,
          userId: '',
          name: input.name.trim(),
          description: (input.description ?? '').trim(),
          status: 'active',
          templateId: tpl.id,
          templateKey: tpl.templateKey,
          templateName: tpl.name,
          deletedAt: '',
          createdAt: now,
          updatedAt: now,
        }
        if (input.folderMode === 'create' || input.folderMode === 'connect') {
          project.folder = {
            id: nextId('folder'),
            projectId: id,
            path: input.folderPath,
            kind: input.folderMode === 'create' ? 'created' : 'connected',
            isActive: true,
            isNetwork: false,
            createdAt: now,
            updatedAt: now,
          }
        }
        projects.unshift(project)
        domain[id] = emptyDomain()
        projectSettings[id] = tpl.stackNote ? { initial_stack: tpl.stackNote } : {}
        addActivity(id, 'project.create')
        settings['ui.last_project_id'] = id
        return { project: clone(project), settings: clone(projectSettings[id]) }
      },
      ProjectUpdate: async (id: string, input: { name: string; description: string }) => {
        const p = findProject(id)
        p.name = (input.name ?? '').trim()
        p.description = (input.description ?? '').trim()
        p.updatedAt = nowIso()
        addActivity(id, 'project.update')
        return clone(p)
      },
      ProjectArchive: async (id: string) => {
        const p = findProject(id)
        p.status = 'archived'
        addActivity(id, 'project.archive')
      },
      ProjectRestore: async (id: string) => {
        const p = findProject(id, true)
        p.status = 'active'
        p.deletedAt = ''
        addActivity(id, 'project.restore')
      },
      ProjectDelete: async (id: string) => {
        const p = findProject(id)
        p.deletedAt = nowIso()
        addActivity(id, 'project.delete')
      },
      ProjectPurge: async (id: string, confirmName: string) => {
        const p = findProject(id, true)
        if ((confirmName ?? '').trim() !== p.name) {
          fail('MF-VAL-400', 'Nama konfirmasi tidak cocok dengan nama proyek.', { field: 'confirmName' })
        }
        projects.splice(projects.findIndex((x) => x.id === id), 1)
        delete domain[id]
        delete activities[id]
        delete projectSettings[id]
      },
      ProjectDuplicate: async (id: string) => {
        const src = findProject(id)
        const copy: MockProject = {
          ...clone(src),
          id: nextId('proj'),
          name: `${src.name} (Salinan)`,
          status: 'active',
          deletedAt: '',
          folder: undefined,
          createdAt: nowIso(),
          updatedAt: nowIso(),
        }
        projects.unshift(copy)
        domain[copy.id] = emptyDomain()
        projectSettings[copy.id] = clone(projectSettings[id] ?? {})
        addActivity(copy.id, 'project.duplicate')
        return clone(copy)
      },
      ProjectFolderConnect: async (projectId: string, path: string) => {
        const p = findProject(projectId)
        const now = nowIso()
        p.folder = { id: nextId('folder'), projectId, path, kind: 'connected', isActive: true, isNetwork: false, createdAt: now, updatedAt: now }
        addActivity(projectId, 'project.folder.attach')
        return clone(p.folder)
      },
      ProjectFolderCreate: async (projectId: string, path: string) => {
        const p = findProject(projectId)
        const now = nowIso()
        p.folder = { id: nextId('folder'), projectId, path, kind: 'created', isActive: true, isNetwork: false, createdAt: now, updatedAt: now }
        addActivity(projectId, 'project.folder.attach')
        return clone(p.folder)
      },
      ProjectFolderDetach: async (projectId: string) => {
        const p = findProject(projectId)
        p.folder = undefined
        addActivity(projectId, 'project.folder.detach')
      },
      ProjectFolderScan: async () => ({ files: 0, changed: 0, added: 0, removed: 0 }),
      ProjectTemplateSave: async (input: { name: string; description: string; stackNote: string }) => {
        const tpl = {
          id: nextId('tpl'),
          templateKey: `user-${seq}`,
          name: input.name,
          description: input.description ?? '',
          kind: 'user',
          stackNote: input.stackNote ?? '',
          createdAt: nowIso(),
          updatedAt: nowIso(),
        }
        templates.push(tpl)
        return clone(tpl)
      },
      ProjectTemplateDelete: async (id: string) => {
        const idx = templates.findIndex((t) => t.id === id)
        if (idx < 0) fail('MF-DB-404', 'Template tidak ditemukan.')
        if (templates[idx].kind !== 'user') fail('MF-VAL-400', 'Template bawaan tidak dapat dihapus.')
        templates.splice(idx, 1)
      },
      DashboardSummary: async (projectId: string) => summaryFor(findProject(projectId)),
    }

    w.go = { main: { App: api } }
  }, seed)
}
