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

export interface MockSeedTask {
  id: string
  projectId?: string
  taskType?: string
  instruction?: string
  status?: string
  finalSummary?: string
  inputSummary?: string
  createdAt?: string
}

export interface MockSeedApproval {
  id: string
  projectId?: string
  taskId?: string
  actionType?: string
  target?: string
  level?: string
  risk?: string
  status?: string
  params?: Record<string, unknown>
  requestedAt?: string
  expiresAt?: string
  decidedNote?: string
}

export interface MockSeed {
  projects?: MockSeedProject[]
  settings?: Record<string, string>
  tasks?: MockSeedTask[]
  approvals?: MockSeedApproval[]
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

    interface MockDesignToken {
      id: string
      projectId: string
      category: string
      tokenKey: string
      value: string
      notes: string
      createdAt: string
      updatedAt: string
    }

    interface MockComponentSpec {
      dimensions: string
      states: string[]
      events: string[]
      accessibility: string
    }

    interface MockDesignComponent {
      id: string
      projectId: string
      componentKey: string
      name: string
      category: string
      description: string
      htmlTemplate: string
      css: string
      tailwindClasses: string
      spec: MockComponentSpec
      version: number
      createdAt: string
      updatedAt: string
    }

    interface MockComponentVersion {
      id: string
      componentId: string
      version: number
      note: string
      author: string
      createdAt: string
      snapshot: {
        componentKey: string
        name: string
        category: string
        description: string
        htmlTemplate: string
        css: string
        tailwindClasses: string
        spec: MockComponentSpec
      }
    }

    interface MockBuiltinDef {
      key: string
      category: string
      variant: string
      name: string
      description: string
      tailwindClasses: string
      tokens: string[]
      spec: MockComponentSpec
      html: string
      css: string
    }

    interface MockEndpoint {
      id: string
      projectId: string
      method: string
      route: string
      summary: string
      description: string
      authRulesJson: string
      status: string
      version: number
      createdAt: string
      updatedAt: string
    }

    interface MockSchemaColumn {
      id: string
      schemaId: string
      name: string
      dataType: string
      nullable: boolean
      locked: boolean
      notes: string
      position: number
      createdAt: string
      updatedAt: string
    }

    interface MockDbSchema {
      id: string
      projectId: string
      tableName: string
      description: string
      columns: MockSchemaColumn[]
      createdAt: string
      updatedAt: string
    }

    interface MockBackendBinding {
      id: string
      projectId: string
      nodeId: string
      endpointId: string
      requestSchemaJson: string
      responseSchemaJson: string
      dbMappingJson: string
      validationJson: string
      errorHandlingJson: string
      status: string
      version: number
      createdAt: string
      updatedAt: string
    }

    interface MockValidationRule {
      id: string
      projectId: string
      bindingId: string
      endpointId: string
      field: string
      rule: string
      value: string
      message: string
      createdAt: string
      updatedAt: string
    }

    interface MockResponseSchema {
      id: string
      projectId: string
      endpointId: string
      bindingId: string
      name: string
      schemaJson: string
      createdAt: string
      updatedAt: string
    }

    interface MockDebugLog {
      id: string
      projectId: string
      pageId: string
      nodeKey: string
      taskId: string
      severity: string
      source: string
      message: string
      stackTrace: string
      metaJson: string
      resolutionStatus: string
      occurrences: number
      createdAt: string
      updatedAt: string
      resolvedAt: string
    }

    interface MockUiFlow {
      from_node: string
      event: string
      to_page: string
    }

    interface MockUiPage {
      id: string
      projectId: string
      name: string
      route: string
      description: string
      layoutJson: string
      responsiveRulesJson: string
      uxFlow: MockUiFlow[]
      html: string
      version: number
      createdAt: string
      updatedAt: string
    }

    interface MockUiNode {
      id: string
      projectId: string
      pageId: string
      nodeKey: string
      tag: string
      label: string
      parentId: string
      parentKey: string
      classes: string
      tailwindClasses: string
      positionJson: string
      specJson: string
      createdAt: string
      updatedAt: string
      lastChangedVersion: number
    }

    interface MockUiNodeSnapshot {
      nodeKey: string
      tag: string
      label: string
      parentKey: string
      classes: string
      tailwindClasses: string
      positionJson: string
      specJson: string
    }

    interface MockUiState {
      id: string
      projectId: string
      nodeId: string
      state: string
      specJson: string
      createdAt: string
      updatedAt: string
    }

    interface MockUiInteraction {
      id: string
      projectId: string
      nodeId: string
      event: string
      effectType: string
      target: string
      specJson: string
      createdAt: string
      updatedAt: string
    }

    interface MockUiVersion {
      id: string
      projectId: string
      pageId: string
      version: number
      html: string
      nodes: MockUiNodeSnapshot[]
      note: string
      author: string
      createdAt: string
    }

    interface MockAiHealth {
      ok: boolean
      message: string
      latencyMs: number
      testedAt: string
    }

    interface MockAiProvider {
      id: string
      kind: string
      name: string
      baseUrl: string
      hasKey: boolean
      extra: Record<string, unknown>
      health: MockAiHealth
      lastTestedAt: string
      createdAt: string
      updatedAt: string
    }

    interface MockAiModel {
      id: string
      providerId: string
      modelId: string
      displayName: string
      contextBudget: number
      maxOutputTokens: number
      supportsJsonSchema: boolean
      cost: Record<string, unknown>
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
      uiPages: MockUiPage[]
      uiNodes: MockUiNode[]
      uiStates: MockUiState[]
      uiInteractions: MockUiInteraction[]
      uiVersions: Record<string, MockUiVersion[]>
      debugLogs: MockDebugLog[]
      apiEndpoints: MockEndpoint[]
      backendBindings: MockBackendBinding[]
      dbSchemas: MockDbSchema[]
      validationRules: MockValidationRule[]
      responseSchemas: MockResponseSchema[]
      endpointAllowlist?: string[]
    }

    interface MockTask {
      id: string
      projectId: string
      agentId: string
      engine: string
      taskType: string
      permissionLevel: number
      status: string
      instruction: string
      contextHash: string
      contextJson: string
      inputSummary: string
      changedFiles: string[]
      commandHistory: Array<Record<string, unknown>>
      testResults: Array<Record<string, unknown>>
      finalSummary: string
      error?: Record<string, unknown>
      createdAt: string
      startedAt: string
      finishedAt: string
      updatedAt: string
    }

    interface MockApproval {
      id: string
      projectId: string
      taskId: string
      actionType: string
      actionHash: string
      action: { type: string; projectId: string; taskId?: string; target?: string; params?: Record<string, unknown> }
      target: string
      level: string
      risk: string
      status: string
      requestedAt: string
      decidedAt: string
      decidedNote: string
      expiresAt: string
    }

    interface PersistedState {
      projects: MockProject[]
      domain: Record<string, MockDomain>
      activities: Record<string, Array<Record<string, unknown>>>
      projectSettings: Record<string, Record<string, string>>
      settings: Record<string, string>
      seq: number
      aiProviders?: MockAiProvider[]
      aiModels?: MockAiModel[]
      tasks?: MockTask[]
      approvals?: MockApproval[]
      agentPolicies?: Record<string, number>
      terminalAllowlists?: Record<string, string[]>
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
    let aiProviders: MockAiProvider[] = []
    let aiModels: MockAiModel[] = []
    let taskRows: MockTask[] = []
    let approvalRows: MockApproval[] = []
    let agentPolicies: Record<string, number> = {}
    let terminalAllowlists: Record<string, string[]> = {}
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
      designTokens: [],
      designComponents: [],
      componentVersions: {},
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
      uiPages: [],
      uiNodes: [],
      uiStates: [],
      uiInteractions: [],
      uiVersions: {},
      debugLogs: [],
      apiEndpoints: [],
      backendBindings: [],
      dbSchemas: [],
      validationRules: [],
      responseSchemas: [],
      endpointAllowlist: ['http://localhost', 'http://127.0.0.1'],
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
          aiProviders,
          aiModels,
          tasks: taskRows,
          approvals: approvalRows,
          agentPolicies,
          terminalAllowlists,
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
        aiProviders = state.aiProviders ?? []
        aiModels = state.aiModels ?? []
        taskRows = state.tasks ?? []
        approvalRows = state.approvals ?? []
        agentPolicies = state.agentPolicies ?? {}
        terminalAllowlists = state.terminalAllowlists ?? {}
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
      d.designTokens ??= []
      d.designComponents ??= []
      d.componentVersions ??= {}
      d.uiPages ??= []
      d.uiNodes ??= []
      d.uiStates ??= []
      d.uiInteractions ??= []
      d.uiVersions ??= {}
      d.debugLogs ??= []
      d.apiEndpoints ??= []
      d.backendBindings ??= []
      d.dbSchemas ??= []
      d.validationRules ??= []
      d.responseSchemas ??= []
      d.endpointAllowlist ??= ['http://localhost', 'http://127.0.0.1']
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
        {
          key: 'backend',
          weight: 15,
          achieved: d.bindings + (d.backendBindings ?? []).length >= 1,
        },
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
        backend: {
          endpoints: d.endpoints + (d.apiEndpoints ?? []).length,
          bindings: d.bindings + (d.backendBindings ?? []).length,
          connectedBindings: d.bindings + (d.backendBindings ?? []).length,
        },
        ai: { tasks: d.tasks.length, running: runningTasks, waitingApproval: waitingTasks, completed: completedTasks },
        git: { repositories: d.gitRepos, commits: d.gitCommits },
        recentActivities: clone(activities[project.id] ?? []).slice(0, 10),
        openIssues: d.openIssues + (d.debugLogs ?? []).filter((l) => l.resolutionStatus === 'open').length,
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

    // --- Design System helpers (sesi 08) ---
    const mockDefaultTokens: Array<[string, string, string, string]> = [
      ['color', 'color-primary', '#3b82f6', 'Warna utama aksi'],
      ['color', 'color-surface', '#ffffff', 'Latar permukaan'],
      ['color', 'color-background', '#f8fafc', 'Latar halaman'],
      ['color', 'color-text', '#0f172a', 'Teks utama'],
      ['color', 'color-muted', '#64748b', 'Teks sekunder'],
      ['color', 'color-border', '#e2e8f0', 'Garis batas'],
      ['color', 'color-danger', '#ef4444', 'Aksi/status bahaya'],
      ['color', 'color-success', '#10b981', 'Status sukses'],
      ['radius', 'radius-sm', '4px', 'Sudut kecil'],
      ['radius', 'radius-md', '8px', 'Sudut sedang'],
      ['spacing', 'spacing-xs', '4px', ''],
      ['spacing', 'spacing-sm', '8px', ''],
      ['spacing', 'spacing-md', '16px', ''],
      ['spacing', 'spacing-lg', '24px', ''],
      ['typography', 'font-sans', 'Inter, system-ui, sans-serif', 'Font keluarga utama'],
      ['typography', 'font-size-base', '14px', ''],
      ['typography', 'font-size-lg', '18px', ''],
      ['shadow', 'shadow-sm', '0 1px 2px rgba(15, 23, 42, 0.08)', ''],
      ['breakpoint', 'breakpoint-md', '768px', ''],
      ['breakpoint', 'breakpoint-lg', '1024px', ''],
      ['layout', 'layout-max-width', '1280px', ''],
    ]

    const ensureDefaultTokens = (projectId: string, d: MockDomain) => {
      if (d.designTokens.length > 0) return
      const now = nowIso()
      for (const [category, tokenKey, value, notes] of mockDefaultTokens) {
        d.designTokens.push({
          id: nextId('tok'), projectId, category, tokenKey, value, notes, createdAt: now, updatedAt: now,
        })
      }
    }

    const mockSpec = (
      dimensions: string,
      states: string[],
      events: string[],
      accessibility: string,
    ): MockComponentSpec => ({ dimensions, states, events, accessibility })

    const mockButtonCSS =
      '.mf-btn{display:inline-flex;align-items:center;justify-content:center;border:1px solid transparent;border-radius:var(--radius-md,8px);padding:var(--spacing-sm,8px) var(--spacing-md,16px);font-family:var(--font-sans,system-ui,sans-serif);font-size:var(--font-size-base,14px);font-weight:600;cursor:pointer;line-height:1.2}'
    const mockFieldCSS =
      '.mf-field{display:flex;flex-direction:column;gap:4px;font-family:var(--font-sans,system-ui,sans-serif);font-size:var(--font-size-base,14px);color:var(--color-text,#0f172a)}.mf-input{width:100%;box-sizing:border-box;border:1px solid var(--color-border,#e2e8f0);border-radius:var(--radius-md,8px);padding:var(--spacing-sm,8px);font:inherit;color:var(--color-text,#0f172a);background:var(--color-surface,#ffffff)}'

