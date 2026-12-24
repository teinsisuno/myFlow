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
 *
 * State mock dipersist ke `sessionStorage` agar `page.reload()` tetap
 * menemukan data yang tersimpan (auth, proyek, The Idea, requirements, dll.).
 * Setiap konteks/tes Playwright baru mulai dengan sessionStorage kosong.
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

    interface MockIdea {
      id: string
      projectId: string
      whatToBuild: string
      problem: string
      solution: string
      expectedOutcome: string
      description: string
      targetUsers: string
      businessObjectives: string
      scope: string
      outOfScope: string
      constraints: string
      assumptions: string
      risks: string
      functionalRequirements: string
      nonFunctionalRequirements: string
      status: string
      createdAt: string
      updatedAt: string
    }

    interface MockRequirement {
      id: string
      projectId: string
      title: string
      description: string
      kind: string
      status: string
      source: string
      version: number
      createdAt: string
      updatedAt: string
    }

    interface MockUserStory {
      id: string
      projectId: string
      requirementId: string
      title: string
      asA: string
      iWant: string
      soThat: string
      priority: string
      status: string
      source: string
      version: number
      createdAt: string
      updatedAt: string
    }

    interface MockAcceptanceCriterion {
      id: string
      projectId: string
      requirementId: string
      storyId: string
      given: string
      when: string
      then: string
      status: string
      source: string
      version: number
      createdAt: string
      updatedAt: string
    }

    interface MockArchMessage {
      id: string
      projectId: string
      sessionId: string
      role: string
      content: string
      meta: Record<string, unknown>
      createdAt: string
    }

    interface MockDecision {
      id: string
      projectId: string
      decisionCode: string
      title: string
      description: string
      rationale: string
      alternatives: string[]
      status: string
      version: number
      createdAt: string
      updatedAt: string
      approvedAt: string
      lockedAt: string
    }

    interface MockModule {
      id: string
      projectId: string
      name: string
      description: string
      responsibility: string
      dependsOn: string[]
      createdAt: string
      updatedAt: string
    }

    interface MockDiagram {
      id: string
      projectId: string
      title: string
      kind: string
      source: string
      createdAt: string
      updatedAt: string
    }

    interface MockDomain {
      idea: MockIdea | null
      requirements: MockRequirement[]
      stories: MockUserStory[]
      criteria: MockAcceptanceCriterion[]
      messages: MockArchMessage[]
      decisions: MockDecision[]
      modules: MockModule[]
      diagrams: MockDiagram[]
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

    interface PersistedState {
      projects: MockProject[]
      domain: Record<string, MockDomain>
      activities: Record<string, Array<Record<string, unknown>>>
      projectSettings: Record<string, Record<string, string>>
      settings: Record<string, string>
      seq: number
    }

    const STORAGE_KEY = 'myflow-e2e-mock-state'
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
    let projects: MockProject[] = []
    let domain: Record<string, MockDomain> = {}
    let activities: Record<string, Array<Record<string, unknown>>> = {}
    let projectSettings: Record<string, Record<string, string>> = {}
    let seq = 0
    const nextId = (prefix: string) => `${prefix}-${++seq}`

    const emptyDomain = (): MockDomain => ({
      idea: null,
      requirements: [],
      stories: [],
      criteria: [],
      messages: [],
      decisions: [],
      modules: [],
      diagrams: [],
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

    const persist = () => {
      try {
        const state: PersistedState = {
          projects,
          domain,
          activities,
          projectSettings,
          settings,
          seq,
        }
        sessionStorage.setItem(STORAGE_KEY, JSON.stringify(state))
      } catch {
        // Persistensi mock best-effort; kegagalan storage tidak memblokir UI.
      }
    }

    let restored = false
    try {
      const raw = sessionStorage.getItem(STORAGE_KEY)
      if (raw) {
        const state = JSON.parse(raw) as PersistedState
        projects = state.projects ?? []
        domain = state.domain ?? {}
        activities = state.activities ?? {}
        projectSettings = state.projectSettings ?? {}
        Object.assign(settings, state.settings ?? {})
        seq = state.seq ?? 0
        restored = true
      }
    } catch {
      restored = false
    }

    const makeRequirement = (
      projectId: string,
      status: string,
      idx: number,
      now: string,
    ): MockRequirement => ({
      id: nextId('req'),
      projectId,
      title: `Requirement ${status} ${idx + 1}`,
      description: '',
      kind: 'functional',
      status,
      source: 'user',
      version: 1,
      createdAt: now,
      updatedAt: now,
    })

    const makeSeedDecision = (projectId: string, status: string, idx: number, now: string): MockDecision => ({
      id: nextId('dec'),
      projectId,
      decisionCode: `ADR-${String(idx + 1).padStart(3, '0')}`,
      title: `Keputusan ${status} ${idx + 1}`,
      description: '',
      rationale: '',
      alternatives: [],
      status,
      version: 1,
      createdAt: now,
      updatedAt: now,
      approvedAt: '',
      lockedAt: '',
    })

    if (!restored) {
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
          d.idea = {
            id: nextId('idea'),
            projectId: sp.id,
            whatToBuild: 'A',
            problem: 'B',
            solution: 'C',
            expectedOutcome: 'D',
            description: '',
            targetUsers: '',
            businessObjectives: '',
            scope: '',
            outOfScope: '',
            constraints: '',
            assumptions: '',
            risks: '',
            functionalRequirements: '',
            nonFunctionalRequirements: '',
            status: 'complete',
            createdAt: now,
            updatedAt: now,
          }
        }
        for (let i = 0; i < (sp.approvedRequirements ?? 0); i++) {
          d.requirements.push(makeRequirement(sp.id, 'approved', i, now))
        }
        for (let i = 0; i < (sp.draftRequirements ?? 0); i++) {
          d.requirements.push(makeRequirement(sp.id, 'draft', i, now))
        }
        let decisionIdx = 0
        for (let i = 0; i < (sp.lockedDecisions ?? 0); i++) {
          d.decisions.push(makeSeedDecision(sp.id, 'locked', decisionIdx++, now))
        }
        for (let i = 0; i < (sp.draftDecisions ?? 0); i++) {
          d.decisions.push(makeSeedDecision(sp.id, 'draft', decisionIdx++, now))
        }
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
    }

    const fail = (code: string, message: string, details: Record<string, unknown> = {}) => {
      throw JSON.stringify({ code, message, details })
    }

    const findProject = (id: string, includeDeleted = false): MockProject => {
      const found = projects.find((p) => p.id === id)
      if (!found || (!includeDeleted && found.deletedAt)) return fail('MF-DB-404', 'Proyek tidak ditemukan.')
      return found
    }

    const domainFor = (project: MockProject): MockDomain => {
      if (!domain[project.id]) domain[project.id] = emptyDomain()
      const d = domain[project.id]
      d.messages ??= []
      d.decisions ??= []
      d.modules ??= []
      d.diagrams ??= []
      return d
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

    const ideaIsComplete = (idea: MockIdea | null): boolean =>
      idea !== null &&
      idea.whatToBuild.trim() !== '' &&
      idea.problem.trim() !== '' &&
      idea.solution.trim() !== '' &&
      idea.expectedOutcome.trim() !== ''

    const summaryFor = (project: MockProject) => {
      const d = domain[project.id] ?? emptyDomain()
      const approvedRequirements = d.requirements.filter((r) => r.status === 'approved').length
      const lockedDecisions = d.decisions.filter((x) => x.status === 'locked').length
      const missingNodeKeys = d.nodes.filter((n) => n.nodeKey.trim() === '').length
      const completedTasks = d.tasks.filter((t) => t.status === 'completed').length
      const runningTasks = d.tasks.filter((t) => t.status === 'running').length
      const waitingTasks = d.tasks.filter((t) => t.status === 'waiting_approval').length
      const ideaComplete = ideaIsComplete(d.idea)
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

    // --- Aturan status mirip internal/idea ---
    const WORKFLOW_STATUSES = ['draft', 'approved', 'rejected', 'superseded']
    const WORKFLOW_TARGETS: Record<string, string> = {
      approve: 'approved',
      reject: 'rejected',
      supersede: 'superseded',
      restoreDraft: 'draft',
    }
    const REQUIREMENT_KINDS = ['functional', 'nonfunctional', 'constraint', 'assumption', 'risk', 'scope']
    const PRIORITIES = ['low', 'medium', 'high', 'critical']
    const canTransition = (from: string, to: string): boolean =>
      (from === 'draft' && (to === 'approved' || to === 'rejected')) ||
      (from === 'approved' && to === 'superseded') ||
      (from === 'rejected' && to === 'draft')

    const trimText = (value: unknown): string => (typeof value === 'string' ? value.trim() : '')

    const DECISION_STATUSES = ['draft', 'approved', 'locked', 'superseded']
    const decisionStatusAllowed = (from: string, to: string): boolean =>
      (from === 'draft' && (to === 'approved' || to === 'superseded')) ||
      (from === 'approved' && (to === 'locked' || to === 'superseded'))

    const normalizeList = (value: unknown): string[] => {
      if (!Array.isArray(value)) return []
      const out: string[] = []
      for (const item of value) {
        const v = trimText(item)
        if (v && !out.includes(v)) out.push(v)
      }
      return out
    }

    const slugify = (name: string): string => {
      const slug = name
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-+|-+$/g, '')
      return slug || 'proyek'
    }

    const emptyIdea = (projectId: string): MockIdea => ({
      id: '',
      projectId,
      whatToBuild: '',
      problem: '',
      solution: '',
      expectedOutcome: '',
      description: '',
      targetUsers: '',
      businessObjectives: '',
      scope: '',
      outOfScope: '',
      constraints: '',
      assumptions: '',
      risks: '',
      functionalRequirements: '',
      nonFunctionalRequirements: '',
      status: 'draft',
      createdAt: '',
      updatedAt: '',
    })

    const validateWorkflowStatus = (from: string, to: unknown) => {
      if (typeof to === 'string' && to !== '' && to !== from && !canTransition(from, to)) {
        fail('MF-VAL-400', `Transisi status ${from} → ${to} tidak diizinkan.`, { from, to })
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
        persist()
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
        persist()
        return { project: clone(project), settings: clone(projectSettings[id]) }
      },
      ProjectUpdate: async (id: string, input: { name: string; description: string }) => {
        const p = findProject(id)
        p.name = (input.name ?? '').trim()
        p.description = (input.description ?? '').trim()
        p.updatedAt = nowIso()
        addActivity(id, 'project.update')
        persist()
        return clone(p)
      },
      ProjectArchive: async (id: string) => {
        const p = findProject(id)
        p.status = 'archived'
        addActivity(id, 'project.archive')
        persist()
      },
      ProjectRestore: async (id: string) => {
        const p = findProject(id, true)
        p.status = 'active'
        p.deletedAt = ''
        addActivity(id, 'project.restore')
        persist()
      },
      ProjectDelete: async (id: string) => {
        const p = findProject(id)
        p.deletedAt = nowIso()
        addActivity(id, 'project.delete')
        persist()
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
        persist()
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
        persist()
        return clone(copy)
      },
      ProjectFolderConnect: async (projectId: string, path: string) => {
        const p = findProject(projectId)
        const now = nowIso()
        p.folder = { id: nextId('folder'), projectId, path, kind: 'connected', isActive: true, isNetwork: false, createdAt: now, updatedAt: now }
        addActivity(projectId, 'project.folder.attach')
        persist()
        return clone(p.folder)
      },
      ProjectFolderCreate: async (projectId: string, path: string) => {
        const p = findProject(projectId)
        const now = nowIso()
        p.folder = { id: nextId('folder'), projectId, path, kind: 'created', isActive: true, isNetwork: false, createdAt: now, updatedAt: now }
        addActivity(projectId, 'project.folder.attach')
        persist()
        return clone(p.folder)
      },
      ProjectFolderDetach: async (projectId: string) => {
        const p = findProject(projectId)
        p.folder = undefined
        addActivity(projectId, 'project.folder.detach')
        persist()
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

      // --- The Idea & requirements (sesi 06) ---
      IdeaGet: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        if (!d.idea) return emptyIdea(p.id)
        return { ...clone(d.idea), status: ideaIsComplete(d.idea) ? 'complete' : 'draft' }
      },
      IdeaSave: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const now = nowIso()
        const prev = d.idea
        const next: MockIdea = {
          id: prev?.id || nextId('idea'),
          projectId: p.id,
          whatToBuild: trimText(input.whatToBuild),
          problem: trimText(input.problem),
          solution: trimText(input.solution),
          expectedOutcome: trimText(input.expectedOutcome),
          description: trimText(input.description),
          targetUsers: trimText(input.targetUsers),
          businessObjectives: trimText(input.businessObjectives),
          scope: trimText(input.scope),
          outOfScope: trimText(input.outOfScope),
          constraints: trimText(input.constraints),
          assumptions: trimText(input.assumptions),
          risks: trimText(input.risks),
          functionalRequirements: trimText(input.functionalRequirements),
          nonFunctionalRequirements: trimText(input.nonFunctionalRequirements),
          status: 'draft',
          createdAt: prev?.createdAt || now,
          updatedAt: now,
        }
        next.status = ideaIsComplete(next) ? 'complete' : 'draft'
        d.idea = next
        persist()
        return clone(next)
      },
      RequirementsList: async (projectId: string, status: string, kind: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        return clone(
          d.requirements.filter(
            (r) => (!status || r.status === status) && (!kind || r.kind === kind),
          ),
        )
      },
      RequirementsCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const title = trimText(input.title)
        if (!title) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'title' })
        const kind = trimText(input.kind)
        if (!REQUIREMENT_KINDS.includes(kind)) {
          fail('MF-VAL-400', 'Jenis requirement tidak valid.', { field: 'kind' })
        }
        const source = trimText(input.source) || 'user'
        if (source !== 'user' && source !== 'ai') fail('MF-VAL-400', 'Sumber tidak valid.', { field: 'source' })
        const now = nowIso()
        const req: MockRequirement = {
          id: nextId('req'),
          projectId: p.id,
          title,
          description: trimText(input.description),
          kind,
          status: 'draft',
          source,
          version: 1,
          createdAt: now,
          updatedAt: now,
        }
        d.requirements.push(req)
        addActivity(p.id, 'requirement.create')
        persist()
        return clone(req)
      },
      RequirementsUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const req = d.requirements.find((r) => r.id === id)
        if (!req) fail('MF-DB-404', 'Requirement tidak ditemukan.')
        const title = trimText(input.title)
        if (!title) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'title' })
        const kind = trimText(input.kind)
        if (!REQUIREMENT_KINDS.includes(kind)) {
          fail('MF-VAL-400', 'Jenis requirement tidak valid.', { field: 'kind' })
        }
        req.title = title
        req.description = trimText(input.description)
        req.kind = kind
        req.version += 1
        req.updatedAt = nowIso()
        addActivity(p.id, 'requirement.update')
        persist()
        return clone(req)
      },
      RequirementsSetStatus: async (projectId: string, id: string, status: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const req = d.requirements.find((r) => r.id === id)
        if (!req) fail('MF-DB-404', 'Requirement tidak ditemukan.')
        if (!WORKFLOW_STATUSES.includes(status)) fail('MF-VAL-400', 'Status tidak valid.', { field: 'status' })
        if (!canTransition(req.status, status)) {
          fail('MF-VAL-400', `Transisi status ${req.status} → ${status} tidak diizinkan.`, {
            from: req.status,
            to: status,
          })
        }
        req.status = status
        req.updatedAt = nowIso()
        addActivity(p.id, 'requirement.status')
        persist()
        return clone(req)
      },
      RequirementsDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const idx = d.requirements.findIndex((r) => r.id === id)
        if (idx < 0) fail('MF-DB-404', 'Requirement tidak ditemukan.')
        d.requirements.splice(idx, 1)
        d.criteria = d.criteria.filter((c) => c.requirementId !== id)
        for (const s of d.stories) {
          if (s.requirementId === id) s.requirementId = ''
        }
        addActivity(p.id, 'requirement.delete')
        persist()
      },
      UserStoriesList: async (projectId: string) => {
        const p = findProject(projectId)
        return clone(domainFor(p).stories)
      },
      UserStoriesCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const asA = trimText(input.asA)
        const iWant = trimText(input.iWant)
        const soThat = trimText(input.soThat)
        if (!asA) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'asA' })
        if (!iWant) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'iWant' })
        if (!soThat) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'soThat' })
        const requirementId = trimText(input.requirementId)
        if (requirementId && !d.requirements.some((r) => r.id === requirementId)) {
          fail('MF-VAL-400', 'Requirement tidak ditemukan di proyek ini.', { field: 'requirementId' })
        }
        const priority = trimText(input.priority) || 'medium'
        if (!PRIORITIES.includes(priority)) fail('MF-VAL-400', 'Prioritas tidak valid.', { field: 'priority' })
        const source = trimText(input.source) || 'user'
        if (source !== 'user' && source !== 'ai') fail('MF-VAL-400', 'Sumber tidak valid.', { field: 'source' })
        const now = nowIso()
        const story: MockUserStory = {
          id: nextId('story'),
          projectId: p.id,
          requirementId,
          title: trimText(input.title),
          asA,
          iWant,
          soThat,
          priority,
          status: 'draft',
          source,
          version: 1,
          createdAt: now,
          updatedAt: now,
        }
        d.stories.push(story)
        addActivity(p.id, 'user_story.create')
        persist()
        return clone(story)
      },
      UserStoriesUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const story = d.stories.find((s) => s.id === id)
        if (!story) fail('MF-DB-404', 'User story tidak ditemukan.')
        const asA = trimText(input.asA)
        const iWant = trimText(input.iWant)
        const soThat = trimText(input.soThat)
        if (!asA) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'asA' })
        if (!iWant) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'iWant' })
        if (!soThat) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'soThat' })
        const requirementId = trimText(input.requirementId)
        if (requirementId && !d.requirements.some((r) => r.id === requirementId)) {
          fail('MF-VAL-400', 'Requirement tidak ditemukan di proyek ini.', { field: 'requirementId' })
        }
        const priority = trimText(input.priority) || 'medium'
        if (!PRIORITIES.includes(priority)) fail('MF-VAL-400', 'Prioritas tidak valid.', { field: 'priority' })
        const targetStatus = trimText(input.status)
        validateWorkflowStatus(story.status, targetStatus)
        const contentChanged =
          story.requirementId !== requirementId ||
          story.title !== trimText(input.title) ||
          story.asA !== asA ||
          story.iWant !== iWant ||
          story.soThat !== soThat ||
          story.priority !== priority
        const statusChanged = targetStatus !== '' && targetStatus !== story.status
        if (!contentChanged && !statusChanged) return clone(story)
        story.requirementId = requirementId
        story.title = trimText(input.title)
        story.asA = asA
        story.iWant = iWant
        story.soThat = soThat
        story.priority = priority
        if (statusChanged) story.status = WORKFLOW_TARGETS[targetStatus] ?? targetStatus
        if (contentChanged) story.version += 1
        story.updatedAt = nowIso()
        addActivity(p.id, contentChanged ? 'user_story.update' : 'user_story.status')
        persist()
        return clone(story)
      },
      UserStoriesDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const idx = d.stories.findIndex((s) => s.id === id)
        if (idx < 0) fail('MF-DB-404', 'User story tidak ditemukan.')
        d.stories.splice(idx, 1)
        d.criteria = d.criteria.filter((c) => c.storyId !== id)
        addActivity(p.id, 'user_story.delete')
        persist()
      },
      AcceptanceCriteriaList: async (projectId: string) => {
        const p = findProject(projectId)
        return clone(domainFor(p).criteria)
      },
      AcceptanceCriteriaCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const given = trimText(input.given)
        const when = trimText(input.when)
        const then = trimText(input.then)
        if (!given) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'given' })
        if (!when) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'when' })
        if (!then) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'then' })
        const requirementId = trimText(input.requirementId)
        const storyId = trimText(input.storyId)
        if (requirementId && !d.requirements.some((r) => r.id === requirementId)) {
          fail('MF-VAL-400', 'Requirement tidak ditemukan di proyek ini.', { field: 'requirementId' })
        }
        if (storyId && !d.stories.some((s) => s.id === storyId)) {
          fail('MF-VAL-400', 'User story tidak ditemukan di proyek ini.', { field: 'storyId' })
        }
        const source = trimText(input.source) || 'user'
        if (source !== 'user' && source !== 'ai') fail('MF-VAL-400', 'Sumber tidak valid.', { field: 'source' })
        const now = nowIso()
        const criterion: MockAcceptanceCriterion = {
          id: nextId('ac'),
          projectId: p.id,
          requirementId,
          storyId,
          given,
          when,
          then,
          status: 'draft',
          source,
          version: 1,
          createdAt: now,
          updatedAt: now,
        }
        d.criteria.push(criterion)
        addActivity(p.id, 'acceptance_criterion.create')
        persist()
        return clone(criterion)
      },
      AcceptanceCriteriaUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const criterion = d.criteria.find((c) => c.id === id)
        if (!criterion) fail('MF-DB-404', 'Acceptance criteria tidak ditemukan.')
        const given = trimText(input.given)
        const when = trimText(input.when)
        const then = trimText(input.then)
        if (!given) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'given' })
        if (!when) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'when' })
        if (!then) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'then' })
        const requirementId = trimText(input.requirementId)
        const storyId = trimText(input.storyId)
        if (requirementId && !d.requirements.some((r) => r.id === requirementId)) {
          fail('MF-VAL-400', 'Requirement tidak ditemukan di proyek ini.', { field: 'requirementId' })
        }
        if (storyId && !d.stories.some((s) => s.id === storyId)) {
          fail('MF-VAL-400', 'User story tidak ditemukan di proyek ini.', { field: 'storyId' })
        }
        const targetStatus = trimText(input.status)
        validateWorkflowStatus(criterion.status, targetStatus)
        const contentChanged =
          criterion.requirementId !== requirementId ||
          criterion.storyId !== storyId ||
          criterion.given !== given ||
          criterion.when !== when ||
          criterion.then !== then
        const statusChanged = targetStatus !== '' && targetStatus !== criterion.status
        if (!contentChanged && !statusChanged) return clone(criterion)
        criterion.requirementId = requirementId
        criterion.storyId = storyId
        criterion.given = given
        criterion.when = when
        criterion.then = then
        if (statusChanged) criterion.status = WORKFLOW_TARGETS[targetStatus] ?? targetStatus
        if (contentChanged) criterion.version += 1
        criterion.updatedAt = nowIso()
        addActivity(p.id, contentChanged ? 'acceptance_criterion.update' : 'acceptance_criterion.status')
        persist()
        return clone(criterion)
      },
      AcceptanceCriteriaDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const idx = d.criteria.findIndex((c) => c.id === id)
        if (idx < 0) fail('MF-DB-404', 'Acceptance criteria tidak ditemukan.')
        d.criteria.splice(idx, 1)
        addActivity(p.id, 'acceptance_criterion.delete')
        persist()
      },

      // --- Architecture discussion, decisions, modules, diagrams & export (sesi 07) ---
      ArchitectureMessagesList: async (projectId: string, sessionId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        return clone(d.messages.filter((m) => !sessionId || m.sessionId === sessionId))
      },
      ArchitectureMessageAppend: async (
        projectId: string,
        role: string,
        content: string,
        meta: Record<string, unknown> | null,
      ) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const r = trimText(role).toLowerCase()
        if (!['user', 'assistant', 'system'].includes(r)) {
          fail('MF-VAL-400', 'Role pesan tidak valid.', { field: 'role' })
        }
        const text = trimText(content)
        if (!text) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'content' })
        const message: MockArchMessage = {
          id: nextId('msg'),
          projectId: p.id,
          sessionId: '',
          role: r,
          content: text,
          meta: meta && typeof meta === 'object' ? clone(meta) : {},
          createdAt: nowIso(),
        }
        d.messages.push(message)
        persist()
        return clone(message)
      },
      DecisionsList: async (projectId: string, status: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        return clone(
          d.decisions
            .filter((x) => !status || x.status === status)
            .sort((a, b) => a.decisionCode.localeCompare(b.decisionCode)),
        )
      },
      DecisionsCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const title = trimText(input.title)
        if (!title) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'title' })
        let maxNum = 0
        for (const dec of d.decisions) {
          const match = /^ADR-(\d+)$/.exec(dec.decisionCode)
          if (match) maxNum = Math.max(maxNum, Number(match[1]))
        }
        const now = nowIso()
        const decision: MockDecision = {
          id: nextId('dec'),
          projectId: p.id,
          decisionCode: `ADR-${String(maxNum + 1).padStart(3, '0')}`,
          title,
          description: trimText(input.description),
          rationale: trimText(input.rationale),
          alternatives: normalizeList(input.alternatives),
          status: 'draft',
          version: 1,
          createdAt: now,
          updatedAt: now,
          approvedAt: '',
          lockedAt: '',
        }
        d.decisions.push(decision)
        addActivity(p.id, 'decision.create')
        persist()
        return clone(decision)
      },
      DecisionsUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const decision = d.decisions.find((x) => x.id === id)
        if (!decision) fail('MF-DB-404', 'Keputusan tidak ditemukan.')
        if (decision.status === 'locked') {
          fail('MF-VAL-400', 'Keputusan terkunci tidak dapat diubah. Buka kunci terlebih dahulu.', { field: 'status' })
        }
        const title = trimText(input.title)
        if (!title) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'title' })
        decision.title = title
        decision.description = trimText(input.description)
        decision.rationale = trimText(input.rationale)
        decision.alternatives = normalizeList(input.alternatives)
        decision.version += 1
        decision.updatedAt = nowIso()
        addActivity(p.id, 'decision.update')
        persist()
        return clone(decision)
      },
      DecisionsSetStatus: async (projectId: string, id: string, status: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const decision = d.decisions.find((x) => x.id === id)
        if (!decision) fail('MF-DB-404', 'Keputusan tidak ditemukan.')
        if (!DECISION_STATUSES.includes(status)) fail('MF-VAL-400', 'Status tidak valid.', { field: 'status' })
        if (decision.status === 'locked') {
          fail('MF-VAL-400', 'Keputusan terkunci hanya dapat dibuka melalui Unlock.', { field: 'status' })
        }
        if (!decisionStatusAllowed(decision.status, status)) {
          fail('MF-VAL-400', `Transisi status ${decision.status} → ${status} tidak diizinkan.`, {
            from: decision.status,
            to: status,
          })
        }
        const now = nowIso()
        decision.status = status
        if (status === 'approved' && !decision.approvedAt) decision.approvedAt = now
        if (status === 'locked') decision.lockedAt = now
        decision.updatedAt = now
        const action =
          status === 'approved' ? 'decision.approve' : status === 'locked' ? 'decision.lock' : 'decision.supersede'
        addActivity(p.id, action)
        persist()
        return clone(decision)
      },
      DecisionsUnlock: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const decision = d.decisions.find((x) => x.id === id)
        if (!decision) fail('MF-DB-404', 'Keputusan tidak ditemukan.')
        if (decision.status !== 'locked') {
          fail('MF-VAL-400', 'Keputusan tidak dalam status terkunci.', { field: 'status' })
        }
        decision.status = 'approved'
        decision.lockedAt = ''
        decision.updatedAt = nowIso()
        addActivity(p.id, 'decision.unlock')
        persist()
        return clone(decision)
      },
      DecisionsDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const idx = d.decisions.findIndex((x) => x.id === id)
        if (idx < 0) fail('MF-DB-404', 'Keputusan tidak ditemukan.')
        if (d.decisions[idx].status === 'locked') {
          fail('MF-VAL-400', 'Keputusan terkunci tidak dapat dihapus. Buka kunci terlebih dahulu.', { field: 'status' })
        }
        d.decisions.splice(idx, 1)
        addActivity(p.id, 'decision.delete')
        persist()
      },
      DecisionsCompare: async (projectId: string, ids: string[]) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const unique: string[] = []
        for (const raw of ids ?? []) {
          const id = trimText(raw)
          if (!id) fail('MF-VAL-400', 'ID keputusan tidak valid.', { field: 'ids' })
          if (!unique.includes(id)) unique.push(id)
        }
        if (unique.length < 2) {
          fail('MF-VAL-400', 'Pilih minimal dua keputusan untuk dibandingkan.', { field: 'ids' })
        }
        const items = unique.map((id) => {
          const found = d.decisions.find((x) => x.id === id)
          if (!found) fail('MF-DB-404', 'Keputusan tidak ditemukan.')
          return found
        })
        const fieldsDef: Array<[string, (x: MockDecision) => string]> = [
          ['title', (x) => x.title],
          ['description', (x) => x.description],
          ['rationale', (x) => x.rationale],
          ['alternatives', (x) => x.alternatives.join('\n')],
          ['status', (x) => x.status],
        ]
        return {
          decisions: items.map((x) => ({
            id: x.id,
            decisionCode: x.decisionCode,
            title: x.title,
            status: x.status,
            version: x.version,
          })),
          fields: fieldsDef.map(([field, get]) => {
            const values = items.map(get)
            return { field, values, same: values.every((v) => v === values[0]) }
          }),
        }
      },
      ArchitectureModulesList: async (projectId: string) => {
        const p = findProject(projectId)
        return clone(
          [...domainFor(p).modules].sort((a, b) =>
            a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }),
          ),
        )
      },
      ArchitectureModuleCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const name = trimText(input.name)
        if (!name) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'name' })
        if (d.modules.some((m) => m.name === name)) {
          fail('MF-DB-409', 'Nama modul sudah digunakan di proyek ini.', { field: 'name' })
        }
        const now = nowIso()
        const mod: MockModule = {
          id: nextId('mod'),
          projectId: p.id,
          name,
          description: trimText(input.description),
          responsibility: trimText(input.responsibility),
          dependsOn: normalizeList(input.dependsOn),
          createdAt: now,
          updatedAt: now,
        }
        d.modules.push(mod)
        persist()
        return clone(mod)
      },
      ArchitectureModuleUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const mod = d.modules.find((m) => m.id === id)
        if (!mod) fail('MF-DB-404', 'Modul tidak ditemukan.')
        const name = trimText(input.name)
        if (!name) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'name' })
        if (d.modules.some((m) => m.name === name && m.id !== id)) {
          fail('MF-DB-409', 'Nama modul sudah digunakan di proyek ini.', { field: 'name' })
        }
        mod.name = name
        mod.description = trimText(input.description)
        mod.responsibility = trimText(input.responsibility)
        mod.dependsOn = normalizeList(input.dependsOn)
        mod.updatedAt = nowIso()
        persist()
        return clone(mod)
      },
      ArchitectureModuleDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const idx = d.modules.findIndex((m) => m.id === id)
        if (idx < 0) fail('MF-DB-404', 'Modul tidak ditemukan.')
        d.modules.splice(idx, 1)
        persist()
      },
      ArchitectureDiagramsList: async (projectId: string) => {
        const p = findProject(projectId)
        return clone(domainFor(p).diagrams)
      },
      ArchitectureDiagramCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const title = trimText(input.title)
        if (!title) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'title' })
        const kind = trimText(input.kind) || 'mermaid'
        if (kind !== 'mermaid' && kind !== 'json') {
          fail('MF-VAL-400', 'Jenis diagram tidak valid.', { field: 'kind' })
        }
        const source = trimText(input.source)
        if (!source) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'source' })
        const now = nowIso()
        const diagram: MockDiagram = {
          id: nextId('diag'),
          projectId: p.id,
          title,
          kind,
          source,
          createdAt: now,
          updatedAt: now,
        }
        d.diagrams.push(diagram)
        persist()
        return clone(diagram)
      },
      ArchitectureDiagramUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const diagram = d.diagrams.find((x) => x.id === id)
        if (!diagram) fail('MF-DB-404', 'Diagram tidak ditemukan.')
        const title = trimText(input.title)
        if (!title) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'title' })
        const kind = trimText(input.kind) || 'mermaid'
        if (kind !== 'mermaid' && kind !== 'json') {
          fail('MF-VAL-400', 'Jenis diagram tidak valid.', { field: 'kind' })
        }
        const source = trimText(input.source)
        if (!source) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'source' })
        diagram.title = title
        diagram.kind = kind
        diagram.source = source
        diagram.updatedAt = nowIso()
        persist()
        return clone(diagram)
      },
      ArchitectureDiagramDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const idx = d.diagrams.findIndex((x) => x.id === id)
        if (idx < 0) fail('MF-DB-404', 'Diagram tidak ditemukan.')
        d.diagrams.splice(idx, 1)
        persist()
      },
      ArchitectureExport: async (projectId: string, format: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const fmt = trimText(format).toLowerCase()
        if (fmt !== 'markdown' && fmt !== 'json') {
          fail('MF-VAL-400', 'Format export harus markdown atau json.', { field: 'format' })
        }
        const slug = slugify(p.name)
        const stack = projectSettings[p.id]?.initial_stack ?? ''
        if (fmt === 'json') {
          const data = {
            exportedAt: nowIso(),
            project: { id: p.id, name: p.name, description: p.description },
            stack,
            decisions: clone(d.decisions),
            modules: clone(d.modules),
            folder: { path: '', files: [] },
            databaseSchemas: [],
            apiEndpoints: [],
            diagrams: clone(d.diagrams),
          }
          return {
            format: 'json',
            filename: `arsitektur-${slug}.json`,
            content: JSON.stringify(data, null, 2) + '\n',
          }
        }
        const lines: string[] = []
        lines.push(`# Arsitektur Proyek — ${p.name}`, '')
        lines.push(`- **Project ID**: ${p.id}`)
        lines.push(`- **Deskripsi**: ${p.description || '-'}`)
        lines.push(`- **Diekspor**: ${nowIso()}`, '')
        lines.push('## Technology Stack', '', stack || '_Belum ada catatan stack._', '')
        lines.push('## Keputusan Arsitektur', '')
        if (d.decisions.length === 0) lines.push('_Belum ada keputusan arsitektur._', '')
        for (const dec of d.decisions) {
          lines.push(`### ${dec.decisionCode} — ${dec.title}`, '')
          lines.push(`- **Status**: **${dec.status.toUpperCase()}**`)
          lines.push(`- **Versi**: ${dec.version}`)
          lines.push(`- **Dibuat**: ${dec.createdAt}`)
          if (dec.approvedAt) lines.push(`- **Disetujui**: ${dec.approvedAt}`)
          if (dec.lockedAt) lines.push(`- **Dikunci**: ${dec.lockedAt}`)
          lines.push('', '**Deskripsi**', '', dec.description || '-', '')
          lines.push('**Rasional**', '', dec.rationale || '-', '')
          lines.push('**Alternatif**', '')
          if (dec.alternatives.length === 0) lines.push('- -')
          else for (const alt of dec.alternatives) lines.push(`- ${alt}`)
          lines.push('')
        }
        lines.push('## Modul', '')
        if (d.modules.length === 0) lines.push('_Belum ada modul._', '')
        for (const m of d.modules) {
          lines.push(`### ${m.name}`, '')
          lines.push(`- **Tanggung jawab**: ${m.responsibility || '-'}`)
          lines.push(`- **Deskripsi**: ${m.description || '-'}`)
          lines.push(`- **Bergantung pada**: ${m.dependsOn.length ? m.dependsOn.join(', ') : '-'}`, '')
        }
        lines.push('## Struktur Folder', '')
        const folderPath = typeof p.folder?.path === 'string' ? p.folder.path : ''
        if (!folderPath) lines.push('_Belum ada folder workspace._', '')
        else lines.push(`- **Folder workspace**: ${folderPath}`, '')
        lines.push('## Database Schema', '', '_Belum ada skema database._', '')
        lines.push('## API', '', '_Belum ada endpoint API._', '')
        lines.push('## Diagram', '')
        if (d.diagrams.length === 0) lines.push('_Belum ada diagram._', '')
        for (const dg of d.diagrams) {
          lines.push(`### ${dg.title} (${dg.kind})`, '', `~~~${dg.kind}`, dg.source, '~~~', '')
        }
        return { format: 'markdown', filename: `arsitektur-${slug}.md`, content: lines.join('\n') + '\n' }
      },
    }

    w.go = { main: { App: api } }
  }, seed)
}