    const mockBuiltins: MockBuiltinDef[] = [
      {
        key: 'ds-button-primary-builtin', category: 'button', variant: 'primary', name: 'Button Primary',
        description: 'Tombol aksi utama dengan latar warna primary.',
        tailwindClasses: 'bg-blue-500 text-white px-4 py-2 rounded-md text-sm font-semibold',
        tokens: ['color-primary', 'radius-md', 'spacing-sm', 'spacing-md', 'font-sans', 'font-size-base'],
        spec: mockSpec('min-height 36px; padding 8px 16px', ['default', 'hover', 'focus', 'active', 'disabled', 'loading'], ['click'], 'Gunakan tombol dengan label teks jelas; fokus terlihat.'),
        html: '<button type="button" class="mf-btn mf-btn-primary" data-mf-token="color-primary radius-md spacing-sm spacing-md font-sans font-size-base">Simpan</button>',
        css: mockButtonCSS + '.mf-btn-primary{background:var(--color-primary,#3b82f6);color:#ffffff}.mf-btn-primary:hover{filter:brightness(.95)}',
      },
      {
        key: 'ds-button-secondary-builtin', category: 'button', variant: 'secondary', name: 'Button Secondary',
        description: 'Tombol aksi sekunder dengan latar permukaan dan garis tepi.',
        tailwindClasses: 'bg-white text-slate-900 border border-slate-200 px-4 py-2 rounded-md text-sm font-semibold',
        tokens: ['color-surface', 'color-text', 'color-border', 'radius-md', 'spacing-sm', 'spacing-md', 'font-sans'],
        spec: mockSpec('min-height 36px; padding 8px 16px', ['default', 'hover', 'focus', 'active', 'disabled', 'loading'], ['click'], 'Tombol sekunder dengan kontras memadai.'),
        html: '<button type="button" class="mf-btn mf-btn-secondary" data-mf-token="color-surface color-text color-border radius-md spacing-sm spacing-md font-sans">Batal</button>',
        css: mockButtonCSS + '.mf-btn-secondary{background:var(--color-surface,#ffffff);color:var(--color-text,#0f172a);border-color:var(--color-border,#e2e8f0)}',
      },
      {
        key: 'ds-button-danger-builtin', category: 'button', variant: 'danger', name: 'Button Danger',
        description: 'Tombol untuk aksi berisiko/merusak dengan warna bahaya.',
        tailwindClasses: 'bg-red-500 text-white px-4 py-2 rounded-md text-sm font-semibold',
        tokens: ['color-danger', 'radius-md', 'spacing-sm', 'spacing-md', 'font-sans'],
        spec: mockSpec('min-height 36px; padding 8px 16px', ['default', 'hover', 'focus', 'active', 'disabled', 'loading'], ['click'], 'Aksi destruktif sebaiknya memerlukan konfirmasi.'),
        html: '<button type="button" class="mf-btn mf-btn-danger" data-mf-token="color-danger radius-md spacing-sm spacing-md font-sans">Hapus</button>',
        css: mockButtonCSS + '.mf-btn-danger{background:var(--color-danger,#ef4444);color:#ffffff}',
      },
      {
        key: 'ds-input-default-builtin', category: 'input', variant: 'default', name: 'Input',
        description: 'Field input teks dengan label di atasnya.',
        tailwindClasses: 'w-full border rounded-md px-2 py-2 text-sm',
        tokens: ['color-text', 'color-border', 'color-surface', 'radius-md', 'spacing-sm', 'font-sans'],
        spec: mockSpec('tinggi 36px; lebar 100%', ['default', 'hover', 'focus', 'disabled', 'error'], ['input', 'focus', 'blur'], 'Label terhubung ke input; placeholder bersifat contoh.'),
        html: '<label class="mf-field" data-mf-token="color-text color-border color-surface radius-md spacing-sm font-sans"><span>Email</span><input type="email" class="mf-input" placeholder="nama@contoh.com" /></label>',
        css: mockFieldCSS,
      },
      {
        key: 'ds-card-default-builtin', category: 'card', variant: 'default', name: 'Card',
        description: 'Kartu konten dengan judul dan ringkasan.',
        tailwindClasses: 'bg-white border rounded-lg p-4 shadow-sm',
        tokens: ['color-surface', 'color-border', 'color-text', 'color-muted', 'radius-md', 'spacing-md', 'shadow-sm', 'font-sans'],
        spec: mockSpec('lebar 100%; padding 16px', ['default'], [], 'Gunakan elemen semantik article dengan judul heading.'),
        html: '<article class="mf-card" data-mf-token="color-surface color-border color-text color-muted radius-md spacing-md shadow-sm font-sans"><h3>Judul Kartu</h3><p>Ringkasan konten kartu yang memakai token proyek.</p></article>',
        css: '.mf-card{background:var(--color-surface,#ffffff);border:1px solid var(--color-border,#e2e8f0);border-radius:var(--radius-md,8px);padding:var(--spacing-md,16px);box-shadow:var(--shadow-sm,0 1px 2px rgba(15,23,42,.08));font-family:var(--font-sans,system-ui,sans-serif);color:var(--color-text,#0f172a)}',
      },
      {
        key: 'ds-table-default-builtin', category: 'table', variant: 'default', name: 'Table',
        description: 'Tabel data sederhana dengan header kolom.',
        tailwindClasses: 'w-full text-sm text-left border-collapse',
        tokens: ['color-surface', 'color-border', 'color-text', 'color-muted', 'spacing-sm', 'font-sans'],
        spec: mockSpec('lebar 100%', ['default'], [], 'Gunakan thead/tbody dan header kolom yang jelas.'),
        html: '<table class="mf-table" data-mf-token="color-surface color-border color-text color-muted spacing-sm font-sans"><thead><tr><th>Nama</th><th>Status</th></tr></thead><tbody><tr><td>Produk A</td><td>Aktif</td></tr></tbody></table>',
        css: '.mf-table{width:100%;border-collapse:collapse;font-family:var(--font-sans,system-ui,sans-serif);color:var(--color-text,#0f172a);background:var(--color-surface,#ffffff)}.mf-table th,.mf-table td{padding:var(--spacing-sm,8px);border-bottom:1px solid var(--color-border,#e2e8f0);text-align:left}',
      },
      {
        key: 'ds-modal-default-builtin', category: 'modal', variant: 'default', name: 'Modal',
        description: 'Dialog modal dengan judul, isi, dan aksi.',
        tailwindClasses: 'bg-white rounded-lg p-4 shadow-lg max-w-sm',
        tokens: ['color-surface', 'color-text', 'color-muted', 'color-primary', 'radius-md', 'spacing-md', 'shadow-sm', 'font-sans'],
        spec: mockSpec('lebar maks 320px; padding 16px', ['default', 'open', 'closed'], ['open', 'close'], 'role=dialog, aria-modal=true, aria-label; fokus masuk ke dialog.'),
        html: '<div class="mf-modal" role="dialog" aria-modal="true" aria-label="Contoh modal" data-mf-token="color-surface color-text color-muted color-primary radius-md spacing-md shadow-sm font-sans"><h3>Judul Modal</h3><p>Deskripsi singkat modal contoh.</p><button type="button" class="mf-btn mf-btn-primary">Ya, Lanjutkan</button></div>',
        css: mockButtonCSS + '.mf-modal{max-width:320px;background:var(--color-surface,#ffffff);color:var(--color-text,#0f172a);border-radius:var(--radius-md,8px);padding:var(--spacing-md,16px);font-family:var(--font-sans,system-ui,sans-serif)}.mf-btn-primary{background:var(--color-primary,#3b82f6);color:#ffffff}',
      },
      {
        key: 'ds-dropdown-default-builtin', category: 'dropdown', variant: 'default', name: 'Dropdown',
        description: 'Pilihan dropdown dengan label.',
        tailwindClasses: 'w-full border rounded-md px-2 py-2 text-sm bg-white',
        tokens: ['color-text', 'color-border', 'color-surface', 'radius-md', 'spacing-sm', 'font-sans'],
        spec: mockSpec('tinggi 36px; lebar 100%', ['default', 'hover', 'focus', 'disabled', 'open'], ['change', 'open', 'close'], 'Gunakan elemen select dengan label yang terhubung.'),
        html: '<label class="mf-field" data-mf-token="color-text color-border color-surface radius-md spacing-sm font-sans"><span>Pilih kategori</span><select class="mf-input"><option>Semua</option><option>Produk</option></select></label>',
        css: mockFieldCSS,
      },
      {
        key: 'ds-navigation-default-builtin', category: 'navigation', variant: 'default', name: 'Navigation',
        description: 'Bar navigasi dengan tautan utama.',
        tailwindClasses: 'flex gap-2 items-center p-2 bg-white border rounded-md',
        tokens: ['color-surface', 'color-border', 'color-text', 'color-primary', 'radius-md', 'spacing-sm', 'font-sans'],
        spec: mockSpec('tinggi 44px; padding 8px', ['default', 'hover', 'focus', 'active'], ['click', 'navigate'], 'Gunakan nav dengan aria-label dan penanda halaman aktif.'),
        html: '<nav class="mf-nav" aria-label="Navigasi contoh" data-mf-token="color-surface color-border color-text color-primary radius-md spacing-sm font-sans"><a href="#">Beranda</a><a href="#">Produk</a></nav>',
        css: '.mf-nav{display:flex;gap:var(--spacing-sm,8px);padding:var(--spacing-sm,8px);background:var(--color-surface,#ffffff);border:1px solid var(--color-border,#e2e8f0);border-radius:var(--radius-md,8px)}.mf-nav a{color:var(--color-text,#0f172a);text-decoration:none}',
      },
      {
        key: 'ds-form-default-builtin', category: 'form', variant: 'default', name: 'Form',
        description: 'Formulir sederhana berisi dua field dan tombol kirim.',
        tailwindClasses: 'flex flex-col gap-3 max-w-sm',
        tokens: ['color-text', 'color-border', 'color-surface', 'color-primary', 'radius-md', 'spacing-sm', 'spacing-md', 'font-sans'],
        spec: mockSpec('lebar maks 320px', ['default', 'validating', 'submitting', 'error', 'success'], ['submit', 'input'], 'Setiap field berlabel; tombol submit bertipe submit.'),
        html: '<form class="mf-form" data-mf-token="color-text color-border color-surface color-primary radius-md spacing-sm spacing-md font-sans"><label class="mf-field"><span>Nama</span><input type="text" class="mf-input" placeholder="Nama lengkap" /></label><button type="submit" class="mf-btn mf-btn-primary">Kirim</button></form>',
        css: '.mf-form{display:flex;flex-direction:column;gap:12px;max-width:320px}' + mockFieldCSS + mockButtonCSS,
      },
    ]

    const builtinMeta = (def: MockBuiltinDef) => ({
      key: def.key,
      category: def.category,
      variant: def.variant,
      name: def.name,
      description: def.description,
      tailwindClasses: def.tailwindClasses,
      tokens: [...def.tokens],
      spec: clone(def.spec),
    })

    const escapeHtmlMock = (value: string): string =>
      String(value)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;')

    const cssVarNameMock = (key: string): string => {
      const name = key.toLowerCase().replace(/\./g, '-').replace(/[^a-z0-9_-]/g, '')
      return name ? '--' + name : '--token'
    }
    const cssValueMock = (value: string): string =>
      String(value)
        .replace(/</g, '\\3c ')
        .replace(/>/g, '\\3e ')
        .replace(/[{};]/g, ' ')
        .trim()
    const cssTextMock = (css: string): string => String(css).replace(/</g, '\\3c ').replace(/>/g, '\\3e ')

    const previewBridgeMock = `(function () {
  var SOURCE = 'myflow-canvas';
  function send(type, payload) { try { parent.postMessage({ source: SOURCE, type: type, payload: payload }, '*'); } catch (e) {} }
  document.addEventListener('click', function (ev) {
    var target = ev.target;
    var el = target && target.closest ? target.closest('[data-myflow-id]') : null;
    if (!el) { return; }
    ev.preventDefault();
    var tokenEl = (target.closest && target.closest('[data-mf-token]')) || el;
    send('inspect', {
      id: el.getAttribute('data-myflow-id') || '',
      tag: target.tagName ? String(target.tagName).toLowerCase() : '',
      classes: target.getAttribute ? (target.getAttribute('class') || '') : '',
      tailwind: el.getAttribute('data-mf-tailwind') || '',
      tokens: tokenEl.getAttribute('data-mf-token') || '',
      x: typeof ev.clientX === 'number' ? ev.clientX : 0,
      y: typeof ev.clientY === 'number' ? ev.clientY : 0
    });
  }, true);
  window.addEventListener('error', function (e) { send('error', { message: String((e && e.message) || 'error') }); });
  send('ready', { items: document.querySelectorAll('[data-myflow-id]').length });
})();`

    const buildPreviewHtmlMock = (project: MockProject, d: MockDomain, filterKey: string): string => {
      ensureDefaultTokens(project.id, d)
      const tokensCss = d.designTokens
        .map((tok) => `  ${cssVarNameMock(tok.tokenKey)}: ${cssValueMock(tok.value)};`)
        .join('\n')
      const baseCss = `*,*::before,*::after{box-sizing:border-box}
body{margin:0;padding:16px;background:var(--color-background,#f8fafc);color:var(--color-text,#0f172a);font-family:var(--font-sans,system-ui,sans-serif);font-size:var(--font-size-base,14px)}
.mf-gallery{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:16px}
.mf-preview-item{min-width:0;border:1px solid var(--color-border,#e2e8f0);border-radius:var(--radius-md,8px);background:var(--color-surface,#ffffff);padding:12px}
.mf-preview-label{margin:0 0 8px;font-size:11px;font-weight:600;color:var(--color-muted,#64748b);word-break:break-word}
.mf-preview-stage{min-width:0}
[data-myflow-id]{cursor:crosshair}`
      const item = (key: string, name: string, tailwind: string, tokens: string, html: string): string =>
        `<section class="mf-preview-item" data-myflow-id="${escapeHtmlMock(key)}" data-mf-tailwind="${escapeHtmlMock(tailwind)}" data-mf-token="${escapeHtmlMock(tokens)}" aria-label="${escapeHtmlMock(name)}">\n<p class="mf-preview-label">${escapeHtmlMock(name)}</p>\n<div class="mf-preview-stage">${html}</div>\n</section>\n`
      const items: string[] = []
      const styles: string[] = []
      for (const def of mockBuiltins) {
        if (filterKey && filterKey !== def.key) continue
        items.push(item(def.key, def.name, def.tailwindClasses, def.tokens.join(' '), def.html))
        styles.push(cssTextMock(def.css))
      }
      for (const comp of d.designComponents) {
        if (filterKey && filterKey !== comp.componentKey) continue
        items.push(item(comp.componentKey, comp.name, comp.tailwindClasses, '', comp.htmlTemplate))
        if (comp.css.trim()) styles.push(cssTextMock(comp.css))
      }
      return `<!doctype html>\n<html lang="id">\n<head>\n<meta charset="utf-8">\n<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'">\n<title>MyFlow Design System Preview</title>\n<style>\n:root{\n${tokensCss}\n}\n${baseCss}\n${styles.join('\n')}\n</style>\n</head>\n<body>\n<main class="mf-gallery" data-gallery>\n${items.join('')}</main>\n<script>\n${previewBridgeMock}\n</script>\n</body>\n</html>\n`
    }

    const slugVariantMock = (input: string, fallback: string): string => {
      const parts = String(input || '')
        .toLowerCase()
        .split(/[^a-z0-9]+/)
        .filter((x) => x !== '')
        .slice(0, 4)
      let out = parts.join('-')
      if (out.length > 30) out = out.slice(0, 30).replace(/-+$/g, '')
      return out || fallback
    }

    const nextComponentKeyMock = (d: MockDomain, category: string, variant: string): string => {
      const prefix = `ds-${category}-${variant}-`
      let max = 0
      for (const c of d.designComponents) {
        if (c.componentKey.startsWith(prefix)) {
          const n = Number(c.componentKey.slice(prefix.length))
          if (Number.isInteger(n) && n > max) max = n
        }
      }
      return `${prefix}${String(max + 1).padStart(3, '0')}`
    }

    const normalizeSpecMock = (spec: Record<string, unknown> | undefined): MockComponentSpec => {
      const list = (value: unknown): string[] => {
        const out: string[] = []
        if (Array.isArray(value)) {
          for (const v of value) {
            const s = trimText(v)
            if (s && !out.includes(s)) out.push(s)
          }
        }
        return out
      }
      const s = spec ?? {}
      return {
        dimensions: trimText(s.dimensions),
        states: list(s.states),
        events: list(s.events),
        accessibility: trimText(s.accessibility),
      }
    }

    const componentSnapshotMock = (c: MockDesignComponent) => ({
      componentKey: c.componentKey,
      name: c.name,
      category: c.category,
      description: c.description,
      htmlTemplate: c.htmlTemplate,
      css: c.css,
      tailwindClasses: c.tailwindClasses,
      spec: clone(c.spec),
    })

    const pushVersionMock = (d: MockDomain, comp: MockDesignComponent, note: string) => {
      if (!d.componentVersions[comp.id]) d.componentVersions[comp.id] = []
      d.componentVersions[comp.id].push({
        id: nextId('ver'),
        componentId: comp.id,
        version: comp.version,
        note,
        author: 'user',
        createdAt: nowIso(),
        snapshot: componentSnapshotMock(comp),
      })
    }

    const createComponentMock = (
      project: MockProject,
      d: MockDomain,
      input: Record<string, unknown>,
      auditAction: string,
      extra: Record<string, unknown> = {},
    ): MockDesignComponent => {
      const name = trimText(input.name)
      if (!name) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'name' })
      const html = trimText(input.htmlTemplate)
      if (!html) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'htmlTemplate' })
      const category = trimText(input.category) || 'other'
      const variantInput = trimText(input.variant) || name
      const variant = slugVariantMock(variantInput, 'default')
      const key = nextComponentKeyMock(d, category, variant)
      const now = nowIso()
      const comp: MockDesignComponent = {
        id: nextId('comp'),
        projectId: project.id,
        componentKey: key,
        name,
        category,
        description: trimText(input.description),
        htmlTemplate: html,
        css: trimText(input.css),
        tailwindClasses: trimText(input.tailwindClasses),
        spec: normalizeSpecMock(input.spec as Record<string, unknown> | undefined),
        version: 1,
        createdAt: now,
        updatedAt: now,
      }
      d.designComponents.push(comp)
      pushVersionMock(d, comp, trimText(input.note))
      addActivity(project.id, auditAction)
      persist()
      return comp
    }

    // --- UI/UX: halaman, node registry (rekonsiliasi data-myflow-id), versi & preview (sesi 09) ---
    const UI_NODE_KEY_RE = /^[a-z0-9]+(-[a-z0-9]+){1,6}$/
    const UI_EXCLUDED_TAGS = new Set(['html', 'head', 'body', 'meta', 'title', 'link', 'base', 'style', 'script', 'noscript', 'template', 'source', 'track', 'area', 'param', 'col', 'colgroup', 'wbr'])
    const UI_STATES = ['default', 'hover', 'focus', 'active', 'disabled', 'loading', 'empty', 'success', 'error']

    const uiPageFor = (d: MockDomain, pageId: string): MockUiPage => {
      const page = d.uiPages.find((p) => p.id === pageId)
      if (!page) fail('MF-DB-404', 'Halaman tidak ditemukan.')
      return page
    }
    const uiNodeFor = (d: MockDomain, nodeId: string): MockUiNode => {
      const node = d.uiNodes.find((n) => n.id === nodeId)
      if (!node) fail('MF-DB-404', 'Node tidak ditemukan.')
      return node
    }
    const uiStarterHtml = (name: string): string =>
      '<!doctype html>\n<html lang="id">\n<head>\n<meta charset="utf-8">\n<title>' +
      escapeHtmlMock(name) +
      '</title>\n<style>\n*,*::before,*::after{box-sizing:border-box}\nbody{margin:0;padding:24px;font-family:var(--font-sans,system-ui,sans-serif);font-size:14px;color:var(--color-text,#0f172a);background:var(--color-background,#f8fafc)}\nmain{max-width:960px;margin:0 auto}\n</style>\n</head>\n<body>\n</body>\n</html>\n'

    const uiJsonObjectMock = (raw: unknown, field: string): string => {
      const v = trimText(raw)
      if (!v) return '{}'
      try {
        const parsed = JSON.parse(v)
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('bukan objek')
        return JSON.stringify(parsed)
      } catch {
        fail('MF-VAL-400', 'Isian harus berupa objek JSON yang valid.', { field })
        return '{}'
      }
    }

    const uiPageInputMock = (input: Record<string, unknown>) => {
      const name = trimText(input.name)
      if (!name) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'name' })
      if (name.length > 120) fail('MF-VAL-400', 'Isian maksimal 120 karakter.', { field: 'name' })
      const route = trimText(input.route)
      if (route && (route.length > 200 || !/^[A-Za-z0-9/_\-.{}:]*$/.test(route))) {
        fail('MF-VAL-400', 'Route tidak valid.', { field: 'route' })
      }
      const description = trimText(input.description)
      if (description.length > 2000) fail('MF-VAL-400', 'Isian maksimal 2000 karakter.', { field: 'description' })
      const layoutJson = uiJsonObjectMock(input.layoutJson, 'layoutJson')
      const responsiveRulesJson = uiJsonObjectMock(input.responsiveRulesJson, 'responsiveRulesJson')
      const rawFlow = Array.isArray(input.uxFlow) ? (input.uxFlow as Array<Record<string, unknown>>) : []
      const uxFlow: MockUiFlow[] = rawFlow.map((tr) => {
        const from = trimText(tr.from_node)
        const ev = trimText(tr.event).toLowerCase()
        const to = trimText(tr.to_page)
        if (!UI_NODE_KEY_RE.test(from) || from.length > 64) fail('MF-VAL-400', 'from_node tidak valid.', { field: 'uxFlow' })
        if (!/^[a-z][a-z0-9_-]*$/.test(ev)) fail('MF-VAL-400', 'event tidak valid.', { field: 'uxFlow' })
        if (!to || !/^[A-Za-z0-9/_\-.{}:]+$/.test(to)) fail('MF-VAL-400', 'to_page tidak valid.', { field: 'uxFlow' })
        return { from_node: from, event: ev, to_page: to }
      })
      return { name, route, description, layoutJson, responsiveRulesJson, uxFlow }
    }

    const uiCheckRoute = (d: MockDomain, route: string, excludeId: string) => {
      if (!route) return
      if (d.uiPages.some((p) => p.route === route && p.id !== excludeId)) {
        fail('MF-DB-409', 'Route sudah digunakan di proyek ini.', { field: 'route' })
      }
    }

    const uiSpecObjectMock = (raw: unknown): string => uiJsonObjectMock(raw, 'specJson')

    const uiInteractionInputMock = (input: Record<string, unknown>) => {
      const event = trimText(input.event).toLowerCase()
      if (!/^[a-z][a-z0-9_-]*$/.test(event)) fail('MF-VAL-400', 'Event tidak valid.', { field: 'event' })
      const effectType = trimText(input.effectType).toLowerCase()
      if (!/^[a-z][a-z0-9_]*$/.test(effectType)) fail('MF-VAL-400', 'Effect type tidak valid.', { field: 'effectType' })
      const target = trimText(input.target)
      if (target.length > 300) fail('MF-VAL-400', 'Target terlalu panjang.', { field: 'target' })
      const specJson = uiSpecObjectMock(input.specJson)
      return { event, effectType, target, specJson }
    }

    interface MockUiParsedElement {
      el: Element
      key: string
      tag: string
      label: string
      parentIdx: number
      classes: string
      tailwind: string
    }

    const uiParseElements = (html: string): { doc: Document; elements: MockUiParsedElement[] } => {
      const doc = new DOMParser().parseFromString(html, 'text/html')
      const elements: MockUiParsedElement[] = []
      const walk = (parent: Element, parentIdx: number, skipped: boolean, inSvg: boolean) => {
        for (const child of Array.from(parent.children)) {
          const tag = child.tagName.toLowerCase()
          const excluded = UI_EXCLUDED_TAGS.has(tag)
          const skipNext = skipped || tag === 'template' || tag === 'noscript'
          let idx = parentIdx
          if (!skipped && !excluded && !inSvg) {
            const key = (child.getAttribute('data-myflow-id') || '').trim()
            const classes = (child.getAttribute('class') || '').trim().replace(/\s+/g, ' ')
            let tailwind = (child.getAttribute('data-mf-tailwind') || '').trim().replace(/\s+/g, ' ')
            if (!tailwind) tailwind = classes.split(' ').filter((tok) => /[-:]/.test(tok)).join(' ')
            let label = (child.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 160)
            if (!label) {
              for (const attr of ['aria-label', 'placeholder', 'alt', 'title', 'name', 'value']) {
                const v = (child.getAttribute(attr) || '').trim()
                if (v) {
                  label = v.replace(/\s+/g, ' ').slice(0, 160)
                  break
                }
              }
            }
            idx = elements.length
            elements.push({ el: child, key, tag, label, parentIdx, classes, tailwind })
          }
          walk(child, idx, skipNext, inSvg || tag === 'svg')
        }
      }
      walk(doc.body, -1, false, false)
      return { doc, elements }
    }

    const uiSavePageMock = (
      project: MockProject,
      d: MockDomain,
      page: MockUiPage,
      html: string,
      note: string,
      allowRemoveKeys: string[],
      opts: { restoreNodes?: MockUiNodeSnapshot[]; auditAction?: string } = {},
    ) => {
      if (html.length > 512 * 1024) fail('MF-VAL-400', 'HTML terlalu besar.', { field: 'html' })
      const { doc, elements } = uiParseElements(html)
      const explicitKeys = elements.filter((e) => e.key !== '').map((e) => e.key)
      const invalid: string[] = []
      for (const k of explicitKeys) {
        if (k.length > 64 || !UI_NODE_KEY_RE.test(k)) {
          if (!invalid.includes(k)) invalid.push(k)
        }
      }
      if (invalid.length > 0) fail('MF-VAL-NODE_ID_FORMAT', 'Format data-myflow-id tidak valid.', { nodeKeys: invalid })
      const dups: string[] = []
      const seenKeys = new Set<string>()
      for (const k of explicitKeys) {
        if (seenKeys.has(k) && !dups.includes(k)) dups.push(k)
        seenKeys.add(k)
      }
      if (dups.length > 0) fail('MF-VAL-NODE_ID_DUPLICATE', 'data-myflow-id duplikat dalam satu halaman.', { nodeKeys: dups })
      const foreign: string[] = []
      for (const pid of Object.keys(domain)) {
        const other = domain[pid]
        if (!other.uiNodes) continue
        for (const n of other.uiNodes) {
          if (explicitKeys.includes(n.nodeKey) && (pid !== project.id || n.pageId !== page.id) && !foreign.includes(n.nodeKey)) {
            foreign.push(n.nodeKey)
          }
        }
      }
      if (foreign.length > 0) fail('MF-VAL-NODE_ID_FOREIGN', 'data-myflow-id sudah dimiliki node proyek/halaman lain.', { nodeKeys: foreign })
      const pageNodes = d.uiNodes.filter((n) => n.pageId === page.id)
      const explicitSet = new Set(explicitKeys)
      const lost = pageNodes.filter((n) => !explicitSet.has(n.nodeKey)).map((n) => n.nodeKey)
      const allowSet = new Set(allowRemoveKeys)
      let removeKeys: string[]
      if (opts.restoreNodes) {
        removeKeys = lost
      } else {
        const unallowed = lost.filter((k) => !allowSet.has(k))
        if (unallowed.length > 0) {
          fail('MF-VAL-NODE_ID_LOST', 'ID node hilang dari HTML tanpa izin penghapusan eksplisit.', { nodeKeys: unallowed })
        }
        removeKeys = lost.filter((k) => allowSet.has(k))
      }
      const used = new Set<string>(d.uiNodes.map((n) => n.nodeKey))
      explicitKeys.forEach((k) => used.add(k))
      const nextSystemKey = (tag: string): string => {
        const clean = tag.toLowerCase().replace(/[^a-z0-9]/g, '').slice(0, 16) || 'el'
        const prefix = `page-${clean}-`
        let max = 0
        for (const k of used) {
          if (k.startsWith(prefix)) {
            const n = Number(k.slice(prefix.length))
            if (Number.isInteger(n) && n > max) max = n
          }
        }
        let n = max + 1
        let key = `${prefix}${String(n).padStart(2, '0')}`
        while (used.has(key)) {
          n += 1
          key = `${prefix}${String(n).padStart(2, '0')}`
        }
        used.add(key)
        return key
      }
      const assigned: string[] = []
      const finalKeys: string[] = []
      for (const el of elements) {
        let key = el.key
        if (!key) {
          key = nextSystemKey(el.tag)
          assigned.push(key)
          el.el.setAttribute('data-myflow-id', key)
        }
        finalKeys.push(key)
      }
      const finalHTML = '<!doctype html>\n' + doc.documentElement.outerHTML
      const now = nowIso()
      if (removeKeys.length > 0) {
        const removeIds = new Set(
          d.uiNodes.filter((n) => n.pageId === page.id && removeKeys.includes(n.nodeKey)).map((n) => n.id),
        )
        d.uiNodes = d.uiNodes.filter((n) => !removeIds.has(n.id))
        d.uiStates = d.uiStates.filter((s) => !removeIds.has(s.nodeId))
        d.uiInteractions = d.uiInteractions.filter((ix) => !removeIds.has(ix.nodeId))
        for (const n of d.uiNodes) {
          if (n.parentId && removeIds.has(n.parentId)) n.parentId = ''
        }
      }
      const newVersion = page.version + 1
      const keyToId = new Map<string, string>()
      const orderedNodes: MockUiNode[] = []
      elements.forEach((el, idx) => {
        const key = finalKeys[idx]
        const parentKey = el.parentIdx >= 0 ? finalKeys[el.parentIdx] : ''
        const parentId = parentKey ? keyToId.get(parentKey) || '' : ''
        let node = d.uiNodes.find((n) => n.pageId === page.id && n.nodeKey === key)
        if (node) {
          const changed =
            node.tag !== el.tag ||
            node.label !== el.label ||
            node.classes !== el.classes ||
            node.tailwindClasses !== el.tailwind ||
            node.parentId !== parentId
          node.tag = el.tag
          node.label = el.label
          node.classes = el.classes
          node.tailwindClasses = el.tailwind
          node.parentId = parentId
          node.parentKey = parentKey
          if (changed) {
            node.updatedAt = now
            node.lastChangedVersion = newVersion
          }
          if (opts.restoreNodes) {
            const snap = opts.restoreNodes.find((sn) => sn.nodeKey === key)
            if (snap) {
              node.specJson = snap.specJson || '{}'
              node.positionJson = snap.positionJson || '{}'
            }
          }
        } else {
          const snap = opts.restoreNodes?.find((sn) => sn.nodeKey === key)
          node = {
            id: nextId('uinode'),
            projectId: project.id,
            pageId: page.id,
            nodeKey: key,
            tag: el.tag,
            label: el.label,
            parentId,
            parentKey,
            classes: el.classes,
            tailwindClasses: el.tailwind,
            positionJson: snap?.positionJson || JSON.stringify({ index: idx }),
            specJson: snap?.specJson || '{}',
            createdAt: now,
            updatedAt: now,
            lastChangedVersion: newVersion,
          }
          d.uiNodes.push(node)
        }
        keyToId.set(key, node.id)
        orderedNodes.push(node)
      })
      const snapshots: MockUiNodeSnapshot[] = elements.map((el, idx) => {
        const node = orderedNodes[idx]
        return {
          nodeKey: finalKeys[idx],
          tag: el.tag,
          label: el.label,
          parentKey: el.parentIdx >= 0 ? finalKeys[el.parentIdx] : '',
          classes: el.classes,
          tailwindClasses: el.tailwind,
          positionJson: node.positionJson,
          specJson: node.specJson,
        }
      })
      page.html = finalHTML
      page.version = newVersion
      page.updatedAt = now
      if (!d.uiVersions[page.id]) d.uiVersions[page.id] = []
      d.uiVersions[page.id].push({
        id: nextId('uiver'),
        projectId: project.id,
        pageId: page.id,
        version: newVersion,
        html: finalHTML,
        nodes: snapshots,
        note,
        author: 'user',
        createdAt: now,
      })
      addActivity(project.id, opts.auditAction || 'ui.page.save')
      persist()
      return { page: clone(page), version: newVersion, html: finalHTML, assignedKeys: assigned }
    }

    const uiPreviewBridgeMock = (mode: string): string => `(function () {
  var SOURCE = 'myflow-canvas';
  var MODE = '${mode}';
  function send(type, payload) { try { parent.postMessage({ source: SOURCE, type: type, payload: payload }, '*'); } catch (e) {} }
  function closest(target, selector) { return target && target.closest ? target.closest(selector) : null; }
  document.addEventListener('click', function (ev) {
    if (MODE === 'inspect') {
      ev.preventDefault();
      ev.stopPropagation();
      var el = closest(ev.target, '[data-myflow-id]');
      if (!el) { return; }
      var target = ev.target;
      send('inspect', { id: el.getAttribute('data-myflow-id') || '', tag: target && target.tagName ? String(target.tagName).toLowerCase() : '', classes: target && target.getAttribute ? (target.getAttribute('class') || '') : '', tailwind: el.getAttribute('data-mf-tailwind') || '', tokens: '', x: typeof ev.clientX === 'number' ? ev.clientX : 0, y: typeof ev.clientY === 'number' ? ev.clientY : 0 });
      return;
    }
    var nav = closest(ev.target, 'a[href],[data-mf-navigate]');
    if (!nav) { return; }
    var raw = String(nav.getAttribute('data-mf-navigate') || nav.getAttribute('href') || '').trim();
    if (!raw || raw === '#' || (raw.charAt(0) === '#' && raw.charAt(1) !== '/')) { return; }
    if (/^(javascript|data|vbscript):/i.test(raw)) { return; }
    ev.preventDefault();
    send('navigate', { target: raw });
  }, true);
  document.addEventListener('submit', function (ev) {
    if (MODE === 'inspect') { ev.preventDefault(); ev.stopPropagation(); return; }
    var form = ev.target;
    var raw = String(form && form.getAttribute ? (form.getAttribute('data-mf-navigate') || form.getAttribute('action') || '') : '').trim();
    ev.preventDefault();
    if (!raw || raw === '#' || /^(javascript|data|vbscript):/i.test(raw)) { return; }
    send('navigate', { target: raw });
  }, true);
  window.addEventListener('error', function (e) { send('error', { message: String((e && e.message) || 'error') }); });
  var origError = console.error;
  console.error = function () { var parts = []; for (var i = 0; i < arguments.length; i++) { parts.push(String(arguments[i])); } send('console', { level: 'error', message: parts.join(' ') }); return origError.apply(console, arguments); };
  send('ready', { mode: MODE, nodes: document.querySelectorAll('[data-myflow-id]').length });
})();`

    const uiBuildPreviewMock = (project: MockProject, d: MockDomain, page: MockUiPage, modeRaw: string): string => {
      const mode = (modeRaw || 'preview').toLowerCase()
      if (mode !== 'preview' && mode !== 'inspect' && mode !== 'debug') {
        fail('MF-VAL-400', 'Mode kanvas tidak valid (preview|inspect|debug).', { field: 'mode' })
      }
      ensureDefaultTokens(project.id, d)
      const tokensCss = d.designTokens.map((tok) => `  ${cssVarNameMock(tok.tokenKey)}: ${cssValueMock(tok.value)};`).join('\n')
      const doc = new DOMParser().parseFromString(page.html, 'text/html')
      doc.querySelectorAll('base, meta[http-equiv]').forEach((el) => el.remove())
      const headHtml = doc.head.innerHTML
      const bodyHtml = doc.body.innerHTML
      const preamble = `<!doctype html>\n<html lang="id">\n<head>\n<meta charset="utf-8">\n<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'">\n<style>\n:root{\n${tokensCss}\n}\n</style>\n`
      if (mode === 'debug') {
        // Runtime error/console/highlight disuntikkan frontend (lib/canvasRuntime.ts) di penanda ini.
        return `${preamble}<!--myflow-canvas-runtime-->\n${headHtml}\n</head>\n<body>\n${bodyHtml}\n</body>\n</html>\n`
      }
      return `${preamble}${headHtml}\n</head>\n<body>\n${bodyHtml}\n<script>\n${uiPreviewBridgeMock(mode)}\n</script>\n</body>\n</html>\n`
    }

    const debugLogFor = (d: MockDomain, id: string): MockDebugLog => {
      const log = d.debugLogs.find((l) => l.id === id)
      if (!log) fail('MF-DB-404', 'Log error tidak ditemukan.')
      return log
    }

    const debugSaveMock = (project: MockProject, d: MockDomain, input: Record<string, unknown>): MockDebugLog => {
      const severity = (trimText(input.severity) || 'error').toLowerCase()
      if (!['error', 'warning', 'info'].includes(severity)) {
        fail('MF-VAL-400', 'Severity harus error, warning, atau info.', { field: 'severity' })
      }
      const source = (trimText(input.source) || 'canvas').toLowerCase()
      if (!['canvas', 'backend', 'ai', 'api', 'test', 'app'].includes(source)) {
        fail('MF-VAL-400', 'Source tidak valid.', { field: 'source' })
      }
      const message = trimText(input.message)
      if (!message) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'message' })
      if (message.length > 4000) fail('MF-VAL-400', 'Isian maksimal 4000 karakter.', { field: 'message' })
      const stackTrace = trimText(input.stackTrace)
      if (stackTrace.length > 20000) fail('MF-VAL-400', 'Isian terlalu panjang.', { field: 'stackTrace' })
      let metaJson = '{}'
      const rawMeta = trimText(input.metaJson)
      if (rawMeta) {
        try {
          const parsed = JSON.parse(rawMeta)
          if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('bukan objek')
          metaJson = JSON.stringify(parsed)
        } catch {
          fail('MF-VAL-400', 'Isian harus berupa objek JSON yang valid.', { field: 'metaJson' })
        }
      }
      const pageId = trimText(input.pageId)
      if (pageId && !d.uiPages.some((p) => p.id === pageId)) {
        fail('MF-VAL-400', 'Halaman tidak ditemukan di proyek.', { field: 'pageId' })
      }
      const nodeKey = trimText(input.nodeKey)
      if (nodeKey && !d.uiNodes.some((n) => n.nodeKey === nodeKey)) {
        fail('MF-VAL-400', 'Node tidak ditemukan di proyek.', { field: 'nodeKey' })
      }
      const taskId = trimText(input.taskId)
      const now = nowIso()
      const cutoff = new Date(Date.now() - 3600 * 1000).toISOString()
      const existing = d.debugLogs.find(
        (l) =>
          l.resolutionStatus === 'open' &&
          l.pageId === pageId &&
          l.nodeKey === nodeKey &&
          l.message === message &&
          l.severity === severity &&
          l.source === source &&
          l.updatedAt >= cutoff,
      )
      if (existing) {
        existing.occurrences += 1
        existing.updatedAt = now
        if (stackTrace) existing.stackTrace = stackTrace
        if (metaJson !== '{}') existing.metaJson = metaJson
        persist()
        return existing
      }
      const log: MockDebugLog = {
        id: nextId('dbg'),
        projectId: project.id,
        pageId,
        nodeKey,
        taskId,
        severity,
        source,
        message,
        stackTrace,
        metaJson,
        resolutionStatus: 'open',
        occurrences: 1,
        createdAt: now,
        updatedAt: now,
        resolvedAt: '',
      }
      d.debugLogs.unshift(log)
      persist()
      return log
    }

    // --- Backend Wiring: endpoint, bindings, skema, validasi & tester (sesi 11) ---
    const backendNodeFor = (d: MockDomain, nodeId: string): { node: MockUiNode; page: MockUiPage | null } => {
      const node = d.uiNodes.find((n) => n.id === nodeId)
      if (!node) fail('MF-VAL-400', 'Node tidak ditemukan di proyek.', { field: 'nodeId' })
      const page = d.uiPages.find((pg) => pg.id === node.pageId) ?? null
      return { node, page }
    }
    const bindingViewMock = (d: MockDomain, b: MockBackendBinding): Record<string, unknown> => {
      const node = d.uiNodes.find((n) => n.id === b.nodeId) ?? null
      const page = node ? d.uiPages.find((pg) => pg.id === node.pageId) ?? null : null
      const ep = b.endpointId ? d.apiEndpoints.find((e) => e.id === b.endpointId) ?? null : null
      return {
        ...clone(b),
        nodeKey: node?.nodeKey ?? '',
        nodeTag: node?.tag ?? '',
        nodeLabel: node?.label ?? '',
        pageId: node?.pageId ?? '',
        pageName: page?.name ?? '',
        endpointMethod: ep?.method ?? '',
        endpointRoute: ep?.route ?? '',
        endpointStatus: ep?.status ?? '',
      }
    }
    const normalizeSchemaMock = (raw: unknown, field: string): string => {
      const v = trimText(raw)
      if (!v) return '{}'
      let parsed: unknown
      try {
        parsed = JSON.parse(v)
      } catch {
        fail('MF-VAL-400', 'Skema JSON tidak valid: JSON tidak dapat dibaca.', { field })
      }
      if (typeof parsed === 'boolean') return JSON.stringify(parsed)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        fail('MF-VAL-400', 'Skema JSON harus berupa objek atau boolean.', { field })
      }
      const obj = parsed as Record<string, unknown>
      if ('type' in obj) {
        const ty = obj.type
        const allowed = ['string', 'number', 'integer', 'boolean', 'object', 'array', 'null']
        if (typeof ty === 'string' && !allowed.includes(ty)) {
          fail('MF-VAL-400', 'Skema JSON tidak valid: tipe tidak dikenal.', { field })
        }
        if (Array.isArray(ty) && ty.some((t) => typeof t !== 'string' || !allowed.includes(t as string))) {
          fail('MF-VAL-400', 'Skema JSON tidak valid: tipe tidak dikenal.', { field })
        }
      }
      return JSON.stringify(obj)
    }
    const endpointPayloadMock = (input: Record<string, unknown>) => {
      const method = trimText(input.method).toUpperCase()
      if (!['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].includes(method)) {
        fail('MF-VAL-400', 'Method harus GET, POST, PUT, PATCH, atau DELETE.', { field: 'method' })
      }
      const route = trimText(input.route)
      if (!route || !/^\/[A-Za-z0-9/_\-.{}:]*$/.test(route)) {
        fail('MF-VAL-400', 'Route tidak valid.', { field: 'route' })
      }
      const status = (trimText(input.status) || 'draft').toLowerCase()
      if (!['draft', 'locked'].includes(status)) {
        fail('MF-VAL-400', 'Status harus draft atau locked.', { field: 'status' })
      }
      let authRulesJson = '{}'
      const rawAuth = trimText(input.authRulesJson)
      if (rawAuth) {
        try {
          const parsed = JSON.parse(rawAuth)
          if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('bukan objek')
          authRulesJson = JSON.stringify(parsed)
        } catch {
          fail('MF-VAL-400', 'Auth rules harus berupa objek JSON.', { field: 'authRulesJson' })
        }
      }
      return {
        method,
        route,
        summary: trimText(input.summary),
        description: trimText(input.description),
        authRulesJson,
        status,
      }
    }
    const dbMappingPayloadMock = (d: MockDomain, raw: unknown): string => {
      const v = trimText(raw)
      if (!v) return '{}'
      let parsed: Record<string, unknown>
      try {
        const p = JSON.parse(v)
        if (!p || typeof p !== 'object' || Array.isArray(p)) throw new Error('x')
        parsed = p as Record<string, unknown>
      } catch {
        fail('MF-VAL-400', 'Format database mapping tidak valid.', { field: 'dbMappingJson' })
      }
      const table = trimText(parsed.table)
      const colsRaw = Array.isArray(parsed.columns) ? (parsed.columns as Array<Record<string, unknown>>) : []
      if (!table) {
        if (colsRaw.length > 0) fail('MF-VAL-400', 'table wajib diisi bila columns diisi.', { field: 'dbMappingJson' })
        return '{}'
      }
      const schema = d.dbSchemas.find((sc) => sc.tableName.toLowerCase() === table.toLowerCase())
      if (!schema) {
        fail('MF-VAL-400', `Tabel '${table}' tidak ditemukan di skema database.`, { field: 'dbMappingJson' })
      }
      const cols = colsRaw.map((c) => {
        const name = trimText(c.name)
        const col = schema.columns.find((x) => x.name.toLowerCase() === name.toLowerCase())
        if (!col) {
          fail('MF-VAL-400', `Kolom '${name}' tidak ditemukan pada tabel '${schema.tableName}'.`, { field: 'dbMappingJson' })
        }
        if (trimText(c.type) && trimText(c.type) !== col.dataType) {
          fail('MF-VAL-400', `Tipe kolom '${name}' tidak sesuai skema.`, { field: 'dbMappingJson' })
        }
        return { name: col.name, type: col.dataType, nullable: col.nullable, locked: col.locked }
      })
      return JSON.stringify({ table: schema.tableName, columns: cols })
    }
    const bindingPayloadMock = (d: MockDomain, input: Record<string, unknown>) => {
      const nodeId = trimText(input.nodeId)
      if (!nodeId) fail('MF-VAL-400', 'Node wajib dipilih.', { field: 'nodeId' })
      backendNodeFor(d, nodeId)
      const endpointId = trimText(input.endpointId)
      if (endpointId && !d.apiEndpoints.some((e) => e.id === endpointId)) {
        fail('MF-VAL-400', 'Endpoint tidak ditemukan di proyek.', { field: 'endpointId' })
      }
      const requestSchemaJson = normalizeSchemaMock(input.requestSchemaJson, 'requestSchemaJson')
      const responseSchemaJson = normalizeSchemaMock(input.responseSchemaJson, 'responseSchemaJson')
      const dbMappingJson = dbMappingPayloadMock(d, input.dbMappingJson)
      let validationJson = '[]'
      const rawVal = trimText(input.validationJson)
      if (rawVal) {
        try {
          const p = JSON.parse(rawVal)
          if (!Array.isArray(p)) throw new Error('bukan array')
          validationJson = JSON.stringify(p)
        } catch {
          fail('MF-VAL-400', 'Validation JSON harus berupa array JSON.', { field: 'validationJson' })
        }
      }
      let errorHandlingJson = '{}'
      const rawErr = trimText(input.errorHandlingJson)
      if (rawErr) {
        try {
          const p = JSON.parse(rawErr)
          if (!p || typeof p !== 'object' || Array.isArray(p)) throw new Error('bukan objek')
          errorHandlingJson = JSON.stringify(p)
        } catch {
          fail('MF-VAL-400', 'Error handling harus berupa objek JSON.', { field: 'errorHandlingJson' })
        }
      }
      const status = (trimText(input.status) || 'draft').toLowerCase()
      if (!['draft', 'locked'].includes(status)) {
        fail('MF-VAL-400', 'Status harus draft atau locked.', { field: 'status' })
      }
      return {
        nodeId,
        endpointId,
        requestSchemaJson,
        responseSchemaJson,
        dbMappingJson,
        validationJson,
        errorHandlingJson,
        status,
      }
    }
    const allowlistOriginMock = (u: URL): string => {
      const scheme = u.protocol.replace(':', '').toLowerCase()
      let host = u.hostname.toLowerCase()
      if (host.includes(':')) host = `[${host}]`
      return `${scheme}://${host}${u.port ? ':' + u.port : ''}`
    }
    const originAllowedMock = (d: MockDomain, u: URL): boolean => {
      const scheme = u.protocol.replace(':', '').toLowerCase()
      const host = u.hostname.toLowerCase()
      const port = u.port
      return (d.endpointAllowlist ?? []).some((raw) => {
        try {
          const e = new URL(raw)
          const es = e.protocol.replace(':', '').toLowerCase()
          if (es !== scheme || e.hostname.toLowerCase() !== host) return false
          return !e.port || e.port === port
        } catch {
          return false
        }
      })
    }

    // --- AI providers & models (sesi 12) ---
    const AI_KINDS = ['openai', 'anthropic', 'deepseek', 'openrouter', 'ollama', 'openai_compatible']
    const blankHealth = (): MockAiHealth => ({ ok: false, message: '', latencyMs: 0, testedAt: '' })
    const publicAiProvider = (p: MockAiProvider) => ({
      id: p.id,
      kind: p.kind,
      name: p.name,
      baseUrl: p.baseUrl,
      hasKey: p.hasKey,
      extra: clone(p.extra),
      health: clone(p.health),
      lastTestedAt: p.lastTestedAt,
      createdAt: p.createdAt,
      updatedAt: p.updatedAt,
    })
    const emptyAiModel = (): MockAiModel => ({
      id: '',
      providerId: '',
      modelId: '',
      displayName: '',
      contextBudget: 16000,
      maxOutputTokens: 4096,
      supportsJsonSchema: false,
      cost: {},
      createdAt: '',
      updatedAt: '',
    })
    const projectSettingsFor = (projectId: string): Record<string, string> => {
      if (!projectSettings[projectId]) projectSettings[projectId] = {}
      return projectSettings[projectId]
    }
    const validateAiProviderInput = (raw: unknown) => {
      const input = (raw ?? {}) as Record<string, unknown>
      const kind = trimText(typeof input.kind === 'string' ? input.kind : '').toLowerCase()
      if (!AI_KINDS.includes(kind)) fail('MF-AI-CONFIG', `Jenis provider AI tidak dikenal: ${kind}`, { field: 'kind' })
      const name = trimText(typeof input.name === 'string' ? input.name : '')
      if (!name) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'name' })
      const baseUrl = trimText(typeof input.baseUrl === 'string' ? input.baseUrl : '')
      if (kind === 'openai_compatible' && !baseUrl) {
        fail('MF-AI-CONFIG', 'Base URL wajib diisi untuk provider OpenAI-compatible.', { field: 'baseUrl' })
      }
      if (baseUrl) {
        let parsed: URL | null = null
        try {
          parsed = new URL(baseUrl)
        } catch {
          parsed = null
        }
        if (
          !parsed ||
          (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') ||
          parsed.username ||
          parsed.password ||
          parsed.search ||
          parsed.hash
        ) {
          fail('MF-AI-CONFIG', 'Base URL provider harus berupa URL http atau https yang valid.', { field: 'baseUrl' })
        }
      }
      const apiKey = trimText(typeof input.apiKey === 'string' ? input.apiKey : '')
      const clearKey = input.clearKey === true
      if (apiKey && clearKey) {
        fail('MF-VAL-400', 'Isi API key baru atau kosongkan key tersimpan, tidak keduanya.', { field: 'apiKey' })
      }
      const extra = input.extra && typeof input.extra === 'object' && !Array.isArray(input.extra)
        ? clone(input.extra as Record<string, unknown>)
        : {}
      return { kind, name, baseUrl, apiKey, clearKey, extra }
    }
    const validateAiModelInput = (raw: unknown) => {
      const input = (raw ?? {}) as Record<string, unknown>
      const providerId = trimText(typeof input.providerId === 'string' ? input.providerId : '')
      if (!providerId) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'providerId' })
      if (!aiProviders.some((p) => p.id === providerId)) fail('MF-DB-404', 'Provider AI tidak ditemukan.')
      const modelId = trimText(typeof input.modelId === 'string' ? input.modelId : '')
      if (!modelId) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'modelId' })
      const displayName = trimText(typeof input.displayName === 'string' ? input.displayName : '') || modelId
      const rawBudget = Number(input.contextBudget ?? 0)
      const contextBudget = rawBudget === 0 ? 16000 : rawBudget
      if (!Number.isFinite(contextBudget) || contextBudget < 0) {
        fail('MF-VAL-400', 'Context budget harus di antara 1 dan 2.000.000.', { field: 'contextBudget' })
      }
      const rawOutput = Number(input.maxOutputTokens ?? 0)
      const maxOutputTokens = rawOutput === 0 ? 4096 : rawOutput
      if (!Number.isFinite(maxOutputTokens) || maxOutputTokens < 0) {
        fail('MF-VAL-400', 'Max output tokens harus di antara 1 dan 1.000.000.', { field: 'maxOutputTokens' })
      }
      const supportsJsonSchema = input.supportsJsonSchema === true
      const cost = input.cost && typeof input.cost === 'object' && !Array.isArray(input.cost)
        ? clone(input.cost as Record<string, unknown>)
        : {}
      return { providerId, modelId, displayName, contextBudget, maxOutputTokens, supportsJsonSchema, cost }
    }

    const isSafeCommandMock = (command: string): boolean => {
      const cmd = command.trim()
      if (!cmd) return false
      for (let i = 0; i < cmd.length; i++) {
        const code = cmd.charCodeAt(i)
        if (code < 0x20 || code === 0x7f) return false
      }
      return !/[;&|<>`$(){}%^]/.test(cmd)
    }
    const normalizeAllowlistMock = (raw: unknown): string[] => {
      if (!Array.isArray(raw)) fail('MF-VAL-400', 'Allowlist harus array.', { field: 'allowlist' })
      const entries = raw as unknown[]
      if (entries.length > 100) {
        fail('MF-VAL-400', 'Allowlist terminal maksimal 100 entri.', { field: 'allowlist' })
      }
      const out: string[] = []
      const seen = new Set<string>()
      for (let i = 0; i < entries.length; i++) {
        const item = entries[i]
        if (typeof item !== 'string' || item.trim() === '') {
          fail('MF-VAL-400', 'Entri allowlist tidak boleh kosong.', { field: 'allowlist', index: i })
        }
        let entry = (item as string).trim()
        if (entry.length > 200) {
          fail('MF-VAL-400', 'Entri allowlist terlalu panjang (maks 200 karakter).', { field: 'allowlist', index: i })
        }
        if (/[\x00-\x1f\x7f]/.test(entry)) {
          fail('MF-VAL-400', 'Entri allowlist tidak boleh memuat baris baru atau karakter kontrol.', { field: 'allowlist', index: i })
        }
        if (entry.includes('*')) {
          if (!entry.endsWith(':*')) {
            fail('MF-VAL-400', "Wildcard hanya didukung sebagai akhiran ':*' (contoh: npm test:*).", { field: 'allowlist', index: i })
          }
          const prefix = entry.slice(0, -2).trim()
          if (!prefix || prefix.includes('*') || !isSafeCommandMock(prefix)) {
            fail('MF-VAL-400', 'Prefix allowlist memuat karakter yang tidak diizinkan.', { field: 'allowlist', index: i })
          }
          entry = prefix + ':*'
        } else if (!isSafeCommandMock(entry)) {
          fail('MF-VAL-400', 'Perintah allowlist memuat karakter shell yang tidak diizinkan (&&, ;, |, >, <, $, backtick, dll.).', { field: 'allowlist', index: i })
        }
        if (seen.has(entry)) continue
        seen.add(entry)
        out.push(entry)
      }
      return out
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
        ensureDefaultTokens(id, domain[id])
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

      // --- Backend Wiring: endpoint, bindings, skema, rules & tester (sesi 11) ---
      ProjectAllowlistGet: async (projectId: string) => {
        const p = findProject(projectId)
        return clone(domainFor(p).endpointAllowlist ?? ['http://localhost', 'http://127.0.0.1'])
      },
      ProjectAllowlistUpdate: async (projectId: string, allowlist: string[]) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        if (!Array.isArray(allowlist)) fail('MF-VAL-400', 'Allowlist harus array.', { field: 'allowlist' })
        const seen = new Set<string>()
        const out: string[] = []
        for (const raw of allowlist) {
          const v = trimText(raw)
          if (!v || v.includes('*') || /[\s]/.test(v)) {
            fail('MF-VAL-400', 'Entri allowlist tidak valid.', { field: 'allowlist' })
          }
          let u: URL
          try {
            u = new URL(v)
          } catch {
            fail('MF-VAL-400', 'Entri allowlist tidak valid: URL tidak valid.', { field: 'allowlist' })
          }
          const scheme = u.protocol.replace(':', '').toLowerCase()
          if (scheme !== 'http' && scheme !== 'https') {
            fail('MF-VAL-400', 'Entri allowlist harus http atau https.', { field: 'allowlist' })
          }
          if (u.username || u.password || (u.pathname && u.pathname !== '/') || u.search || u.hash) {
            fail('MF-VAL-400', 'Entri allowlist harus berupa origin tanpa path/query.', { field: 'allowlist' })
          }
          const norm = allowlistOriginMock(u)
          if (!seen.has(norm)) {
            seen.add(norm)
            out.push(norm)
          }
        }
        d.endpointAllowlist = out
        addActivity(p.id, 'backend.allowlist.update')
        persist()
        return clone(out)
      },
      ApiEndpointsList: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        return clone([...d.apiEndpoints].sort((a, b) => a.method.localeCompare(b.method) || a.route.localeCompare(b.route)))
      },
      ApiEndpointsCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const data = endpointPayloadMock(input ?? {})
        if (d.apiEndpoints.some((e) => e.method === data.method && e.route === data.route)) {
          fail('MF-DB-409', 'Method dan route sudah digunakan di proyek ini.', { field: 'route' })
        }
        const now = nowIso()
        const ep: MockEndpoint = {
          id: nextId('apiendpoint'),
          projectId: p.id,
          ...data,
          version: 1,
          createdAt: now,
          updatedAt: now,
        }
        d.apiEndpoints.push(ep)
        addActivity(p.id, 'backend.endpoint.create')
        persist()
        return clone(ep)
      },
      ApiEndpointsUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const ep = d.apiEndpoints.find((e) => e.id === id)
        if (!ep) fail('MF-DB-404', 'Endpoint tidak ditemukan.')
        if (ep.status === 'locked') {
          fail('MF-VAL-400', 'Endpoint dalam status terkunci. Buka kunci secara eksplisit terlebih dahulu.', {
            field: 'status',
          })
        }
        const data = endpointPayloadMock(input ?? {})
        if (d.apiEndpoints.some((e) => e.id !== id && e.method === data.method && e.route === data.route)) {
          fail('MF-DB-409', 'Method dan route sudah digunakan di proyek ini.', { field: 'route' })
        }
        ep.method = data.method
        ep.route = data.route
        ep.summary = data.summary
        ep.description = data.description
        ep.authRulesJson = data.authRulesJson
        ep.status = data.status
        ep.version += 1
        ep.updatedAt = nowIso()
        addActivity(p.id, 'backend.endpoint.update')
        persist()
        return clone(ep)
      },
      ApiEndpointsDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const ep = d.apiEndpoints.find((e) => e.id === id)
        if (!ep) fail('MF-DB-404', 'Endpoint tidak ditemukan.')
        if (ep.status === 'locked') {
          fail('MF-VAL-400', 'Endpoint dalam status terkunci. Buka kunci secara eksplisit terlebih dahulu.', {
            field: 'status',
          })
        }
        d.apiEndpoints = d.apiEndpoints.filter((e) => e.id !== id)
        for (const b of d.backendBindings) {
          if (b.endpointId === id) b.endpointId = ''
        }
        addActivity(p.id, 'backend.endpoint.delete')
        persist()
      },
      ApiEndpointsUnlock: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const ep = d.apiEndpoints.find((e) => e.id === id)
        if (!ep) fail('MF-DB-404', 'Endpoint tidak ditemukan.')
        if (ep.status === 'locked') {
          ep.status = 'draft'
          ep.updatedAt = nowIso()
          addActivity(p.id, 'backend.endpoint.unlock')
          persist()
        }
        return clone(ep)
      },
      DatabaseSchemaList: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        return clone([...d.dbSchemas].sort((a, b) => a.tableName.localeCompare(b.tableName)))
      },
      DatabaseSchemaSave: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const id = trimText(input.id)
        const tableName = trimText(input.tableName)
        if (!tableName || !/^[A-Za-z_][A-Za-z0-9_]*$/.test(tableName)) {
          fail('MF-VAL-400', 'Nama tabel tidak valid.', { field: 'tableName' })
        }
        if (d.dbSchemas.some((s) => s.id !== id && s.tableName.toLowerCase() === tableName.toLowerCase())) {
          fail('MF-DB-409', 'Nama tabel sudah digunakan di proyek ini.', { field: 'tableName' })
        }
        const colsIn = Array.isArray(input.columns) ? (input.columns as Array<Record<string, unknown>>) : []
        const now = nowIso()
        const existing = id ? d.dbSchemas.find((s) => s.id === id) : null
        if (id && !existing) fail('MF-DB-404', 'Skema database tidak ditemukan.')
        if (existing) {
          for (const old of existing.columns) {
            if (!old.locked) continue
            const ci = colsIn.find((c) => trimText(c.name).toLowerCase() === old.name.toLowerCase())
            if (
              !ci ||
              !ci.locked ||
              trimText(ci.name) !== old.name ||
              trimText(ci.dataType) !== old.dataType ||
              Boolean(ci.nullable) !== old.nullable ||
              trimText(ci.notes) !== old.notes
            ) {
              fail('MF-VAL-400', `Kolom '${old.name}' terkunci dan tidak dapat diubah atau dihapus.`, {
                field: 'columns',
                column: old.name,
              })
            }
          }
        }
        const newCols: MockSchemaColumn[] = []
        const seen = new Set<string>()
        colsIn.forEach((c, idx) => {
          const name = trimText(c.name)
          if (!name || !/^[A-Za-z_][A-Za-z0-9_]*$/.test(name)) {
            fail('MF-VAL-400', 'Nama kolom tidak valid.', { field: 'columns', index: idx })
          }
          if (seen.has(name.toLowerCase())) fail('MF-VAL-400', 'Nama kolom duplikat.', { field: 'columns', index: idx })
          seen.add(name.toLowerCase())
          const dataType = trimText(c.dataType) || 'TEXT'
          const old = existing?.columns.find((x) => x.name.toLowerCase() === name.toLowerCase())
          newCols.push({
            id: old?.id ?? nextId('dbcol'),
            schemaId: existing?.id ?? '',
            name,
            dataType,
            nullable: Boolean(c.nullable),
            locked: Boolean(c.locked),
            notes: trimText(c.notes),
            position: idx,
            createdAt: old?.createdAt ?? now,
            updatedAt: now,
          })
        })
        if (existing) {
          existing.tableName = tableName
          existing.description = trimText(input.description)
          existing.columns = newCols.map((c) => ({ ...c, schemaId: existing.id }))
          existing.updatedAt = now
          addActivity(p.id, 'backend.schema.update')
          persist()
          return clone(existing)
        }
        const schemaId = nextId('dbschema')
        const schema: MockDbSchema = {
          id: schemaId,
          projectId: p.id,
          tableName,
          description: trimText(input.description),
          columns: newCols.map((c) => ({ ...c, schemaId })),
          createdAt: now,
          updatedAt: now,
        }
        d.dbSchemas.push(schema)
        addActivity(p.id, 'backend.schema.create')
        persist()
        return clone(schema)
      },
      DatabaseSchemaDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const schema = d.dbSchemas.find((s) => s.id === id)
        if (!schema) fail('MF-DB-404', 'Skema database tidak ditemukan.')
        const referenced = d.backendBindings.some((b) => {
          try {
            const m = JSON.parse(b.dbMappingJson) as { table?: string }
            return m && typeof m.table === 'string' && m.table.toLowerCase() === schema.tableName.toLowerCase()
          } catch {
            return false
          }
        })
        if (referenced) fail('MF-DB-409', 'Tabel masih direferensikan oleh binding backend.', { field: 'tableName' })
        d.dbSchemas = d.dbSchemas.filter((s) => s.id !== id)
        addActivity(p.id, 'backend.schema.delete')
        persist()
      },
      BackendBindingsList: async (projectId: string, nodeId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const filterNode = trimText(nodeId)
        return clone(
          d.backendBindings
            .filter((b) => !filterNode || b.nodeId === filterNode)
            .map((b) => bindingViewMock(d, b)),
        )
      },
      BackendBindingsCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const data = bindingPayloadMock(d, input ?? {})
        const now = nowIso()
        const b: MockBackendBinding = {
          id: nextId('backendbinding'),
          projectId: p.id,
          ...data,
          version: 1,
          createdAt: now,
          updatedAt: now,
        }
        d.backendBindings.push(b)
        addActivity(p.id, 'backend.binding.create')
        persist()
        return clone(bindingViewMock(d, b))
      },
      BackendBindingsUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const b = d.backendBindings.find((x) => x.id === id)
        if (!b) fail('MF-DB-404', 'Binding backend tidak ditemukan.')
        if (b.status === 'locked') {
          fail('MF-VAL-400', 'Binding dalam status terkunci. Buka kunci secara eksplisit terlebih dahulu.', {
            field: 'status',
          })
        }
        const data = bindingPayloadMock(d, input ?? {})
        Object.assign(b, data)
        b.version += 1
        b.updatedAt = nowIso()
        addActivity(p.id, 'backend.binding.update')
        persist()
        return clone(bindingViewMock(d, b))
      },
      BackendBindingsDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const b = d.backendBindings.find((x) => x.id === id)
        if (!b) fail('MF-DB-404', 'Binding backend tidak ditemukan.')
        if (b.status === 'locked') {
          fail('MF-VAL-400', 'Binding dalam status terkunci. Buka kunci secara eksplisit terlebih dahulu.', {
            field: 'status',
          })
        }
        d.backendBindings = d.backendBindings.filter((x) => x.id !== id)
        d.validationRules = d.validationRules.filter((r) => r.bindingId !== id)
        d.responseSchemas = d.responseSchemas.filter((r) => r.bindingId !== id)
        addActivity(p.id, 'backend.binding.delete')
        persist()
      },
      BackendBindingsUnlock: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const b = d.backendBindings.find((x) => x.id === id)
        if (!b) fail('MF-DB-404', 'Binding backend tidak ditemukan.')
        if (b.status === 'locked') {
          b.status = 'draft'
          b.updatedAt = nowIso()
          addActivity(p.id, 'backend.binding.unlock')
          persist()
        }
        return clone(bindingViewMock(d, b))
      },
      BackendBindingGet: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const b = d.backendBindings.find((x) => x.id === id)
        if (!b) fail('MF-DB-404', 'Binding backend tidak ditemukan.')
        return clone({
          binding: bindingViewMock(d, b),
          validationRules: d.validationRules.filter((r) => r.bindingId === id),
          responseSchemas: d.responseSchemas.filter((r) => r.bindingId === id),
        })
      },
      ValidationRulesList: async (projectId: string, bindingId: string, endpointId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const fb = trimText(bindingId)
        const fe = trimText(endpointId)
        return clone(
          d.validationRules.filter(
            (r) => (!fb || r.bindingId === fb) && (!fe || r.endpointId === fe),
          ),
        )
      },
      ValidationRulesSave: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const id = trimText(input.id)
        const bindingId = trimText(input.bindingId)
        const endpointId = trimText(input.endpointId)
        if (!bindingId && !endpointId) {
          fail('MF-VAL-400', 'Aturan validasi harus terkait binding atau endpoint.', { field: 'bindingId' })
        }
        if (bindingId && !d.backendBindings.some((b) => b.id === bindingId)) {
          fail('MF-VAL-400', 'Binding tidak ditemukan di proyek.', { field: 'bindingId' })
        }
        if (endpointId && !d.apiEndpoints.some((e) => e.id === endpointId)) {
          fail('MF-VAL-400', 'Endpoint tidak ditemukan di proyek.', { field: 'endpointId' })
        }
        const field = trimText(input.field)
        if (!field) fail('MF-VAL-400', 'Field wajib diisi.', { field: 'field' })
        const rule = trimText(input.rule).toLowerCase()
        if (!['required', 'string', 'numeric', 'integer', 'min', 'max', 'regex', 'enum'].includes(rule)) {
          fail('MF-VAL-400', 'Rule tidak valid.', { field: 'rule' })
        }
        const now = nowIso()
        if (id) {
          const cur = d.validationRules.find((r) => r.id === id)
          if (!cur) fail('MF-DB-404', 'Aturan validasi tidak ditemukan.')
          cur.bindingId = bindingId
          cur.endpointId = endpointId
          cur.field = field
          cur.rule = rule
          cur.value = trimText(input.value)
          cur.message = trimText(input.message)
          cur.updatedAt = now
          addActivity(p.id, 'backend.rule.update')
          persist()
          return clone(cur)
        }
        const ruleObj: MockValidationRule = {
          id: nextId('validationrule'),
          projectId: p.id,
          bindingId,
          endpointId,
          field,
          rule,
          value: trimText(input.value),
          message: trimText(input.message),
          createdAt: now,
          updatedAt: now,
        }
        d.validationRules.push(ruleObj)
        addActivity(p.id, 'backend.rule.create')
        persist()
        return clone(ruleObj)
      },
      ValidationRulesDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        if (!d.validationRules.some((r) => r.id === id)) fail('MF-DB-404', 'Aturan validasi tidak ditemukan.')
        d.validationRules = d.validationRules.filter((r) => r.id !== id)
        addActivity(p.id, 'backend.rule.delete')
        persist()
      },
      ResponseSchemasList: async (projectId: string, bindingId: string, endpointId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const fb = trimText(bindingId)
        const fe = trimText(endpointId)
        return clone(
          d.responseSchemas.filter((r) => (!fb || r.bindingId === fb) && (!fe || r.endpointId === fe)),
        )
      },
      ResponseSchemasSave: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const id = trimText(input.id)
        const bindingId = trimText(input.bindingId)
        const endpointId = trimText(input.endpointId)
        if (!bindingId && !endpointId) {
          fail('MF-VAL-400', 'Response schema harus terkait binding atau endpoint.', { field: 'bindingId' })
        }
        const name = trimText(input.name)
        if (!name) fail('MF-VAL-400', 'Nama wajib diisi.', { field: 'name' })
        const schemaJson = normalizeSchemaMock(input.schemaJson, 'schemaJson')
        const now = nowIso()
        if (id) {
          const cur = d.responseSchemas.find((r) => r.id === id)
          if (!cur) fail('MF-DB-404', 'Response schema tidak ditemukan.')
          cur.bindingId = bindingId
          cur.endpointId = endpointId
          cur.name = name
          cur.schemaJson = schemaJson
          cur.updatedAt = now
          persist()
          return clone(cur)
        }
        const rs: MockResponseSchema = {
          id: nextId('responseschema'),
          projectId: p.id,
          endpointId,
          bindingId,
          name,
          schemaJson,
          createdAt: now,
          updatedAt: now,
        }
        d.responseSchemas.push(rs)
        persist()
        return clone(rs)
      },
      ResponseSchemasDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        if (!d.responseSchemas.some((r) => r.id === id)) fail('MF-DB-404', 'Response schema tidak ditemukan.')
        d.responseSchemas = d.responseSchemas.filter((r) => r.id !== id)
        persist()
      },
      EndpointTest: async (projectId: string, request: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const method = trimText(request.method).toUpperCase() || 'GET'
        if (!['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].includes(method)) {
          fail('MF-VAL-400', 'Method tidak valid.', { field: 'method' })
        }
        const rawUrl = trimText(request.url)
        let u: URL
        try {
          u = new URL(rawUrl)
        } catch {
          fail('MF-VAL-400', 'URL tidak valid.', { field: 'url' })
        }
        if (!['http:', 'https:'].includes(u.protocol)) {
          fail('MF-VAL-400', 'URL harus memakai http atau https.', { field: 'url' })
        }
        if (!originAllowedMock(d, u)) {
          fail('MF-PERM-NETWORK', 'Target tidak diizinkan allowlist endpoint tester.', {
            origin: allowlistOriginMock(u),
          })
        }
        const bindingId = trimText(request.bindingId)
        let binding: MockBackendBinding | null = null
        if (bindingId) {
          binding = d.backendBindings.find((b) => b.id === bindingId) ?? null
          if (!binding) fail('MF-VAL-400', 'Binding tidak ditemukan di proyek.', { field: 'bindingId' })
        }
        const failing = u.pathname.includes('gagal') || u.pathname.includes('error')
        const status = failing ? 500 : 200
        const body = failing
          ? JSON.stringify({ error: 'gagal' })
          : JSON.stringify({ ok: true, method, path: u.pathname })
        if (failing && binding) {
          const node = d.uiNodes.find((n) => n.id === binding.nodeId)
          debugSaveMock(
            p,
            d,
            {
              pageId: node?.pageId ?? '',
              nodeKey: node?.nodeKey ?? '',
              severity: 'error',
              source: 'api',
              message: `HTTP 500 dari ${method} ${allowlistOriginMock(u)}${u.pathname}`,
              metaJson: JSON.stringify({ method, target: `${allowlistOriginMock(u)}${u.pathname}`, status: 500, bindingId }),
            },
          )
        }
        return {
          status,
          headers: { 'Content-Type': 'application/json' },
          body,
          durationMs: 5,
          sizeBytes: body.length,
          truncated: false,
          mock: false,
        }
      },
      EndpointMockOutcome: async (bindingId: string, scenarioRaw: string) => {
        const id = trimText(bindingId)
        let foundProject = ''
        let found: MockBackendBinding | null = null
        for (const pid of Object.keys(domain)) {
          const b = (domain[pid].backendBindings ?? []).find((x) => x.id === id)
          if (b) {
            found = b
            foundProject = pid
            break
          }
        }
        if (!found) fail('MF-DB-404', 'Binding backend tidak ditemukan.')
        findProject(foundProject)
        const scenario = trimText(scenarioRaw).toLowerCase()
        if (scenario !== 'success' && scenario !== 'error') {
          fail('MF-VAL-400', 'Skenario harus success atau error.', { field: 'scenario' })
        }
        let status = 200
        let body = '{"id":0}'
        if (scenario === 'error') {
          status = 500
          let message = 'Terjadi kesalahan pada server.'
          let bodyValue: unknown = null
          try {
            const parsed = JSON.parse(found.errorHandlingJson) as Record<string, unknown>
            const s = Number(parsed.errorStatus ?? parsed.status)
            if (Number.isInteger(s) && s >= 400 && s <= 599) status = s
            if (typeof parsed.message === 'string' && parsed.message.trim()) message = parsed.message.trim()
            if (parsed.body !== undefined) bodyValue = parsed.body
          } catch {
            // default
          }
          body = JSON.stringify(bodyValue ?? { error: message })
        }
        return {
          status,
          headers: { 'Content-Type': 'application/json' },
          body,
          durationMs: 0,
          sizeBytes: body.length,
          truncated: false,
          mock: true,
        }
      },

      // --- Debug logs (mode DEBUG kanvas & Error History — sesi 10) ---
      DebugErrorsList: async (projectId: string, filter: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const f = filter ?? {}
        const status = trimText(f.status).toLowerCase()
        if (status && !['open', 'resolved', 'ignored'].includes(status)) {
          fail('MF-VAL-400', 'Status harus open, resolved, atau ignored.', { field: 'status' })
        }
        const severity = trimText(f.severity).toLowerCase()
        if (severity && !['error', 'warning', 'info'].includes(severity)) {
          fail('MF-VAL-400', 'Severity harus error, warning, atau info.', { field: 'severity' })
        }
        const pageId = trimText(f.pageId)
        const nodeKey = trimText(f.nodeKey)
        return clone(
          d.debugLogs
            .filter(
              (l) =>
                (!status || l.resolutionStatus === status) &&
                (!severity || l.severity === severity) &&
                (!pageId || l.pageId === pageId) &&
                (!nodeKey || l.nodeKey === nodeKey),
            )
            .slice()
            .sort((a, b) => (a.updatedAt === b.updatedAt ? 0 : a.updatedAt < b.updatedAt ? 1 : -1)),
        )
      },
      DebugErrorSave: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        return clone(debugSaveMock(p, d, input ?? {}))
      },
      DebugErrorResolve: async (projectId: string, id: string, statusRaw: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const status = trimText(statusRaw).toLowerCase()
        if (!['open', 'resolved', 'ignored'].includes(status)) {
          fail('MF-VAL-400', 'Status harus open, resolved, atau ignored.', { field: 'status' })
        }
        const log = debugLogFor(d, id)
        const now = nowIso()
        const prev = log.resolutionStatus
        log.resolutionStatus = status
        if (status === 'open') {
          log.resolvedAt = ''
        } else if (prev === status && log.resolvedAt) {
          // pertahankan resolvedAt lama
        } else {
          log.resolvedAt = now
        }
        log.updatedAt = now
        if (prev !== status) addActivity(p.id, 'debug.error.status')
        persist()
        return clone(log)
      },

      // --- UI/UX: halaman, node registry, state/interaksi, relasi & preview (sesi 09) ---
      UiPagesList: async (projectId: string) => {
        const p = findProject(projectId)
        return clone(domainFor(p).uiPages)
      },
      UiPagesCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const data = uiPageInputMock(input ?? {})
        uiCheckRoute(d, data.route, '')
        const now = nowIso()
        const page: MockUiPage = {
          id: nextId('uipage'),
          projectId: p.id,
          name: data.name,
          route: data.route,
          description: data.description,
          layoutJson: data.layoutJson,
          responsiveRulesJson: data.responsiveRulesJson,
          uxFlow: data.uxFlow,
          html: uiStarterHtml(data.name),
          version: 1,
          createdAt: now,
          updatedAt: now,
        }
        d.uiPages.push(page)
        if (!d.uiVersions[page.id]) d.uiVersions[page.id] = []
        d.uiVersions[page.id].push({
          id: nextId('uiver'),
          projectId: p.id,
          pageId: page.id,
          version: 1,
          html: page.html,
          nodes: [],
          note: 'Halaman dibuat',
          author: 'user',
          createdAt: now,
        })
        addActivity(p.id, 'ui.page.create')
        persist()
        return clone(page)
      },
      UiPagesUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const page = uiPageFor(d, id)
        const data = uiPageInputMock(input ?? {})
        uiCheckRoute(d, data.route, id)
        page.name = data.name
        page.route = data.route
        page.description = data.description
        page.layoutJson = data.layoutJson
        page.responsiveRulesJson = data.responsiveRulesJson
        page.uxFlow = data.uxFlow
        page.updatedAt = nowIso()
        addActivity(p.id, 'ui.page.update')
        persist()
        return clone(page)
      },
      UiPagesDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiPageFor(d, id)
        const nodeIds = new Set(d.uiNodes.filter((n) => n.pageId === id).map((n) => n.id))
        d.uiPages = d.uiPages.filter((x) => x.id !== id)
        d.uiNodes = d.uiNodes.filter((n) => n.pageId !== id)
        d.uiStates = d.uiStates.filter((s) => !nodeIds.has(s.nodeId))
        d.uiInteractions = d.uiInteractions.filter((ix) => !nodeIds.has(ix.nodeId))
        delete d.uiVersions[id]
        addActivity(p.id, 'ui.page.delete')
        persist()
      },
      UiPageGet: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const page = uiPageFor(d, id)
        const nodes = d.uiNodes.filter((n) => n.pageId === page.id)
        const nodeIds = new Set(nodes.map((n) => n.id))
        return clone({
          page,
          nodes,
          states: d.uiStates.filter((s) => nodeIds.has(s.nodeId)),
          interactions: d.uiInteractions.filter((ix) => nodeIds.has(ix.nodeId)),
        })
      },
      UiPageSave: async (projectId: string, id: string, html: string, note: string, allowRemoveKeys: string[] | null) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const page = uiPageFor(d, id)
        return uiSavePageMock(
          p,
          d,
          page,
          typeof html === 'string' ? html : '',
          trimText(note),
          Array.isArray(allowRemoveKeys) ? allowRemoveKeys : [],
        )
      },
      UiPageVersionsList: async (projectId: string, pageId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiPageFor(d, pageId)
        return clone([...(d.uiVersions[pageId] ?? [])].sort((a, b) => b.version - a.version))
      },
      UiPageVersionsRestore: async (projectId: string, pageId: string, version: number, note: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const page = uiPageFor(d, pageId)
        if (!Number.isInteger(version) || version < 1) fail('MF-VAL-400', 'Versi tidak valid.', { field: 'version' })
        const ver = (d.uiVersions[pageId] ?? []).find((v) => v.version === version)
        if (!ver) fail('MF-DB-404', 'Versi halaman tidak ditemukan.')
        const snapKeys = new Set(ver.nodes.map((n) => n.nodeKey))
        const allow = d.uiNodes.filter((n) => n.pageId === pageId && !snapKeys.has(n.nodeKey)).map((n) => n.nodeKey)
        const noteText = trimText(note) || `Dipulihkan dari versi ${version}`
        return uiSavePageMock(p, d, page, ver.html, noteText, allow, { restoreNodes: ver.nodes, auditAction: 'ui.page.restore' })
      },
      UiPagePreviewHtml: async (projectId: string, pageId: string, mode: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const page = uiPageFor(d, pageId)
        return uiBuildPreviewMock(p, d, page, mode)
      },
      UiNodeStatesList: async (projectId: string, nodeId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiNodeFor(d, nodeId)
        return clone(d.uiStates.filter((s) => s.nodeId === nodeId))
      },
      UiNodeStatesCreate: async (projectId: string, nodeId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiNodeFor(d, nodeId)
        const stateVal = trimText(input?.state).toLowerCase()
        if (!UI_STATES.includes(stateVal)) fail('MF-VAL-400', 'State tidak valid.', { field: 'state' })
        const specJson = uiSpecObjectMock(input?.specJson)
        if (d.uiStates.some((s) => s.nodeId === nodeId && s.state === stateVal)) {
          fail('MF-DB-409', 'State sudah didefinisikan untuk node ini.', { field: 'state' })
        }
        const now = nowIso()
        const st: MockUiState = {
          id: nextId('uistate'),
          projectId: p.id,
          nodeId,
          state: stateVal,
          specJson,
          createdAt: now,
          updatedAt: now,
        }
        d.uiStates.push(st)
        addActivity(p.id, 'ui.state.create')
        persist()
        return clone(st)
      },
      UiNodeStatesUpdate: async (projectId: string, nodeId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiNodeFor(d, nodeId)
        const st = d.uiStates.find((s) => s.id === id && s.nodeId === nodeId)
        if (!st) fail('MF-DB-404', 'State tidak ditemukan.')
        const stateVal = trimText(input?.state).toLowerCase()
        if (!UI_STATES.includes(stateVal)) fail('MF-VAL-400', 'State tidak valid.', { field: 'state' })
        const specJson = uiSpecObjectMock(input?.specJson)
        if (d.uiStates.some((s) => s.nodeId === nodeId && s.state === stateVal && s.id !== id)) {
          fail('MF-DB-409', 'State sudah didefinisikan untuk node ini.', { field: 'state' })
        }
        st.state = stateVal
        st.specJson = specJson
        st.updatedAt = nowIso()
        addActivity(p.id, 'ui.state.update')
        persist()
        return clone(st)
      },
      UiNodeStatesDelete: async (projectId: string, nodeId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiNodeFor(d, nodeId)
        if (!d.uiStates.some((s) => s.id === id && s.nodeId === nodeId)) fail('MF-DB-404', 'State tidak ditemukan.')
        d.uiStates = d.uiStates.filter((s) => !(s.id === id && s.nodeId === nodeId))
        addActivity(p.id, 'ui.state.delete')
        persist()
      },
      UiNodeInteractionsList: async (projectId: string, nodeId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiNodeFor(d, nodeId)
        return clone(d.uiInteractions.filter((ix) => ix.nodeId === nodeId))
      },
      UiNodeInteractionsCreate: async (projectId: string, nodeId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiNodeFor(d, nodeId)
        const data = uiInteractionInputMock(input ?? {})
        const now = nowIso()
        const ix: MockUiInteraction = {
          id: nextId('uiint'),
          projectId: p.id,
          nodeId,
          ...data,
          createdAt: now,
          updatedAt: now,
        }
        d.uiInteractions.push(ix)
        addActivity(p.id, 'ui.interaction.create')
        persist()
        return clone(ix)
      },
      UiNodeInteractionsUpdate: async (projectId: string, nodeId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiNodeFor(d, nodeId)
        const ix = d.uiInteractions.find((x) => x.id === id && x.nodeId === nodeId)
        if (!ix) fail('MF-DB-404', 'Interaksi tidak ditemukan.')
        const data = uiInteractionInputMock(input ?? {})
        ix.event = data.event
        ix.effectType = data.effectType
        ix.target = data.target
        ix.specJson = data.specJson
        ix.updatedAt = nowIso()
        addActivity(p.id, 'ui.interaction.update')
        persist()
        return clone(ix)
      },
      UiNodeInteractionsDelete: async (projectId: string, nodeId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        uiNodeFor(d, nodeId)
        if (!d.uiInteractions.some((x) => x.id === id && x.nodeId === nodeId)) fail('MF-DB-404', 'Interaksi tidak ditemukan.')
        d.uiInteractions = d.uiInteractions.filter((x) => !(x.id === id && x.nodeId === nodeId))
        addActivity(p.id, 'ui.interaction.delete')
        persist()
      },
      UiNodeRelations: async (nodeId: string) => {
        let projectId = ''
        let found: MockUiNode | null = null
        for (const pid of Object.keys(domain)) {
          const n = (domain[pid].uiNodes ?? []).find((x) => x.id === nodeId)
          if (n) {
            found = n
            projectId = pid
            break
          }
        }
        if (!found) fail('MF-DB-404', 'Node tidak ditemukan.')
        const d = domain[projectId]
        const rels: Array<Record<string, unknown>> = []
        const parent = d.uiNodes.find((n) => n.id === found.parentId)
        if (parent) {
          rels.push({
            id: `rel-${parent.id}-${found.id}`,
            relation: 'parent_child',
            fromNodeId: parent.id,
            fromNodeKey: parent.nodeKey,
            toNodeId: found.id,
            toNodeKey: found.nodeKey,
            direction: 'in',
          })
        }
        for (const child of d.uiNodes.filter((n) => n.parentId === found.id)) {
          rels.push({
            id: `rel-${found.id}-${child.id}`,
            relation: 'parent_child',
            fromNodeId: found.id,
            fromNodeKey: found.nodeKey,
            toNodeId: child.id,
            toNodeKey: child.nodeKey,
            direction: 'out',
          })
        }
        return clone(rels)
      },

      // --- Design System: tokens, components, versions, builtins & preview (sesi 08) ---
      DesignTokensList: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        ensureDefaultTokens(p.id, d)
        return clone(
          [...d.designTokens].sort(
            (a, b) => a.category.localeCompare(b.category) || a.tokenKey.localeCompare(b.tokenKey),
          ),
        )
      },
      DesignTokensCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const category = trimText(input.category)
        const tokenKey = trimText(input.tokenKey)
        const value = trimText(input.value)
        if (!tokenKey) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'tokenKey' })
        if (!/^[a-z0-9][a-z0-9.-]*$/.test(tokenKey)) {
          fail('MF-VAL-400', 'Token key harus huruf kecil, angka, titik, atau strip dan diawali huruf/angka.', {
            field: 'tokenKey',
          })
        }
        if (!value) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'value' })
        if (d.designTokens.some((tok) => tok.tokenKey === tokenKey)) {
          fail('MF-DB-409', 'Token key sudah digunakan di proyek ini.', { field: 'tokenKey' })
        }
        const now = nowIso()
        const tok: MockDesignToken = {
          id: nextId('tok'),
          projectId: p.id,
          category: category || 'color',
          tokenKey,
          value,
          notes: trimText(input.notes),
          createdAt: now,
          updatedAt: now,
        }
        d.designTokens.push(tok)
        addActivity(p.id, 'design.token.create')
        persist()
        return clone(tok)
      },
      DesignTokensUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const tok = d.designTokens.find((x) => x.id === id)
        if (!tok) fail('MF-DB-404', 'Token tidak ditemukan.')
        const tokenKey = trimText(input.tokenKey)
        const value = trimText(input.value)
        if (!tokenKey) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'tokenKey' })
        if (!value) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'value' })
        if (d.designTokens.some((x) => x.tokenKey === tokenKey && x.id !== id)) {
          fail('MF-DB-409', 'Token key sudah digunakan di proyek ini.', { field: 'tokenKey' })
        }
        tok.category = trimText(input.category) || tok.category
        tok.tokenKey = tokenKey
        tok.value = value
        tok.notes = trimText(input.notes)
        tok.updatedAt = nowIso()
        addActivity(p.id, 'design.token.update')
        persist()
        return clone(tok)
      },
      DesignTokensDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const idx = d.designTokens.findIndex((x) => x.id === id)
        if (idx < 0) fail('MF-DB-404', 'Token tidak ditemukan.')
        d.designTokens.splice(idx, 1)
        addActivity(p.id, 'design.token.delete')
        persist()
      },
      DesignBuiltinsList: async (projectId: string) => {
        const p = findProject(projectId)
        void p
        return clone(mockBuiltins.map(builtinMeta))
      },
      DesignComponentsList: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        return clone(
          [...d.designComponents].sort(
            (a, b) => a.category.localeCompare(b.category) || a.componentKey.localeCompare(b.componentKey),
          ),
        )
      },
      DesignComponentsCreate: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        return clone(createComponentMock(p, d, input, 'design.component.create'))
      },
      DesignComponentsUpdate: async (projectId: string, id: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const comp = d.designComponents.find((x) => x.id === id)
        if (!comp) fail('MF-DB-404', 'Komponen tidak ditemukan.')
        const name = trimText(input.name)
        if (!name) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'name' })
        const html = trimText(input.htmlTemplate)
        if (!html) fail('MF-VAL-400', 'Isian wajib diisi.', { field: 'htmlTemplate' })
        const category = trimText(input.category) || comp.category
        const description = trimText(input.description)
        const css = trimText(input.css)
        const tailwindClasses = trimText(input.tailwindClasses)
        const spec = normalizeSpecMock(input.spec as Record<string, unknown> | undefined)
        const changed =
          comp.name !== name ||
          comp.category !== category ||
          comp.description !== description ||
          comp.htmlTemplate !== html ||
          comp.css !== css ||
          comp.tailwindClasses !== tailwindClasses ||
          JSON.stringify(comp.spec) !== JSON.stringify(spec)
        if (!changed) return clone(comp)
        comp.name = name
        comp.category = category
        comp.description = description
        comp.htmlTemplate = html
        comp.css = css
        comp.tailwindClasses = tailwindClasses
        comp.spec = spec
        comp.version += 1
        comp.updatedAt = nowIso()
        pushVersionMock(d, comp, trimText(input.note))
        addActivity(p.id, 'design.component.update')
        persist()
        return clone(comp)
      },
      DesignComponentsDelete: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const idx = d.designComponents.findIndex((x) => x.id === id)
        if (idx < 0) fail('MF-DB-404', 'Komponen tidak ditemukan.')
        d.designComponents.splice(idx, 1)
        delete d.componentVersions[id]
        addActivity(p.id, 'design.component.delete')
        persist()
      },
      DesignComponentsCloneBuiltin: async (projectId: string, builtinKey: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const def = mockBuiltins.find((b) => b.key === builtinKey)
        if (!def) fail('MF-DB-404', 'Komponen bawaan tidak ditemukan.')
        return clone(
          createComponentMock(
            p,
            d,
            {
              name: def.name,
              category: def.category,
              variant: def.variant,
              description: def.description,
              htmlTemplate: def.html,
              css: def.css,
              tailwindClasses: def.tailwindClasses,
              spec: def.spec,
              note: 'Disalin dari komponen bawaan ' + def.key,
            },
            'design.component.clone',
          ),
        )
      },
      DesignComponentVersionsList: async (projectId: string, componentId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        if (!d.designComponents.some((c) => c.id === componentId)) {
          fail('MF-DB-404', 'Komponen tidak ditemukan.')
        }
        return clone([...(d.componentVersions[componentId] ?? [])].sort((a, b) => b.version - a.version))
      },
      DesignComponentVersionsRestore: async (projectId: string, componentId: string, version: number) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const comp = d.designComponents.find((c) => c.id === componentId)
        if (!comp) fail('MF-DB-404', 'Komponen tidak ditemukan.')
        if (!Number.isInteger(version) || version < 1) {
          fail('MF-VAL-400', 'Versi tidak valid.', { field: 'version' })
        }
        const entry = (d.componentVersions[componentId] ?? []).find((v) => v.version === version)
        if (!entry) fail('MF-DB-404', 'Versi komponen tidak ditemukan.')
        const snap = entry.snapshot
        comp.name = snap.name
        comp.category = snap.category
        comp.description = snap.description
        comp.htmlTemplate = snap.htmlTemplate
        comp.css = snap.css
        comp.tailwindClasses = snap.tailwindClasses
        comp.spec = clone(snap.spec)
        comp.version += 1
        comp.updatedAt = nowIso()
        pushVersionMock(d, comp, `Dipulihkan dari versi ${version}`)
        addActivity(p.id, 'design.component.restore')
        persist()
        return clone(comp)
      },
      // --- AI Providers & Models (sesi 12) ---
      AIProvidersList: async () => clone([...aiProviders].sort((a, b) => a.createdAt.localeCompare(b.createdAt) || a.name.localeCompare(b.name)).map(publicAiProvider)),
      AIProviderCreate: async (input: unknown) => {
        const clean = validateAiProviderInput(input)
        if (aiProviders.some((p) => p.kind === clean.kind && p.name === clean.name)) {
          fail('MF-VAL-400', 'Provider dengan jenis dan nama yang sama sudah ada.', { field: 'name' })
        }
        const now = nowIso()
        const provider: MockAiProvider = {
          id: nextId('aiprov'),
          kind: clean.kind,
          name: clean.name,
          baseUrl: clean.baseUrl,
          hasKey: clean.apiKey !== '',
          extra: clean.extra,
          health: blankHealth(),
          lastTestedAt: '',
          createdAt: now,
          updatedAt: now,
        }
        aiProviders.push(provider)
        persist()
        return publicAiProvider(provider)
      },
      AIProviderUpdate: async (id: string, input: unknown) => {
        const provider = aiProviders.find((p) => p.id === id)
        if (!provider) fail('MF-DB-404', 'Provider AI tidak ditemukan.')
        const clean = validateAiProviderInput(input)
        if (aiProviders.some((p) => p.id !== id && p.kind === clean.kind && p.name === clean.name)) {
          fail('MF-VAL-400', 'Provider dengan jenis dan nama yang sama sudah ada.', { field: 'name' })
        }
        const beforeKind = provider.kind
        const beforeBaseUrl = provider.baseUrl
        const beforeHasKey = provider.hasKey
        provider.kind = clean.kind
        provider.name = clean.name
        provider.baseUrl = clean.baseUrl
        provider.extra = clean.extra
        if (clean.apiKey) {
          provider.hasKey = true
        } else if (clean.clearKey) {
          provider.hasKey = false
        }
        if (
          provider.kind !== beforeKind ||
          provider.baseUrl !== beforeBaseUrl ||
          provider.hasKey !== beforeHasKey
        ) {
          provider.health = blankHealth()
          provider.lastTestedAt = ''
        }
        provider.updatedAt = nowIso()
        persist()
        return publicAiProvider(provider)
      },
      AIProviderDelete: async (id: string) => {
        const idx = aiProviders.findIndex((p) => p.id === id)
        if (idx < 0) fail('MF-DB-404', 'Provider AI tidak ditemukan.')
        const removedModels = new Set(aiModels.filter((m) => m.providerId === id).map((m) => m.id))
        aiProviders.splice(idx, 1)
        aiModels = aiModels.filter((m) => m.providerId !== id)
        for (const pid of Object.keys(projectSettings)) {
          const current = projectSettings[pid]?.['ai.default_model_id'] ?? ''
          if (removedModels.has(current)) delete projectSettings[pid]['ai.default_model_id']
        }
        persist()
      },
      AIProviderClearKey: async (id: string) => {
        const provider = aiProviders.find((p) => p.id === id)
        if (!provider) fail('MF-DB-404', 'Provider AI tidak ditemukan.')
        provider.hasKey = false
        provider.health = blankHealth()
        provider.lastTestedAt = ''
        provider.updatedAt = nowIso()
        persist()
        return publicAiProvider(provider)
      },
      AIProviderTest: async (id: string) => {
        const provider = aiProviders.find((p) => p.id === id)
        if (!provider) fail('MF-DB-404', 'Provider AI tidak ditemukan.')
        const now = nowIso()
        let result: { ok: boolean; code: string; message: string; latencyMs: number; testedAt: string }
        if (provider.kind === 'ollama' || provider.baseUrl !== '' || provider.hasKey) {
          result = { ok: true, code: '', message: 'Koneksi berhasil.', latencyMs: 24, testedAt: now }
        } else {
          result = {
            ok: false,
            code: 'MF-AI-401',
            message: 'Autentikasi provider AI gagal. Periksa API key.',
            latencyMs: 0,
            testedAt: now,
          }
        }
        provider.health = {
          ok: result.ok,
          message: result.message,
          latencyMs: result.latencyMs,
          testedAt: result.testedAt,
        }
        provider.lastTestedAt = now
        provider.updatedAt = now
        persist()
        return clone(result)
      },
      AIProviderModels: async (id: string) => {
        const provider = aiProviders.find((p) => p.id === id)
        if (!provider) fail('MF-DB-404', 'Provider AI tidak ditemukan.')
        if (provider.kind === 'anthropic') {
          fail('MF-AI-UNSUPPORTED', 'Provider ini tidak menyediakan daftar model.')
        }
        if (provider.kind === 'ollama') {
          return [
            { id: 'llama3:8b', name: 'llama3:8b' },
            { id: 'qwen2.5:7b', name: 'qwen2.5:7b' },
          ]
        }
        return [
          { id: 'gpt-4o-mini', name: 'gpt-4o-mini' },
          { id: 'mock-chat-1', name: 'mock-chat-1' },
        ]
      },
      AIModelsList: async (providerId: string) => {
        const pid = trimText(providerId)
        return clone(
          [...aiModels]
            .filter((m) => !pid || m.providerId === pid)
            .sort((a, b) => a.createdAt.localeCompare(b.createdAt) || a.modelId.localeCompare(b.modelId)),
        )
      },
      AIModelCreate: async (input: unknown) => {
        const clean = validateAiModelInput(input)
        if (aiModels.some((m) => m.providerId === clean.providerId && m.modelId === clean.modelId)) {
          fail('MF-VAL-400', 'Model dengan ID yang sama sudah ada pada provider ini.', { field: 'modelId' })
        }
        const now = nowIso()
        const model: MockAiModel = {
          id: nextId('aimodel'),
          providerId: clean.providerId,
          modelId: clean.modelId,
          displayName: clean.displayName,
          contextBudget: clean.contextBudget,
          maxOutputTokens: clean.maxOutputTokens,
          supportsJsonSchema: clean.supportsJsonSchema,
          cost: clean.cost,
          createdAt: now,
          updatedAt: now,
        }
        aiModels.push(model)
        persist()
        return clone(model)
      },
      AIModelUpdate: async (id: string, input: unknown) => {
        const model = aiModels.find((m) => m.id === id)
        if (!model) fail('MF-DB-404', 'Model AI tidak ditemukan.')
        const clean = validateAiModelInput(input)
        if (aiModels.some((m) => m.id !== id && m.providerId === clean.providerId && m.modelId === clean.modelId)) {
          fail('MF-VAL-400', 'Model dengan ID yang sama sudah ada pada provider ini.', { field: 'modelId' })
        }
        model.providerId = clean.providerId
        model.modelId = clean.modelId
        model.displayName = clean.displayName
        model.contextBudget = clean.contextBudget
        model.maxOutputTokens = clean.maxOutputTokens
        model.supportsJsonSchema = clean.supportsJsonSchema
        model.cost = clean.cost
        model.updatedAt = nowIso()
        persist()
        return clone(model)
      },
      AIModelDelete: async (id: string) => {
        const idx = aiModels.findIndex((m) => m.id === id)
        if (idx < 0) fail('MF-DB-404', 'Model AI tidak ditemukan.')
        aiModels.splice(idx, 1)
        for (const pid of Object.keys(projectSettings)) {
          if (projectSettings[pid]?.['ai.default_model_id'] === id) delete projectSettings[pid]['ai.default_model_id']
        }
        persist()
      },
      AIProjectDefaultModelGet: async (projectId: string) => {
        const p = findProject(projectId)
        const modelId = projectSettings[p.id]?.['ai.default_model_id'] ?? ''
        const model = aiModels.find((m) => m.id === modelId)
        if (!model) return { set: false, model: emptyAiModel() }
        return { set: true, model: clone(model) }
      },
      AIProjectDefaultModelSet: async (projectId: string, modelId: string) => {
        const p = findProject(projectId)
        const id = trimText(modelId)
        if (!id) {
          delete projectSettingsFor(p.id)['ai.default_model_id']
        } else {
          if (!aiModels.some((m) => m.id === id)) fail('MF-DB-404', 'Model AI tidak ditemukan.')
          projectSettingsFor(p.id)['ai.default_model_id'] = id
        }
        addActivity(p.id, 'ai.project_default_model.set')
        persist()
      },
      // --- Task Engine, Permission & Approval (sesi 13) ---
      TasksList: async (projectId: string, filter: Record<string, unknown> = {}) => {
        const p = findProject(projectId)
        const status = trimText(typeof filter?.status === 'string' ? filter.status : '')
        const taskType = trimText(typeof filter?.taskType === 'string' ? filter.taskType : '')
        const engine = trimText(typeof filter?.engine === 'string' ? filter.engine : '')
        let list = taskRows.filter((t) => t.projectId === p.id)
        if (status) list = list.filter((t) => t.status === status)
        if (taskType) list = list.filter((t) => t.taskType === taskType)
        if (engine) list = list.filter((t) => t.engine === engine)
        list = [...list].sort((a, b) => b.createdAt.localeCompare(a.createdAt) || b.id.localeCompare(a.id))
        const limit = typeof filter?.limit === 'number' && filter.limit > 0 ? Math.min(filter.limit, 200) : 50
        return clone(list.slice(0, limit).map((t) => ({ ...t, contextJson: '' })))
      },
      TaskGet: async (projectId: string, taskId: string) => {
        const p = findProject(projectId)
        const t = taskRows.find((x) => x.id === taskId && x.projectId === p.id)
        if (!t) fail('MF-AI-TASK_NOT_FOUND', 'Task AI tidak ditemukan.')
        const approvals = approvalRows.filter((a) => a.projectId === p.id && a.taskId === taskId)
        const events = [
          {
            id: 'evt-mock-' + t.id,
            projectId: p.id,
            taskId: t.id,
            seq: 1,
            type: 'task.status',
            payload: { from: '', to: t.status },
            createdAt: t.createdAt,
          },
        ]
        return { task: clone(t), events: clone(events), approvals: clone(approvals) }
      },
      TaskCancel: async (projectId: string, taskId: string) => {
        const p = findProject(projectId)
        const t = taskRows.find((x) => x.id === taskId && x.projectId === p.id)
        if (!t) fail('MF-AI-TASK_NOT_FOUND', 'Task AI tidak ditemukan.')
        if (['completed', 'failed', 'cancelled', 'interrupted'].includes(t.status)) {
          fail('MF-AI-TASK_STATE', `Task sudah berstatus ${t.status} dan tidak dapat dibatalkan.`, { status: t.status })
        }
        const now = nowIso()
        t.status = 'cancelled'
        t.finishedAt = now
        t.updatedAt = now
        t.finalSummary = 'Task dibatalkan oleh pengguna.'
        t.error = { code: 'MF-AI-TASK_CANCELLED', message: 'Task dibatalkan oleh pengguna.' }
        addActivity(p.id, 'ai.task.cancel')
        persist()
        return clone(t)
      },
      ApprovalsPendingList: async (projectId: string) => {
        const p = findProject(projectId)
        const now = nowIso()
        for (const a of approvalRows) {
          if (a.projectId === p.id && a.status === 'pending' && a.expiresAt <= now) {
            a.status = 'expired'
            a.decidedAt = now
          }
        }
        return clone(approvalRows.filter((a) => a.projectId === p.id && a.status === 'pending'))
      },
      ApprovalsHistoryList: async (projectId: string, filter: Record<string, unknown> = {}) => {
        const p = findProject(projectId)
        const status = trimText(typeof filter?.status === 'string' ? filter.status : '')
        let list = approvalRows.filter((a) => a.projectId === p.id)
        if (status) list = list.filter((a) => a.status === status)
        else if (filter?.excludePending === true) list = list.filter((a) => a.status !== 'pending')
        list = [...list].sort((a, b) => b.requestedAt.localeCompare(a.requestedAt) || b.id.localeCompare(a.id))
        const limit = typeof filter?.limit === 'number' && filter.limit > 0 ? Math.min(filter.limit, 200) : 50
        return clone(list.slice(0, limit))
      },
      ApprovalDecide: async (projectId: string, approvalId: string, approve: boolean, note: string) => {
        const p = findProject(projectId)
        const id = trimText(approvalId)
        const a = approvalRows.find((x) => x.id === id && x.projectId === p.id)
        if (!a) fail('MF-DB-404', 'Approval tidak ditemukan.')
        if (a.status === 'expired') fail('MF-PERM-APPROVAL_EXPIRED', 'Approval sudah kedaluwarsa.')
        if (a.status !== 'pending') fail('MF-PERM-APPROVAL_INVALID', 'Approval sudah diputuskan sebelumnya.')
        const now = nowIso()
        if (a.expiresAt <= now) {
          a.status = 'expired'
          a.decidedAt = now
          persist()
          fail('MF-PERM-APPROVAL_EXPIRED', 'Approval sudah kedaluwarsa.')
        }
        a.status = approve ? 'approved' : 'denied'
        a.decidedAt = now
        a.decidedNote = trimText(note ?? '')
        addActivity(a.projectId, approve ? 'approval.approve' : 'approval.deny')
        persist()
        return clone(a)
      },
      AgentPolicyGet: async (projectId: string) => {
        const p = findProject(projectId)
        return { maxAutoLevel: agentPolicies[p.id] ?? 2 }
      },
      AgentPolicySet: async (projectId: string, policy: Record<string, unknown>) => {
        const p = findProject(projectId)
        const level = Number(policy?.maxAutoLevel ?? 0)
        if (level !== 1 && level !== 2 && level !== 3) {
          fail('MF-VAL-400', 'Max auto level harus L1, L2, atau L3 (L4 selalu memerlukan approval).', { field: 'maxAutoLevel' })
        }
        agentPolicies[p.id] = level
        addActivity(p.id, 'agent.policy.set')
        persist()
        return { maxAutoLevel: level }
      },
      TerminalAllowlistGet: async (projectId: string) => {
        const p = findProject(projectId)
        return clone(terminalAllowlists[p.id] ?? [])
      },
      TerminalAllowlistSet: async (projectId: string, allowlist: string[]) => {
        const p = findProject(projectId)
        const normalized = normalizeAllowlistMock(allowlist)
        terminalAllowlists[p.id] = clone(normalized)
        addActivity(p.id, 'agent.allowlist.set')
        persist()
        return clone(normalized)
      },
      AiUsageSummary: async (projectId: string) => {
        const p = findProject(projectId)
        return { projectId: p.id, totalRequests: 0, promptTokens: 0, completionTokens: 0, totalTokens: 0, cost: 0 }
      },
      DesignPreviewHtml: async (projectId: string) => {
        const p = findProject(projectId)
        return buildPreviewHtmlMock(p, domainFor(p), '')
      },
      DesignPreviewHtmlFor: async (projectId: string, componentKey: string) => {
        const p = findProject(projectId)
        return buildPreviewHtmlMock(p, domainFor(p), trimText(componentKey))
      },
    }

    if (!restored) {
      for (const st of seedArg.tasks ?? []) {
        const now = st.createdAt ?? nowIso()
        taskRows.push({
          id: st.id,
          projectId: st.projectId ?? '',
          agentId: 'native',
          engine: 'native',
          taskType: st.taskType ?? 'modify_ui',
          permissionLevel: 1,
          status: st.status ?? 'queued',
          instruction: st.instruction ?? '',
          contextHash: '',
          contextJson: '',
          inputSummary: st.inputSummary ?? st.instruction ?? '',
          changedFiles: [],
          commandHistory: [],
          testResults: [],
          finalSummary: st.finalSummary ?? '',
          createdAt: now,
          startedAt: st.status === 'running' || st.status === 'completed' ? now : '',
          finishedAt: st.status === 'completed' || st.status === 'failed' || st.status === 'cancelled' || st.status === 'interrupted' ? now : '',
          updatedAt: now,
        })
      }
      for (const ap of seedArg.approvals ?? []) {
        const now = ap.requestedAt ?? nowIso()
        const expires = ap.expiresAt ?? new Date(Date.now() + 15 * 60 * 1000).toISOString()
        const projectId = ap.projectId ?? ''
        const actionType = ap.actionType ?? 'fs.delete'
        const target = ap.target ?? ''
        const params = ap.params ?? {}
        approvalRows.push({
          id: ap.id,
          projectId,
          taskId: ap.taskId ?? '',
          actionType,
          actionHash: 'sha256:mock',
          action: { type: actionType, projectId, taskId: ap.taskId ?? '', target, params },
          target,
          level: ap.level ?? 'L4_PROTECTED',
          risk: ap.risk ?? 'high',
          status: ap.status ?? 'pending',
          requestedAt: now,
          decidedAt: ap.status && ap.status !== 'pending' ? now : '',
          decidedNote: ap.decidedNote ?? '',
          expiresAt: expires,
        })
      }
    }

    w.go = { main: { App: api } }
  }, seed)
}
