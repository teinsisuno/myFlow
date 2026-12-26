import type { Page } from '@playwright/test'

/**
 * Data awal opsional untuk mock. Semua hitungan dashboard dihitung mock dengan
 * rumus yang sama seperti `internal/projects.DashboardSummary` (PRD §4.2).
 */
export interface MockSeedGitCommit {
  hash?: string
  subject: string
  author?: string
  date?: string
}

export interface MockSeedGit {
  initialized?: boolean
  branch?: string
  branches?: string[]
  commits?: MockSeedGitCommit[]
  staged?: string[]
  unstaged?: string[]
  untracked?: string[]
  conflicts?: string[]
  tags?: string[]
  diff?: string
}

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
  git?: MockSeedGit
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

export interface MockConversionStep {
  step: string
  status: string
  summary?: Record<string, unknown>
  errorCode?: string
  errorMessage?: string
}

export interface MockConversionPointer {
  relPath: string
  lineStart?: number
  symbol?: string
  note?: string
}

export interface MockConversion {
  id?: string
  projectId: string
  sourceKind?: string
  sourceRef?: string
  sourceBranch?: string
  targetPath?: string
  status: string
  steps?: MockConversionStep[]
  pointers?: Record<string, MockConversionPointer[]>
}

export interface MockSeed {
  projects?: MockSeedProject[]
  conversions?: MockConversion[]
  settings?: Record<string, string>
  tasks?: MockSeedTask[]
  approvals?: MockSeedApproval[]
  aiProviders?: Array<{ id: string; kind?: string; name: string; baseUrl?: string; hasKey?: boolean }>
  aiModels?: Array<{ id: string; providerId: string; modelId: string; displayName?: string }>
  projectDefaults?: Record<string, string>
  backupPickPath?: string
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

    interface MockArchDocument {
      id: string
      projectId: string
      tab: string
      version: number
      status: string
      content: Record<string, unknown>
      createdAt: string
      updatedAt: string
      approvedAt: string
    }

    interface MockArchDocumentMessage {
      id: string
      documentId: string
      role: string
      content: string
      meta: Record<string, unknown>
      createdAt: string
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

    // --- Fitur AI menu 2–5 & AI Fix Workflow (sesi 14) ---
    interface MockAiProposal {
      id: string
      projectId: string
      taskId: string
      type: string
      schemaName: string
      sourceRef: string
      title: string
      payload: Record<string, any>
      raw: string
      status: string
      createdAt: string
      decidedAt: string
      decidedNote: string
      appliedSummary: string
      preview?: unknown
    }

    interface MockGitCommit {
      hash: string
      shortHash: string
      author: string
      email: string
      date: string
      subject: string
    }

    interface MockGitSnapshot {
      id: string
      projectId: string
      note: string
      author: string
      appVersion: string
      hash: string
      createdAt: string
      counts: Record<string, number>
      rev: number
    }

    interface MockGitState {
      initialized: boolean
      branch: string
      branches: Array<{ name: string; current: boolean; commit: string }>
      commits: MockGitCommit[]
      staged: Array<{ path: string; status: string }>
      unstaged: Array<{ path: string; status: string }>
      untracked: string[]
      conflicts: string[]
      tags: Array<{ name: string; message: string; commit: string }>
      diffText: string
      snapshots: MockGitSnapshot[]
      snapshotRev: number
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
      documents: MockArchDocument[]
      documentMessages: MockArchDocumentMessage[]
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
      proposals: MockAiProposal[]
      designVersions: number
      git?: MockGitState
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
      agentEvents?: Array<{ seq: number; type: string; payload: Record<string, unknown> }>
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

    interface MockTokenRow {
      id: string
      label: string
      scopes: string
      projectId: string
      revokedAt: string
      lastUsedAt: string
      createdAt: string
    }

    interface MockBackupItem {
      file: string
      kind: string
      createdAt: string
      schemaVersion: number
      sha256: string
      sizeBytes: number
      projectCount: number
      snapshot?: {
        projects: MockProject[]
        domain: Record<string, MockDomain>
        projectSettings: Record<string, Record<string, string>>
      }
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
      mcpEnabled?: boolean
      mcpPort?: number
      mcpTokens?: MockTokenRow[]
      localApiEnabled?: boolean
      localApiPort?: number
      localApiTokens?: MockTokenRow[]
      openCodeEnabled?: boolean
      backups?: MockBackupItem[]
      backupSettings?: { autoEnabled: boolean; intervalHours: number; retention: number }
      sessionCleared?: boolean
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
    let mcpEnabled = false
    let mcpPort = 34115
    let mcpTokens: MockTokenRow[] = []
    let localApiEnabled = false
    let localApiPort = 34116
    let localApiTokens: MockTokenRow[] = []
    let openCodeEnabled = false
    let backups: MockBackupItem[] = []
    let backupSettings = { autoEnabled: true, intervalHours: 24, retention: 7 }
    let sessionCleared = false
    let exportSeq = 0
    let backupPickPath = seedArg.backupPickPath ?? 'C:\\mock\\external\\myflow-external.db'
    let seq = 0
    const nextId = (prefix: string) => `${prefix}-${++seq}`
    const conversions: Record<string, MockConversion> = {}
    for (const c of seedArg.conversions ?? []) conversions[c.projectId] = clone(c)

    const emptyDomain = (): MockDomain => ({
      idea: null,
      requirements: [],
      stories: [],
      criteria: [],
      messages: [],
      decisions: [],
      modules: [],
      diagrams: [],
      documents: [],
      documentMessages: [],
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
      proposals: [],
      designVersions: 0,
      git: defaultGitState(),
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
          mcpEnabled,
          mcpPort,
          mcpTokens,
          localApiEnabled,
          localApiPort,
          localApiTokens,
          openCodeEnabled,
          backups,
          backupSettings,
          sessionCleared,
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
        mcpEnabled = state.mcpEnabled ?? false
        mcpPort = state.mcpPort ?? 34115
        mcpTokens = state.mcpTokens ?? []
        localApiEnabled = state.localApiEnabled ?? false
        localApiPort = state.localApiPort ?? 34116
        localApiTokens = state.localApiTokens ?? []
        openCodeEnabled = state.openCodeEnabled ?? false
        backups = state.backups ?? []
        backupSettings = state.backupSettings ?? { autoEnabled: true, intervalHours: 24, retention: 7 }
        sessionCleared = state.sessionCleared ?? false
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
        if (sp.git) seedGitForTest(d, sp.git)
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
      d.documents ??= []
      d.documentMessages ??= []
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
      d.proposals ??= []
      d.designVersions ??= 0
      d.git ??= defaultGitState()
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

    const aiStatusFor = (project: MockProject, d: MockDomain) => {
      const defaultId = projectSettings[project.id]?.['ai.default_model_id'] ?? ''
      const model = aiModels.find((m) => m.id === defaultId) ?? null
      const provider = model ? aiProviders.find((p) => p.id === model.providerId) ?? null : null
      let reason = ''
      if (aiProviders.length === 0) reason = 'no_provider'
      else if (aiModels.length === 0) reason = 'no_model'
      else if (!model) reason = 'no_default_model'
      const out: Record<string, unknown> = {
        projectId: project.id,
        configured: reason === '',
        reason,
        providerCount: aiProviders.length,
        modelCount: aiModels.length,
        designVersion: d.designVersions ?? 0,
      }
      if (model) {
        out.defaultModel = clone(model)
        out.defaultProviderName = provider?.name ?? ''
      }
      return out
    }

    const addAiTask = (projectId: string, taskType: string, instruction: string) => {
      const now = nowIso()
      const id = nextId('aitask')
      taskRows.unshift({
        id, projectId, agentId: 'assistant', engine: 'assistant', taskType, permissionLevel: 1,
        status: 'completed', instruction, contextHash: 'sha256:mock', contextJson: '{}',
        inputSummary: instruction.slice(0, 500), changedFiles: [], commandHistory: [],
        testResults: [], finalSummary: 'Task assistant selesai.',
        createdAt: now, startedAt: now, finishedAt: now, updatedAt: now,
      })
      return id
    }

    const addAiProposal = (
      project: MockProject,
      d: MockDomain,
      input: {
        type: string
        schemaName: string
        sourceRef: string
        title: string
        payload: Record<string, any>
        taskId?: string
        preview?: unknown
      },
    ): MockAiProposal => {
      const prop: MockAiProposal = {
        id: nextId('aiprop'),
        projectId: project.id,
        taskId: input.taskId ?? '',
        type: input.type,
        schemaName: input.schemaName,
        sourceRef: input.sourceRef,
        title: input.title,
        payload: clone(input.payload),
        raw: JSON.stringify(input.payload),
        status: 'pending',
        createdAt: nowIso(),
        decidedAt: '',
        decidedNote: '',
        appliedSummary: '',
        ...(input.preview !== undefined ? { preview: clone(input.preview) } : {}),
      }
      d.proposals.unshift(prop)
      addActivity(project.id, 'ai.proposal.create')
      persist()
      return prop
    }

    const designPatchPreviewMock = (d: MockDomain, payload: Record<string, any>) => {
      const tokens: Array<Record<string, unknown>> = []
      const patches = Array.isArray(payload.patches) ? payload.patches : []
      for (const patch of patches) {
        const action = trimText(patch.action)
        const key = trimText(patch.token_key)
        const existing = d.designTokens.find((t) => t.tokenKey === key) ?? null
        const row: Record<string, unknown> = { action, tokenKey: key, valid: true }
        if (existing) row.before = { category: existing.category, value: existing.value, notes: existing.notes }
        if (action === 'update') {
          if (!existing) {
            row.valid = false
            row.note = 'Token tidak ditemukan.'
          } else {
            row.after = {
              category: trimText(patch.category) || existing.category,
              value: typeof patch.value === 'string' ? patch.value : existing.value,
              notes: typeof patch.notes === 'string' ? patch.notes : existing.notes,
            }
          }
        } else if (action === 'create') {
          if (existing) {
            row.valid = false
            row.note = 'Token sudah ada.'
          }
          row.after = { category: trimText(patch.category), value: trimText(patch.value), notes: trimText(patch.notes) }
        } else if (action === 'delete') {
          row.after = null
        }
        tokens.push(row)
      }
      const components: Array<Record<string, unknown>> = []
      const compsPatch = Array.isArray(payload.components) ? payload.components : []
      for (const patch of compsPatch) {
        const key = trimText(patch.component_key)
        const existing = d.designComponents.find((c) => c.componentKey === key) ?? null
        const row: Record<string, unknown> = { componentKey: key, valid: !!existing, changed: [], versionAfter: 0 }
        if (!existing) {
          row.note = 'Komponen tidak ditemukan.'
          components.push(row)
          continue
        }
        const before = {
          name: existing.name, category: existing.category, description: existing.description,
          htmlTemplate: existing.htmlTemplate, css: existing.css, tailwindClasses: existing.tailwindClasses,
          spec: clone(existing.spec), version: existing.version,
        }
        const after = clone(before)
        const changed: string[] = []
        const fieldMap: Array<[string, string]> = [
          ['name', 'name'], ['category', 'category'], ['description', 'description'],
          ['html_template', 'htmlTemplate'], ['css', 'css'], ['tailwind_classes', 'tailwindClasses'],
        ]
        for (const [src, dst] of fieldMap) {
          if (typeof patch[src] === 'string' && (before as Record<string, unknown>)[dst] !== patch[src]) {
            ;(after as Record<string, unknown>)[dst] = patch[src]
            changed.push(dst)
          }
        }
        if (patch.spec && typeof patch.spec === 'object') {
          const specAfter = clone(after.spec) as unknown as Record<string, unknown>
          for (const k of ['dimensions', 'accessibility']) {
            if (typeof patch.spec[k] === 'string' && (before.spec as unknown as Record<string, unknown>)[k] !== patch.spec[k]) {
              specAfter[k] = patch.spec[k]
              changed.push('spec.' + k)
            }
          }
          for (const k of ['states', 'events']) {
            if (Array.isArray(patch.spec[k])) {
              specAfter[k] = clone(patch.spec[k])
              changed.push('spec.' + k)
            }
          }
          ;(after as Record<string, unknown>).spec = specAfter
        }
        row.before = before
        row.after = after
        row.changed = changed
        row.versionAfter = changed.length > 0 ? existing.version + 1 : existing.version
        if (trimText(patch.new_component_key) && trimText(patch.new_component_key) !== key) {
          row.valid = false
          row.note = 'component_key tidak boleh diubah.'
        }
        components.push(row)
      }
      return { tokens, components }
    }

    const applyDesignPatchMock = (projectId: string, d: MockDomain, payload: Record<string, any>) => {
      const patches = Array.isArray(payload.patches) ? payload.patches : []
      const compsPatch = Array.isArray(payload.components) ? payload.components : []
      if (patches.length === 0 && compsPatch.length === 0) {
        fail('MF-VAL-400', 'Usulan tidak memuat perubahan token maupun komponen.', { field: 'patches' })
      }
      for (const patch of patches) {
        const action = trimText(patch.action)
        const key = trimText(patch.token_key)
        const existing = d.designTokens.find((t) => t.tokenKey === key) ?? null
        if (action === 'create') {
          if (existing) fail('MF-VAL-400', 'token_key sudah ada di proyek ini: ' + key, { field: 'patches' })
          const now = nowIso()
          d.designTokens.push({
            id: nextId('tok'), projectId, category: trimText(patch.category),
            tokenKey: key, value: trimText(patch.value), notes: trimText(patch.notes), createdAt: now, updatedAt: now,
          })
        } else if (action === 'update') {
          if (!existing) fail('MF-VAL-400', 'token tidak ditemukan: ' + key, { field: 'patches' })
          if (typeof patch.category === 'string' && patch.category.trim()) existing!.category = patch.category.trim()
          if (typeof patch.value === 'string') existing!.value = patch.value.trim()
          if (typeof patch.notes === 'string') existing!.notes = patch.notes.trim()
          existing!.updatedAt = nowIso()
        } else if (action === 'delete') {
          if (!existing) fail('MF-VAL-400', 'token tidak ditemukan: ' + key, { field: 'patches' })
          d.designTokens = d.designTokens.filter((t) => t.tokenKey !== key)
        } else {
          fail('MF-VAL-400', 'Aksi patch token tidak dikenal.', { field: 'patches' })
        }
      }
      let updatedComps = 0
      for (const patch of compsPatch) {
        const key = trimText(patch.component_key)
        const comp = d.designComponents.find((c) => c.componentKey === key) ?? null
        if (!comp) fail('MF-VAL-400', 'komponen tidak ditemukan: ' + key, { field: 'components' })
        if (trimText(patch.new_component_key) && trimText(patch.new_component_key) !== key) {
          fail('MF-VAL-400', 'component_key tidak boleh diubah: ' + key, { field: 'components' })
        }
        const existing = comp as MockDesignComponent
        const spec = clone(existing.spec)
        if (patch.spec && typeof patch.spec === 'object') {
          if (typeof patch.spec.dimensions === 'string') spec.dimensions = patch.spec.dimensions
          if (typeof patch.spec.accessibility === 'string') spec.accessibility = patch.spec.accessibility
          if (Array.isArray(patch.spec.states)) spec.states = patch.spec.states.map((x: unknown) => String(x))
          if (Array.isArray(patch.spec.events)) spec.events = patch.spec.events.map((x: unknown) => String(x))
        }
        const next = {
          name: typeof patch.name === 'string' && patch.name.trim() ? patch.name.trim() : existing.name,
          category: typeof patch.category === 'string' && patch.category.trim() ? patch.category.trim() : existing.category,
          description: typeof patch.description === 'string' ? patch.description.trim() : existing.description,
          htmlTemplate: typeof patch.html_template === 'string' ? patch.html_template : existing.htmlTemplate,
          css: typeof patch.css === 'string' ? patch.css : existing.css,
          tailwindClasses: typeof patch.tailwind_classes === 'string' ? patch.tailwind_classes : existing.tailwindClasses,
          spec,
        }
        const changed =
          next.name !== existing.name ||
          next.category !== existing.category ||
          next.description !== existing.description ||
          next.htmlTemplate !== existing.htmlTemplate ||
          next.css !== existing.css ||
          next.tailwindClasses !== existing.tailwindClasses ||
          JSON.stringify(next.spec) !== JSON.stringify(existing.spec)
        if (!changed) continue
        existing.name = next.name
        existing.category = next.category
        existing.description = next.description
        existing.htmlTemplate = next.htmlTemplate
        existing.css = next.css
        existing.tailwindClasses = next.tailwindClasses
        existing.spec = next.spec
        existing.version += 1
        existing.updatedAt = nowIso()
        pushVersionMock(d, existing, trimText(patch.note) || 'Diperbarui dari usulan AI')
        updatedComps++
      }
      d.designVersions = (d.designVersions ?? 0) + 1
      return `Revisi Design System #${d.designVersions} diterapkan: ${patches.length} token, ${updatedComps} komponen versi baru.`
    }

    const applyUIPageProposalMock = (
      project: MockProject,
      d: MockDomain,
      payload: Record<string, any>,
    ): { summary: string; payload: Record<string, any> } => {
      const html = typeof payload.html === 'string' ? payload.html : ''
      if (!html.trim()) fail('MF-VAL-400', 'HTML usulan wajib diisi.', { field: 'html' })
      const removed = Array.isArray(payload.removed_node_keys) ? payload.removed_node_keys.map((x: unknown) => trimText(x)) : []
      let pageId = trimText(payload.page_id)
      const updated = clone(payload)
      if (!pageId) {
        const name = trimText(payload.name)
        if (!name) fail('MF-VAL-400', 'Nama halaman wajib diisi untuk generate halaman baru.', { field: 'name' })
        const route = trimText(payload.route)
        uiCheckRoute(d, route, '')
        const now = nowIso()
        const page: MockUiPage = {
          id: nextId('uipage'), projectId: project.id, name, route,
          description: trimText(payload.description), layoutJson: '{}', responsiveRulesJson: '{}',
          uxFlow: [], html: uiStarterHtml(name), version: 1, createdAt: now, updatedAt: now,
        }
        d.uiPages.push(page)
        d.uiVersions[page.id] = [{
          id: nextId('uiver'), projectId: project.id, pageId: page.id, version: 1,
          html: page.html, nodes: [], note: 'Halaman dibuat', author: 'user', createdAt: now,
        }]
        addActivity(project.id, 'ui.page.create')
        const saved = uiSavePageMock(project, d, page, html, 'Dibuat dari usulan AI', [])
        updated.page_id = page.id
        updated.version = saved.version
        return { summary: `Halaman '${name}' disimpan sebagai versi ${saved.version}.`, payload: updated }
      }
      const page = uiPageFor(d, pageId)
      const saved = uiSavePageMock(project, d, page, html, 'Diperbarui dari usulan AI', removed)
      updated.page_id = pageId
      updated.version = saved.version
      return { summary: `Halaman '${page.name}' disimpan sebagai versi ${saved.version}.`, payload: updated }
    }

    const uiPageProposalPreviewMock = (d: MockDomain, payload: Record<string, any>) => {
      const pageId = trimText(payload.page_id)
      const html = typeof payload.html === 'string' ? payload.html : ''
      const removed = Array.isArray(payload.removed_node_keys) ? payload.removed_node_keys.map((x: unknown) => trimText(x)) : []
      const preview: Record<string, unknown> = {
        pageId, isNewPage: pageId === '', pageName: trimText(payload.name), route: trimText(payload.route),
        html, removedNodeKeys: removed, notes: trimText(payload.notes), currentVersion: 0, lostNodeKeys: [],
      }
      if (pageId) {
        const page = d.uiPages.find((p) => p.id === pageId)
        if (page) {
          preview.currentVersion = page.version
          preview.pageName = page.name
          preview.route = page.route
          const htmlKeys = new Set<string>()
          for (const m of html.matchAll(/data-myflow-id\s*=\s*(?:"([^"]*)"|'([^']*)')/gi)) {
            const k = m[1] ?? m[2] ?? ''
            if (k) htmlKeys.add(k)
          }
          const removedSet = new Set(removed)
          preview.lostNodeKeys = d.uiNodes
            .filter((n) => n.pageId === pageId && !htmlKeys.has(n.nodeKey) && !removedSet.has(n.nodeKey))
            .map((n) => n.nodeKey)
        }
      }
      return preview
    }

    const applyUXSuggestionMock = (projectId: string, d: MockDomain, payload: Record<string, any>) => {
      const pageId = trimText(payload.page_id)
      const page = uiPageFor(d, pageId)
      const nodeByKey = new Map(d.uiNodes.filter((n) => n.pageId === pageId).map((n) => [n.nodeKey, n]))
      const states = Array.isArray(payload.states) ? payload.states : []
      const interactions = Array.isArray(payload.interactions) ? payload.interactions : []
      const flow = Array.isArray(payload.flow) ? payload.flow : []
      for (const raw of states) {
        const nodeKey = trimText(raw.node_key)
        const node = nodeByKey.get(nodeKey)
        if (!node) fail('MF-VAL-400', 'node tidak ditemukan di halaman: ' + nodeKey, { field: 'states' })
        const stateVal = trimText(raw.state).toLowerCase()
        const specJson = raw.spec && typeof raw.spec === 'object' ? JSON.stringify(raw.spec) : '{}'
        const existing = d.uiStates.find((s) => s.nodeId === node!.id && s.state === stateVal)
        if (existing) {
          existing.specJson = specJson
          existing.updatedAt = nowIso()
        } else {
          const now = nowIso()
          d.uiStates.push({ id: nextId('uistate'), projectId, nodeId: node!.id, state: stateVal, specJson, createdAt: now, updatedAt: now })
        }
      }
      for (const raw of interactions) {
        const node = nodeByKey.get(trimText(raw.node_key))
        if (!node) fail('MF-VAL-400', 'node tidak ditemukan di halaman.', { field: 'interactions' })
        const now = nowIso()
        d.uiInteractions.push({
          id: nextId('uiint'), projectId, nodeId: node!.id,
          event: trimText(raw.event).toLowerCase(), effectType: trimText(raw.effect_type).toLowerCase(),
          target: trimText(raw.target), specJson: raw.spec && typeof raw.spec === 'object' ? JSON.stringify(raw.spec) : '{}',
          createdAt: now, updatedAt: now,
        })
      }
      let addedFlow = 0
      for (const raw of flow) {
        const from = trimText(raw.from_node)
        if (!nodeByKey.has(from)) fail('MF-VAL-400', 'from_node tidak ditemukan di halaman: ' + from, { field: 'flow' })
        const nextFlow = { from_node: from, event: trimText(raw.event).toLowerCase(), to_page: trimText(raw.to_page) }
        if (!page.uxFlow.some((tr) => tr.from_node === nextFlow.from_node && tr.event === nextFlow.event && tr.to_page === nextFlow.to_page)) {
          page.uxFlow.push(nextFlow)
          addedFlow++
        }
      }
      page.updatedAt = nowIso()
      addActivity(projectId, 'ui.state.create')
      return `Usulan UX diterapkan: ${states.length} state, ${interactions.length} interaksi, ${addedFlow} transisi alur.`
    }

    const approveProposalMock = (
      projectId: string,
      id: string,
      edited: Record<string, unknown> | null,
      note: string,
    ) => {
      const project = findProject(projectId)
      const d = domainFor(project)
      const prop = d.proposals.find((p) => p.id === id)
      if (!prop) fail('MF-DB-404', 'Usulan AI tidak ditemukan.')
      if (prop!.status !== 'pending') fail('MF-VAL-400', 'Usulan sudah diputuskan (' + prop!.status + ').', { field: 'status' })
      const payload = edited && typeof edited === 'object' ? clone(edited as Record<string, any>) : clone(prop!.payload)
      let summary = ''
      let finalPayload: Record<string, any> = payload
      if (prop!.type === 'design_tokens_patch') {
        summary = applyDesignPatchMock(projectId, d, payload)
      } else if (prop!.type === 'ui_page_generation') {
        const out = applyUIPageProposalMock(project, d, payload)
        summary = out.summary
        finalPayload = out.payload
      } else if (prop!.type === 'ux_suggestion') {
        summary = applyUXSuggestionMock(projectId, d, payload)
      } else if (prop!.type === 'decision') {
        const action = trimText(payload.action) || 'create'
        if (action === 'update' || action === 'supersede') {
          const target = trimText(payload.target_decision_id)
          const found = d.decisions.find((x) => x.id === target)
          if (!found) fail('MF-VAL-400', 'keputusan arsitektur tidak ditemukan di proyek ini.', { field: 'target_decision_id' })
          if (found!.status === 'locked') fail('MF-VAL-400', 'Keputusan terkunci tidak dapat diubah. Buka kunci terlebih dahulu.', { field: 'status' })
          if (action === 'supersede') {
            found!.status = 'superseded'
          } else {
            found!.title = trimText(payload.title) || found!.title
            found!.description = trimText(payload.description)
            found!.rationale = trimText(payload.rationale)
            found!.alternatives = normalizeList(payload.alternatives)
            found!.version += 1
          }
          found!.updatedAt = nowIso()
          summary = `Keputusan ${found!.decisionCode} ${action === 'supersede' ? 'ditandai superseded' : 'diperbarui'}.`
        } else {
          let maxNum = 0
          for (const dec of d.decisions) {
            const match = /^ADR-(\d+)$/.exec(dec.decisionCode)
            if (match) maxNum = Math.max(maxNum, Number(match[1]))
          }
          const now = nowIso()
          const created: MockDecision = {
            id: nextId('dec'), projectId, decisionCode: `ADR-${String(maxNum + 1).padStart(3, '0')}`,
            title: trimText(payload.title), description: trimText(payload.description), rationale: trimText(payload.rationale),
            alternatives: normalizeList(payload.alternatives), status: 'draft', version: 1,
            createdAt: now, updatedAt: now, approvedAt: '', lockedAt: '',
          }
          d.decisions.push(created)
          addActivity(projectId, 'decision.create')
          summary = `Keputusan draft ${created.decisionCode} dibuat: ${created.title}`
        }
      } else if (prop!.type === 'architecture_diagram') {
        const now = nowIso()
        const dg: MockDiagram = {
          id: nextId('diag'), projectId, title: trimText(payload.title),
          kind: trimText(payload.kind) || 'mermaid', source: typeof payload.source === 'string' ? payload.source : '',
          createdAt: now, updatedAt: now,
        }
        d.diagrams.push(dg)
        summary = `Diagram '${dg.title}' (${dg.kind}) disimpan.`
      } else if (prop!.type === 'binding_draft') {
        const nodeKey = trimText(payload.node_key)
        const node = d.uiNodes.find((n) => n.nodeKey === nodeKey)
        if (!node) fail('MF-VAL-400', 'Node tidak ditemukan di proyek ini.', { field: 'node_key' })
        const binding = payload.binding && typeof payload.binding === 'object' ? payload.binding : {}
        const rules = Array.isArray(binding.validation) ? binding.validation : []
        let endpointId = trimText(payload.endpoint_id)
        let method = ''
        let route = ''
        if (endpointId) {
          const ep = d.apiEndpoints.find((e) => e.id === endpointId)
          if (!ep) fail('MF-VAL-400', 'Endpoint tidak ditemukan di proyek ini.', { field: 'endpoint_id' })
          method = ep!.method
          route = ep!.route
        } else {
          const epIn = payload.endpoint && typeof payload.endpoint === 'object' ? payload.endpoint : null
          if (!epIn) fail('MF-VAL-400', 'endpoint_id atau endpoint usulan wajib diisi.', { field: 'endpoint_id' })
          method = trimText(epIn.method).toUpperCase()
          route = trimText(epIn.route)
          if (d.apiEndpoints.some((e) => e.method === method && e.route === route)) {
            fail('MF-VAL-400', 'endpoint dengan method dan route tersebut sudah ada di proyek ini.', { field: 'endpoint.route' })
          }
          const now = nowIso()
          const ep: MockEndpoint = {
            id: nextId('apiendpoint'), projectId, method, route,
            summary: trimText(epIn.summary), description: trimText(epIn.description),
            authRulesJson: '{}', status: 'draft', version: 1, createdAt: now, updatedAt: now,
          }
          d.apiEndpoints.push(ep)
          endpointId = ep.id
          addActivity(projectId, 'backend.endpoint.create')
        }
        const normalized = bindingPayloadMock(d, {
          nodeId: node!.id,
          endpointId,
          requestSchemaJson: JSON.stringify(binding.request_schema ?? {}),
          responseSchemaJson: JSON.stringify(binding.response_schema ?? {}),
          dbMappingJson: JSON.stringify(binding.db_mapping ?? {}),
          validationJson: JSON.stringify(rules),
          errorHandlingJson: JSON.stringify(binding.error_handling ?? {}),
          status: 'draft',
        })
        const now = nowIso()
        const created: MockBackendBinding = {
          id: nextId('backendbinding'), projectId,
          nodeId: normalized.nodeId, endpointId: normalized.endpointId,
          requestSchemaJson: normalized.requestSchemaJson, responseSchemaJson: normalized.responseSchemaJson,
          dbMappingJson: normalized.dbMappingJson, validationJson: normalized.validationJson,
          errorHandlingJson: normalized.errorHandlingJson, status: 'draft', version: 1,
          createdAt: now, updatedAt: now,
        }
        d.backendBindings.push(created)
        for (const r of rules) {
          const rnow = nowIso()
          d.validationRules.push({
            id: nextId('validationrule'), projectId, bindingId: created.id, endpointId: '',
            field: trimText(r.field), rule: trimText(r.rule).toLowerCase(), value: trimText(r.value),
            message: trimText(r.message), createdAt: rnow, updatedAt: rnow,
          })
        }
        addActivity(projectId, 'backend.binding.create')
        finalPayload = clone(payload)
        finalPayload.endpoint_id = endpointId
        finalPayload.binding_id = created.id
        summary = `Binding draft ${created.id} dibuat untuk node ${nodeKey} ke ${method} ${route} (+${rules.length} aturan validasi).`
      } else if (prop!.type === 'error_fix') {
        summary = 'Rencana perbaikan disetujui. Perubahan file diterapkan lewat Native Agent (sesi 16) atau manual, lalu verifikasi dilakukan sebelum error ditandai selesai.'
      } else {
        summary = 'Temuan AI ditandai ditindaklanjuti.'
      }
      prop!.status = 'approved'
      prop!.payload = finalPayload
      prop!.decidedAt = nowIso()
      prop!.decidedNote = trimText(note ?? '')
      prop!.appliedSummary = summary
      addActivity(projectId, 'ai.proposal.approve')
      persist()
      return clone(prop!)
    }

    function mockHexHash(n: number): string {
      const base = (n + 1).toString(16).padStart(8, '0')
      return (base + 'abcdef0123456789abcdef0123456789abcdef01').slice(0, 40)
    }

    function defaultGitState(): MockGitState {
      return {
        initialized: false,
        branch: 'main',
        branches: [],
        commits: [],
        staged: [],
        unstaged: [],
        untracked: [],
        conflicts: [],
        tags: [],
        diffText: '',
        snapshots: [],
        snapshotRev: 0,
      }
    }

    function gitFor(d: MockDomain): MockGitState {
      if (!d.git) d.git = defaultGitState()
      return d.git
    }

    function syncGitSummary(d: MockDomain): void {
      const g = gitFor(d)
      d.gitRepos = g.initialized ? 1 : 0
      d.gitCommits = g.commits.length
    }

    function gitStatusMock(project: MockProject, d: MockDomain): Record<string, unknown> {
      const g = gitFor(d)
      const clean =
        g.staged.length === 0 && g.unstaged.length === 0 && g.untracked.length === 0 && g.conflicts.length === 0
      return {
        projectId: project.id,
        workspacePath: typeof project.folder?.path === 'string' && project.folder.path ? project.folder.path : `C:/workspace/${project.id}`,
        isNetwork: false,
        isRepo: g.initialized,
        branch: g.initialized ? g.branch : '',
        hasCommits: g.commits.length > 0,
        clean,
        ahead: 0,
        behind: 0,
        staged: clone(g.staged),
        unstaged: clone(g.unstaged),
        untracked: [...g.untracked],
        conflicts: [...g.conflicts],
      }
    }

    function seedGitForTest(d: MockDomain, seed: MockSeedGit): void {
      const tstr = (v: unknown): string => (typeof v === 'string' ? v.trim() : '')
      const g = defaultGitState()
      if (seed.initialized === false) {
        d.git = g
        syncGitSummary(d)
        return
      }
      g.initialized = true
      g.branch = tstr(seed.branch || '') || 'main'
      const branchNames = seed.branches && seed.branches.length > 0 ? seed.branches : ['main']
      const commitInputs = seed.commits && seed.commits.length > 0 ? seed.commits : [{ subject: 'commit awal' }]
      g.commits = commitInputs.map((c, i) => {
        const hash = tstr(c.hash || '') || mockHexHash(i + 1)
        return {
          hash,
          shortHash: hash.slice(0, 7),
          author: tstr(c.author || '') || 'Mock User',
          email: 'mock@example.com',
          date: c.date || nowIso(),
          subject: tstr(c.subject) || 'commit',
        }
      })
      g.branches = branchNames.map((name) => ({
        name,
        current: name === g.branch,
        commit: g.commits[0]?.hash ?? '',
      }))
      if (!g.branches.some((b) => b.name === g.branch)) {
        g.branches.unshift({ name: g.branch, current: true, commit: g.commits[0]?.hash ?? '' })
      }
      g.staged = (seed.staged ?? []).map((p) => ({ path: p, status: 'M' }))
      g.unstaged = (seed.unstaged ?? []).map((p) => ({ path: p, status: 'M' }))
      g.untracked = [...(seed.untracked ?? [])]
      g.conflicts = [...(seed.conflicts ?? [])]
      g.tags = (seed.tags ?? []).map((name) => ({ name, message: '', commit: g.commits[0]?.hash ?? '' }))
      g.diffText = seed.diff ?? ''
      d.git = g
      syncGitSummary(d)
    }

    function gitDirtyFail(g: MockGitState): void {
      const files = [
        ...g.staged.map((f) => f.path),
        ...g.unstaged.map((f) => f.path),
        ...g.untracked,
        ...g.conflicts,
      ]
      fail('MF-GIT-DIRTY', 'Working tree memiliki perubahan pengguna yang belum di-commit. Commit atau simpan dulu perubahan tersebut.', {
        field: 'workspace',
        files,
      })
    }

    function mockSnapshotFor(projectId: string, d: MockDomain, note: string): MockGitSnapshot {
      const g = gitFor(d)
      g.snapshotRev += 1
      const hash = 'sha256:' + mockHexHash(g.snapshotRev + 100) + mockHexHash(g.snapshotRev + 200).slice(0, 24)
      const snap: MockGitSnapshot = {
        id: nextId('snap'),
        projectId,
        note: trimText(note),
        author: 'user',
        appVersion: 'test',
        hash,
        createdAt: nowIso(),
        counts: {
          requirements: d.requirements.length,
          design_tokens: d.designTokens.length,
          ui_pages: d.uiPages.length,
        },
        rev: g.snapshotRev,
      }
      g.snapshots.unshift(snap)
      return snap
    }

    function findGitSnapshot(g: MockGitState, id: string): MockGitSnapshot {
      const found = g.snapshots.find((s) => s.id === id)
      if (!found) fail('MF-DB-404', 'Snapshot tidak ditemukan.')
      return found!
    }

    const backupSettingsPayload = () => ({
      autoEnabled: backupSettings.autoEnabled,
      intervalHours: backupSettings.intervalHours,
      retention: backupSettings.retention,
      folder: 'C:\\mock\\backups',
      lastAutoAt: backups.find((b) => b.kind === 'auto')?.createdAt ?? '',
    })
    const backupView = (b: MockBackupItem) => ({
      file: b.file,
      kind: b.kind,
      createdAt: b.createdAt,
      appVersion: '0.1.0-dev',
      schemaVersion: b.schemaVersion,
      sha256: b.sha256,
      sizeBytes: b.sizeBytes,
      projectCount: b.projectCount,
    })
    const createMockBackup = (kind: string): MockBackupItem => {
      const stamp = new Date().toISOString().replace(/[-:TZ.]/g, '').slice(0, 14)
      let file = `myflow-${stamp}.db`
      let n = 2
      while (backups.some((b) => b.file === file)) {
        file = `myflow-${stamp}-${n}.db`
        n++
      }
      exportSeq++
      const item: MockBackupItem = {
        file,
        kind,
        createdAt: nowIso(),
        schemaVersion: 14,
        sha256: exportSeq.toString(16).padStart(64, 'a'),
        sizeBytes: 962560,
        projectCount: projects.filter((p) => !p.deletedAt).length,
        snapshot: {
          projects: clone(projects),
          domain: clone(domain),
          projectSettings: clone(projectSettings),
        },
      }
      backups.unshift(item)
      if (kind === 'auto') {
        const autos = backups.filter((b) => b.kind === 'auto')
        for (const old of autos.slice(backupSettings.retention)) {
          backups = backups.filter((b) => b.file !== old.file)
        }
      }
      return item
    }
    const validationForPath = (path: string) => {
      const p = trimText(path)
      if (!p) fail('MF-VAL-400', 'Path backup wajib diisi.', { field: 'path' })
      const base = p.split(/[\\/]/).pop() ?? ''
      if (p.toLowerCase().includes('rusak')) fail('MF-BKP-INVALID', 'integrity_check gagal: file backup rusak.')
      const item = backups.find((b) => b.file === base)
      if (item) {
        return {
          path: p, file: item.file, kind: item.kind, appVersion: '0.1.0-dev',
          schemaVersion: item.schemaVersion, latestSchemaVersion: 14, projectCount: item.projectCount,
          sizeBytes: item.sizeBytes, sha256: item.sha256, createdAt: item.createdAt,
          manifestMatched: true, integrityOk: true,
        }
      }
      if (p.toLowerCase().includes('external')) {
        return {
          path: p, file: base, kind: '', appVersion: '', schemaVersion: 14, latestSchemaVersion: 14,
          projectCount: 1, sizeBytes: 962560, sha256: 'e'.repeat(64), createdAt: nowIso(),
          manifestMatched: false, integrityOk: true,
        }
      }
      fail('MF-BKP-INVALID', 'File backup tidak ditemukan atau bukan file.')
    }
    const importPreviewPayload = () => {
      const base = projects[0]
      const d = base ? domain[base.id] : undefined
      const counts = {
        requirements: d ? d.requirements.length : 0,
        architecture: d ? d.decisions.length + d.modules.length + d.diagrams.length : 0,
        uiux: d ? d.uiNodes.length + d.uiPages.length : 0,
        backend: d ? d.apiEndpoints.length + d.backendBindings.length : 0,
      }
      return {
        sourcePath: 'C:\\mock\\exports\\import-proyek.zip',
        fileName: 'import-proyek.zip',
        format: 'zip',
        formatVersion: 1,
        appVersion: '0.1.0-dev',
        exportedAt: nowIso(),
        project: { name: `${base?.name ?? 'Proyek'} (Impor)`, description: 'Hasil impor mock' },
        sections: ['requirements', 'architecture', 'uiux', 'backend'],
        counts,
        warnings: ['knowledge_index tidak diimpor langsung; indeks pengetahuan dibangun ulang dari entitas yang diimpor.'],
        conflicts: [],
        importable: true,
      }
    }
    const mcpStatusPayload = () => ({
      enabled: mcpEnabled,
      running: mcpEnabled,
      host: '127.0.0.1',
      port: mcpPort,
      url: `http://127.0.0.1:${mcpPort}/mcp`,
      rateLimitPerMinute: 60,
      activeTokens: mcpTokens.filter((t) => !t.revokedAt).length,
    })
    const localStatusPayload = () => ({
      enabled: localApiEnabled,
      running: localApiEnabled,
      host: '127.0.0.1',
      port: localApiPort,
      baseUrl: `http://127.0.0.1:${localApiPort}`,
      rateLimitPerMinute: 60,
      activeTokens: localApiTokens.filter((t) => !t.revokedAt).length,
    })
    const tokenRowView = (t: MockTokenRow, mask: string) => ({
      id: t.id,
      label: t.label,
      scopes: t.scopes,
      projectId: t.projectId,
      projectName: t.projectId ? (projects.find((p) => p.id === t.projectId)?.name ?? '') : '',
      revokedAt: t.revokedAt,
      lastUsedAt: t.lastUsedAt,
      createdAt: t.createdAt,
      tokenMask: mask,
    })
    const openCodeStatusPayload = () => ({
      enabled: openCodeEnabled,
      available: openCodeEnabled,
      version: openCodeEnabled ? 'v2.0.16' : '',
      verifiedAgainst: 'v2.0.16',
      binaryPath: openCodeEnabled ? 'C:/npm/opencode.cmd' : '',
      contract: 'HTTP API v2 `opencode serve` (127.0.0.1, Basic auth) — terverifikasi terhadap opencode v2.0.16',
      unavailableReason: openCodeEnabled ? '' : 'Fitur eksperimental OpenCode dinonaktifkan (Settings → Agent).',
    })
    const validatePort = (port: number, label: string) => {
      const p = Number(port)
      if (!Number.isInteger(p) || p < 1024 || p > 65535) fail('MF-VAL-400', `${label} harus antara 1024 dan 65535.`, { field: 'port' })
      return p
    }

    const DOC_TABS = ['decisions', 'structure', 'db_diagram']

    const defaultDocContent = (tab: string): Record<string, unknown> => {
      if (tab === 'decisions') return { decisions: [] }
      if (tab === 'structure') return { summary: '', entries: [], modules: [] }
      return { title: 'Diagram Database', source: '', notes: '' }
    }

    const ensureDocsMock = (projectId: string, d: MockDomain) => {
      if (!d.documents) d.documents = []
      if (!d.documentMessages) d.documentMessages = []
      for (const tab of DOC_TABS) {
        if (d.documents.some((doc) => doc.tab === tab)) continue
        let content = defaultDocContent(tab)
        if (tab === 'decisions' && d.decisions.length > 0) {
          content = {
            decisions: d.decisions.map((dec, i) => ({
              key: `legacy-${i + 1}`,
              code: dec.decisionCode,
              title: dec.title,
              description: dec.description,
              rationale: dec.rationale,
              alternatives: dec.alternatives ?? [],
            })),
          }
        } else if (tab === 'structure' && d.modules.length > 0) {
          content = {
            summary: '',
            entries: [],
            modules: d.modules.map((mod, i) => ({
              key: `mod-${i + 1}`,
              name: mod.name,
              folder: '',
              responsibility: mod.responsibility,
              description: mod.description,
              dependsOn: mod.dependsOn ?? [],
            })),
          }
        } else if (tab === 'db_diagram') {
          const er = d.diagrams.find((dg) => dg.source.startsWith('erDiagram'))
          if (er) content = { title: er.title, source: er.source, notes: '' }
        }
        const now = nowIso()
        d.documents.push({
          id: nextId('doc'),
          projectId,
          tab,
          version: 1,
          status: 'draft',
          content,
          createdAt: now,
          updatedAt: now,
          approvedAt: '',
        })
      }
    }

    const findDocMock = (projectId: string, d: MockDomain, tab: string): MockArchDocument => {
      ensureDocsMock(projectId, d)
      const doc = d.documents.find((x) => x.tab === tab)
      if (!doc) fail('MF-DB-404', 'Dokumen arsitektur tidak ditemukan.')
      return doc
    }

    const docIsEmptyMock = (doc: MockArchDocument): boolean => {
      const c = doc.content as Record<string, any>
      if (doc.tab === 'decisions') return !Array.isArray(c.decisions) || c.decisions.length < 1
      if (doc.tab === 'structure') {
        return !Array.isArray(c.entries) || !Array.isArray(c.modules) || c.entries.length < 1 || c.modules.length < 1
      }
      if (doc.tab === 'db_diagram') {
        return !c.title || !c.source || !String(c.source).trim().startsWith('erDiagram')
      }
      return true
    }

    const syncDocsFromChatMock = (projectId: string, d: MockDomain, text: string) => {
      ensureDocsMock(projectId, d)
      const now = nowIso()
      for (const doc of d.documents) {
        if (doc.status !== 'draft') continue
        if (doc.tab === 'decisions') {
          if (Array.isArray((doc.content as Record<string, any>).decisions) && (doc.content as Record<string, any>).decisions.length > 0) continue
          doc.content = {
            decisions: [
              {
                key: 'sqlite',
                title: 'Pakai SQLite',
                description: `Keputusan dari diskusi: ${text}`,
                rationale: 'Ringan dan lokal',
                alternatives: ['PostgreSQL'],
              },
            ],
          }
        } else if (doc.tab === 'structure') {
          const c = doc.content as Record<string, any>
          if (Array.isArray(c.entries) && c.entries.length > 0 && Array.isArray(c.modules) && c.modules.length > 0) continue
          doc.content = {
            summary: 'Struktur dari diskusi',
            entries: [{ path: 'internal', type: 'folder', description: 'Kode aplikasi' }],
            modules: [
              { key: 'core', name: 'Core', folder: 'internal', description: '', responsibility: 'Logika inti', dependsOn: [] },
            ],
          }
        } else if (doc.tab === 'db_diagram') {
          const c = doc.content as Record<string, any>
          if (typeof c.source === 'string' && c.source.startsWith('erDiagram')) continue
          doc.content = { title: 'Diagram Database', source: 'erDiagram\n  USER ||--o{ ORDER : places', notes: 'Dari diskusi' }
        }
        doc.updatedAt = now
      }
    }

    const syncApprovedDocMock = (projectId: string, d: MockDomain, doc: MockArchDocument) => {
      const now = nowIso()
      const c = doc.content as Record<string, any>
      if (doc.tab === 'decisions') {
        let maxNum = 0
        for (const dec of d.decisions) {
          const match = /^ADR-(\d+)$/.exec(dec.decisionCode)
          if (match) maxNum = Math.max(maxNum, Number(match[1]))
        }
        d.decisions = (Array.isArray(c.decisions) ? c.decisions : []).map((item: Record<string, any>, idx: number) => {
          const existing = d.decisions.find((x) => x.title === item.title)
          if (existing) {
            return {
              ...existing,
              title: String(item.title ?? ''),
              description: String(item.description ?? ''),
              rationale: String(item.rationale ?? ''),
              alternatives: Array.isArray(item.alternatives) ? item.alternatives.map(String) : [],
              status: 'approved',
              version: doc.version,
              updatedAt: now,
              approvedAt: existing.approvedAt || now,
            }
          }
          maxNum += 1
          return {
            id: nextId('dec'),
            projectId,
            decisionCode: item.code ? String(item.code) : `ADR-${String(maxNum + idx).padStart(3, '0')}`,
            title: String(item.title ?? ''),
            description: String(item.description ?? ''),
            rationale: String(item.rationale ?? ''),
            alternatives: Array.isArray(item.alternatives) ? item.alternatives.map(String) : [],
            status: 'approved',
            version: doc.version,
            createdAt: now,
            updatedAt: now,
            approvedAt: now,
            lockedAt: '',
          }
        })
      } else if (doc.tab === 'structure') {
        const modules = Array.isArray(c.modules) ? c.modules : []
        d.modules = modules.map((m: Record<string, any>) => {
          const existing = d.modules.find((x) => x.name === m.name)
          if (existing) {
            return {
              ...existing,
              name: String(m.name ?? ''),
              description: String(m.description ?? ''),
              responsibility: String(m.responsibility ?? ''),
              dependsOn: Array.isArray(m.dependsOn) ? m.dependsOn.map(String) : [],
              updatedAt: now,
            }
          }
          return {
            id: nextId('mod'),
            projectId,
            name: String(m.name ?? ''),
            description: String(m.description ?? ''),
            responsibility: String(m.responsibility ?? ''),
            dependsOn: Array.isArray(m.dependsOn) ? m.dependsOn.map(String) : [],
            createdAt: now,
            updatedAt: now,
          }
        })
      } else if (doc.tab === 'db_diagram') {
        const existing = d.diagrams.find((x) => x.title === String(c.title ?? ''))
        const diagram: MockDiagram = {
          id: existing?.id ?? nextId('diag'),
          projectId,
          title: String(c.title ?? 'Diagram Database'),
          kind: 'mermaid',
          source: String(c.source ?? ''),
          createdAt: existing?.createdAt ?? now,
          updatedAt: now,
        }
        d.diagrams = existing ? d.diagrams.map((x) => (x.id === existing.id ? diagram : x)) : [...d.diagrams, diagram]
      }
    }

    const architectureExportMock = (projectId: string, format: string) => {
      const p = findProject(projectId)
      const d = domainFor(p)
      ensureDocsMock(projectId, d)
      const fmt = trimText(format).toLowerCase()
      if (fmt !== 'markdown' && fmt !== 'json') {
        fail('MF-VAL-400', 'Format export harus markdown atau json.', { field: 'format' })
      }
      const slug = slugify(p.name)
      const stack = projectSettings[p.id]?.initial_stack ?? ''
      const docs = [...d.documents].sort((a, b) => DOC_TABS.indexOf(a.tab) - DOC_TABS.indexOf(b.tab))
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
          architectureDocuments: docs.map((doc) => ({
            tab: doc.tab,
            version: doc.version,
            status: doc.status,
            approvedAt: doc.approvedAt,
            content: doc.content,
          })),
        }
        return { format: 'json', filename: `arsitektur-${slug}.json`, content: JSON.stringify(data, null, 2) + '\n' }
      }
      const lines: string[] = []
      lines.push(`# Arsitektur Proyek — ${p.name}`, '')
      lines.push(`- **Project ID**: ${p.id}`)
      lines.push(`- **Deskripsi**: ${p.description || '-'}`)
      lines.push(`- **Diekspor**: ${nowIso()}`, '')
      lines.push('## Technology Stack', '', stack || '_Belum ada catatan stack._', '')
      lines.push('## Dokumen Arsitektur', '')
      for (const doc of docs) {
        lines.push(`### ${doc.tab}`, '')
        lines.push(`- **Status**: **${doc.status.toUpperCase()}**`)
        lines.push(`- **Versi**: ${doc.version}`)
        if (doc.approvedAt) lines.push(`- **Disetujui**: ${doc.approvedAt}`)
        lines.push('', JSON.stringify(doc.content, null, 2), '')
      }
      lines.push('## Struktur Folder', '')
      const folderPath = typeof p.folder?.path === 'string' ? p.folder.path : ''
      if (!folderPath) lines.push('_Belum ada folder workspace._', '')
      else lines.push(`- **Folder workspace**: ${folderPath}`, '')
      lines.push('## Database Schema', '', '_Belum ada skema database._', '')
      lines.push('## API', '', '_Belum ada endpoint API._', '')
      return { format: 'markdown', filename: `arsitektur-${slug}.md`, content: lines.join('\n') + '\n' }
    }

    const mockConvertNoAiSteps = (): MockConversionStep[] => [
      { step: 'workspace', status: 'done', summary: { files: 3, added: 3, changed: 0, removed: 0 } },
      {
        step: 'stack',
        status: 'done',
        summary: {
          languages: [{ name: 'TypeScript', files: 3 }],
          frameworks: ['Vue'],
          packageManagers: ['npm'],
          databases: [],
          entryFiles: ['src/main.ts'],
          fileCount: 3,
        },
      },
      ...['idea', 'arch_decisions', 'arch_structure', 'arch_db', 'design', 'uiux', 'backend'].map(
        (step): MockConversionStep => ({
          step,
          status: 'skipped',
          errorCode: 'MF-AI-CONFIG',
          errorMessage: 'Belum ada provider/model AI yang dikonfigurasi.',
        }),
      ),
    ]

    const convertPayload = (conv: MockConversion) => {
      const pointerCounts: Record<string, number> = {}
      for (const [module, list] of Object.entries(conv.pointers ?? {})) {
        pointerCounts[module] = list.length
      }
      const active = conv.status === 'preparing' || conv.status === 'analyzing'
      const steps = (conv.steps ?? mockConvertNoAiSteps()).map((st, i) => ({
        id: `step-${conv.projectId}-${st.step}`,
        step: st.step,
        position: i,
        status: st.status,
        summary: st.summary ?? null,
        errorCode: st.errorCode ?? '',
        errorMessage: st.errorMessage ?? '',
        startedAt: '',
        finishedAt: active ? '' : nowIso(),
      }))
      return {
        id: conv.id ?? `conv-${conv.projectId}`,
        projectId: conv.projectId,
        sourceKind: conv.sourceKind ?? 'existing',
        sourceRef: conv.sourceRef ?? '',
        sourceBranch: conv.sourceBranch ?? '',
        targetPath: conv.targetPath ?? '',
        status: conv.status,
        startedAt: nowIso(),
        finishedAt: active ? '' : nowIso(),
        createdAt: nowIso(),
        updatedAt: nowIso(),
        steps,
        pointerCounts,
      }
    }

    const requireConversion = (projectId: string): MockConversion => {
      const conv = conversions[projectId]
      if (!conv) fail('MF-DB-404', 'Konversi tidak ditemukan.')
      return conv
    }

    const api = {
      AuthStatus: async () => ({ needsSetup: false, authenticated: !sessionCleared, username: sessionCleared ? '' : 'tengku' }),
      AuthLogin: async (username: string) => {
        sessionCleared = false
        persist()
        return { needsSetup: false, authenticated: true, username }
      },
      AuthSetup: async (username: string) => {
        sessionCleared = false
        persist()
        return { needsSetup: false, authenticated: true, username }
      },
      AuthLogout: async () => {
        sessionCleared = true
        persist()
        return undefined
      },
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
      ArchitectureExportLegacy: async (projectId: string, format: string) => {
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

      ArchitectureDocumentsGet: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        ensureDocsMock(projectId, d)
        return DOC_TABS.map((tab) => clone(d.documents.find((doc) => doc.tab === tab)!))
      },
      ArchitectureDocumentMessagesList: async (projectId: string, tab: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const doc = findDocMock(projectId, d, tab)
        return clone(d.documentMessages.filter((m) => m.documentId === doc.id))
      },
      ArchitectureDocumentRevise: async (projectId: string, tab: string, message: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const doc = findDocMock(projectId, d, tab)
        const msg = trimText(message)
        if (!msg) fail('MF-VAL-400', 'Pesan revisi wajib diisi.', { field: 'message' })
        const taskId = addAiTask(projectId, 'architecture_document_revision', msg)
        const now = nowIso()
        const userMsg: MockArchDocumentMessage = {
          id: nextId('docmsg'), documentId: doc.id, role: 'user', content: msg, meta: {}, createdAt: now,
        }
        d.documentMessages.push(userMsg)
        const c = doc.content as Record<string, any>
        const seq = nextId('rev')
        let nextContent: Record<string, unknown>
        if (tab === 'decisions') {
          const list = Array.isArray(c.decisions) ? [...c.decisions] : []
          list.push({
            key: `rev-${seq}`,
            title: msg,
            description: 'Hasil revisi mock',
            rationale: 'Mock',
            alternatives: [],
          })
          nextContent = { decisions: list }
        } else if (tab === 'structure') {
          const entries = Array.isArray(c.entries) && c.entries.length > 0
            ? c.entries
            : [{ path: 'internal', type: 'folder', description: 'Kode' }]
          const modules = Array.isArray(c.modules) ? [...c.modules] : []
          modules.push({
            key: `rev-${seq}`,
            name: `Modul Revisi ${seq}`,
            folder: 'internal',
            responsibility: msg,
            description: 'Hasil revisi mock',
            dependsOn: [],
          })
          nextContent = { summary: String(c.summary ?? 'Struktur'), entries, modules }
        } else {
          const label = msg.replace(/[^a-zA-Z0-9]/g, ' ').trim() || 'relasi'
          nextContent = {
            title: String(c.title ?? 'Diagram Database') || 'Diagram Database',
            source: `erDiagram\n  A ||--o{ B : ${label}`,
            notes: msg,
          }
        }
        const changed = JSON.stringify(nextContent) !== JSON.stringify(doc.content)
        if (changed) {
          if (doc.status === 'final') {
            doc.version += 1
            doc.status = 'draft'
            doc.approvedAt = ''
          }
          doc.content = nextContent
          doc.updatedAt = now
        }
        const assistantMsg: MockArchDocumentMessage = {
          id: nextId('docmsg'),
          documentId: doc.id,
          role: 'assistant',
          content: `Dokumen ${tab} diperbarui.`,
          meta: { taskId, changed },
          createdAt: nowIso(),
        }
        d.documentMessages.push(assistantMsg)
        addActivity(projectId, 'architecture.document.revision')
        persist()
        return {
          document: clone(doc),
          userMessage: clone(userMsg),
          assistantMessage: clone(assistantMsg),
          taskId,
        }
      },
      ArchitectureDocumentApprove: async (projectId: string, tab: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const doc = findDocMock(projectId, d, tab)
        if (doc.status === 'final') fail('MF-VAL-400', 'Dokumen sudah final.', { field: 'status' })
        if (docIsEmptyMock(doc)) fail('MF-VAL-400', 'Dokumen masih kosong.', { field: 'content' })
        syncApprovedDocMock(projectId, d, doc)
        const now = nowIso()
        doc.status = 'final'
        doc.approvedAt = now
        doc.updatedAt = now
        addActivity(projectId, 'architecture.document.approve')
        persist()
        return clone(doc)
      },
      ArchitectureReset: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        d.documents = []
        d.documentMessages = []
        d.messages = []
        d.decisions = []
        d.modules = []
        d.diagrams = []
        d.proposals = (d.proposals ?? []).filter(
          (prop) => prop.type !== 'decision' && prop.type !== 'architecture_diagram',
        )
        addActivity(projectId, 'architecture.reset')
        persist()
      },
      ArchitectureExport: async (projectId: string, format: string) => architectureExportMock(projectId, format),
      ArchitectureExportSave: async (projectId: string, format: string) => {
        const out = architectureExportMock(projectId, format)
        return `C:/mock-export/${out.filename}`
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
        const events = t.agentEvents && t.agentEvents.length > 0
          ? t.agentEvents.map((ev) => ({
              id: 'evt-mock-' + t.id + '-' + ev.seq,
              projectId: p.id,
              taskId: t.id,
              seq: ev.seq,
              type: ev.type,
              payload: clone(ev.payload),
              createdAt: t.updatedAt,
            }))
          : [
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
        if (t.agentEvents) {
          const seq = (t.agentEvents[t.agentEvents.length - 1]?.seq ?? 0) + 1
          t.agentEvents.push({ seq, type: 'task.status', payload: { from: 'running', to: 'cancelled', reason: 'cancel' } })
        }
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
        const linkedTask = taskRows.find((x) => x.id === a.taskId && x.projectId === p.id && x.taskType === 'agent_task' && x.status === 'waiting_approval')
        if (linkedTask && Array.isArray(linkedTask.agentEvents)) {
          const push = (type: string, payload: Record<string, unknown>) => {
            const seq = (linkedTask.agentEvents![linkedTask.agentEvents!.length - 1]?.seq ?? 0) + 1
            linkedTask.agentEvents!.push({ seq, type, payload })
          }
          if (approve) {
            push('task.status', { from: 'waiting_approval', to: 'running' })
            push('tool.activity', { tool: 'terminal.exec', title: 'Jalankan test', target: 'npm test', command: 'npm test', level: 'L4_PROTECTED', approved: true, status: 'ok', exitCode: 0, durationMs: 120, output: 'ok' })
            push('file.change', { path: 'src/app.ts', change: 'updated', added: 1, removed: 1, diff: '--- a/src/app.ts\n+++ b/src/app.ts\n-old\n+new' })
            push('test.result', { results: [{ name: 'npm test', status: 'passed', message: 'ok', durationMs: 120 }] })
            push('task.status', { from: 'running', to: 'completed' })
            linkedTask.status = 'completed'
            linkedTask.finishedAt = now
            linkedTask.updatedAt = now
            linkedTask.finalSummary = 'Agent menyelesaikan 2 langkah. File berubah: src/app.ts.'
            linkedTask.changedFiles = ['src/app.ts']
            linkedTask.testResults = [{ name: 'npm test', status: 'passed', durationMs: 120 }]
            linkedTask.commandHistory = [{ command: 'npm test', exitCode: 0, durationMs: 120, status: 'ok' }]
          } else {
            push('task.status', { from: 'waiting_approval', to: 'failed', reason: 'error' })
            linkedTask.status = 'failed'
            linkedTask.finishedAt = now
            linkedTask.updatedAt = now
            linkedTask.finalSummary = 'Task agent gagal setelah 1 langkah: Aksi ditolak oleh pengguna.'
            linkedTask.error = { code: 'MF-PERM-DENIED', message: 'Aksi ditolak oleh pengguna.' }
          }
        }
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
      // --- Fitur AI menu 2–5 & AI Fix Workflow (sesi 14) ---
      AiFeaturesStatus: async (projectId: string) => {
        const p = findProject(projectId)
        return aiStatusFor(p, domainFor(p))
      },
      AiProposalsList: async (projectId: string, filter: Record<string, unknown> = {}) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const status = trimText(filter?.status)
        const type = trimText(filter?.type)
        let list = d.proposals.filter((x) => (!status || x.status === status) && (!type || x.type === type))
        list = [...list].sort((a, b) => b.createdAt.localeCompare(a.createdAt) || b.id.localeCompare(a.id))
        const limit = typeof filter?.limit === 'number' && filter.limit > 0 ? Math.min(filter.limit, 500) : 100
        return clone(list.slice(0, limit))
      },
      AiProposalGet: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const prop = d.proposals.find((x) => x.id === id)
        if (!prop) fail('MF-DB-404', 'Usulan AI tidak ditemukan.')
        return clone(prop!)
      },
      AiProposalApprove: async (
        projectId: string,
        id: string,
        edited: Record<string, unknown> | null,
        note: string,
      ) => {
        return approveProposalMock(projectId, id, edited, note)
      },
      AiProposalReject: async (projectId: string, id: string, note: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const prop = d.proposals.find((x) => x.id === id)
        if (!prop) fail('MF-DB-404', 'Usulan AI tidak ditemukan.')
        if (prop!.status !== 'pending') {
          fail('MF-VAL-400', 'Usulan sudah diputuskan (' + prop!.status + ').', { field: 'status' })
        }
        prop!.status = 'rejected'
        prop!.decidedAt = nowIso()
        prop!.decidedNote = trimText(note ?? '')
        prop!.appliedSummary = ''
        addActivity(projectId, 'ai.proposal.reject')
        persist()
        return clone(prop!)
      },
      AiProposalPreviewHtml: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const prop = d.proposals.find((x) => x.id === id)
        if (!prop) fail('MF-DB-404', 'Usulan AI tidak ditemukan.')
        if (prop!.type !== 'ui_page_generation') {
          fail('MF-VAL-400', 'Usulan ini tidak memiliki preview halaman.', { field: 'type' })
        }
        const html = typeof prop!.payload.html === 'string' ? prop!.payload.html : ''
        if (!html.trim()) fail('MF-VAL-400', 'Usulan tidak memuat HTML.', { field: 'html' })
        return uiBuildPreviewMock(p, d, { html } as unknown as MockUiPage, 'preview')
      },
      IdeaAiGenerate: async (projectId: string, request: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const action = trimText(request?.action)
        const instruction = trimText(request?.instruction)
        const taskId = addAiTask(projectId, 'idea_' + (action || 'analyze'), instruction || action)
        const now = nowIso()
        const requirements: MockRequirement[] = []
        const stories: MockUserStory[] = []
        const criteria: MockAcceptanceCriterion[] = []
        const missing: Record<string, unknown>[] = []
        const risks: Record<string, unknown>[] = []
        const data: Record<string, any> = {
          requirements: [], user_stories: [], acceptance_criteria: [], missing: [], risks: [],
        }
        if (action === 'generate_document') {
          data.document =
            '# Dokumen Requirement\n\n## Ringkasan\nAplikasi untuk mengelola produk.\n\n- Requirement fungsional: login pengguna.\n- Acceptance criteria tersedia.'
        } else {
          if (['analyze', 'refine_requirement', 'generate_stories', 'detect_missing'].includes(action)) {
            const req: MockRequirement = {
              id: nextId('req'), projectId,
              title: action === 'refine_requirement' ? 'Requirement Login (diperbaiki)' : 'Login pengguna',
              description: 'Pengguna dapat masuk dengan email dan password.', kind: 'functional',
              status: 'draft', source: 'ai', version: 1, createdAt: now, updatedAt: now,
            }
            d.requirements.push(req)
            addActivity(projectId, 'requirement.create')
            requirements.push(req)
          }
          if (action === 'generate_stories') {
            const story: MockUserStory = {
              id: nextId('story'), projectId, requirementId: requirements[0]?.id ?? '', title: 'Masuk',
              asA: 'Pengguna', iWant: 'masuk dengan email', soThat: 'mengakses dasbor',
              priority: 'high', status: 'draft', source: 'ai', version: 1, createdAt: now, updatedAt: now,
            }
            d.stories.push(story)
            addActivity(projectId, 'user_story.create')
            stories.push(story)
          }
          if (action === 'generate_criteria') {
            const ac: MockAcceptanceCriterion = {
              id: nextId('ac'), projectId, requirementId: '', storyId: '', given: 'pengguna terdaftar',
              when: 'mengirim kredensial valid', then: 'masuk ke dasbor', status: 'draft', source: 'ai', version: 1,
              createdAt: now, updatedAt: now,
            }
            d.criteria.push(ac)
            addActivity(projectId, 'acceptance_criterion.create')
            criteria.push(ac)
          }
          if (action === 'analyze' || action === 'detect_missing') {
            missing.push({ area: 'Reset password', description: 'Alur reset belum didefinisikan', suggestion: 'Tambahkan reset via email' })
            risks.push({ title: 'Brute force', description: 'Belum ada pembatasan percobaan login' })
          }
          data.requirements = requirements
          data.user_stories = stories
          data.acceptance_criteria = criteria
          data.missing = missing
          data.risks = risks
        }
        const proposals: MockAiProposal[] = []
        if (action === 'analyze' || action === 'detect_missing' || action === 'generate_document') {
          const title =
            action === 'generate_document'
              ? 'Dokumen Requirement'
              : action === 'detect_missing'
                ? 'Kebutuhan yang Hilang'
                : 'Analisis Ide'
          const prop = addAiProposal(p, d, {
            type: 'idea_insight', schemaName: 'requirement_draft', sourceRef: action || 'analyze', title,
            payload: { action, missing, risks, document: data.document ?? '' }, taskId,
          })
          proposals.push(prop)
        }
        return {
          taskId, valid: true, raw: JSON.stringify(data), errors: [], attempts: 1,
          proposals: clone(proposals), data: clone(data),
        }
      },
      ArchitectureChatSend: async (projectId: string, content: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const text = trimText(content)
        if (!text) fail('MF-VAL-400', 'Pesan wajib diisi.', { field: 'content' })
        const now = nowIso()
        const userMsg: MockArchMessage = { id: nextId('msg'), projectId, sessionId: '', role: 'user', content: text, meta: {}, createdAt: now }
        d.messages.push(userMsg)
        const taskId = addAiTask(projectId, 'architecture_chat', text)
        const reply = `Rekomendasi **arsitektur** untuk: ${text}\n\n- Gunakan Go + SQLite.\n- Pisahkan modul per domain.`
        const aiMsg: MockArchMessage = {
          id: nextId('msg'), projectId, sessionId: '', role: 'assistant', content: reply, meta: { taskId }, createdAt: nowIso(),
        }
        d.messages.push(aiMsg)
        syncDocsFromChatMock(projectId, d, text)
        addActivity(projectId, 'ai.chat.send')
        persist()
        return {
          taskId, userMessage: clone(userMsg), assistantMessage: clone(aiMsg),
          usage: { prompt_tokens: 100, completion_tokens: 50, total_tokens: 150 },
          docsSyncError: '',
        }
      },
      ArchitectureAiGenerate: async (projectId: string, request: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const action = trimText(request?.action)
        const taskId = addAiTask(
          projectId,
          action === 'generate_diagram' ? 'architecture_generate_diagram' : 'architecture_extract_decisions',
          trimText(request?.instruction) || action,
        )
        if (action === 'generate_diagram') {
          const payload = { title: 'Diagram Arsitektur', kind: 'mermaid', source: 'flowchart TD\n  UI-->API\n  API-->DB' }
          const prop = addAiProposal(p, d, {
            type: 'architecture_diagram', schemaName: 'decision_extraction', sourceRef: 'architecture',
            title: payload.title, payload, taskId,
          })
          return {
            taskId, valid: true, raw: JSON.stringify(payload), errors: [], attempts: 1,
            proposals: clone([prop]), data: { decisions: [], diagrams: [payload] },
          }
        }
        const payload = {
          title: 'Gunakan SQLite', description: 'Database lokal SQLite', rationale: 'Sederhana dan offline',
          alternatives: ['PostgreSQL'], action: 'create',
        }
        const prop = addAiProposal(p, d, {
          type: 'decision', schemaName: 'decision_extraction', sourceRef: 'architecture',
          title: payload.title, payload, taskId,
        })
        return {
          taskId, valid: true, raw: JSON.stringify(payload), errors: [], attempts: 1,
          proposals: clone([prop]), data: { decisions: [payload], diagrams: [] },
        }
      },
      DesignAiPatch: async (projectId: string, request: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const instruction = trimText(request?.instruction)
        if (!instruction) fail('MF-VAL-400', 'Instruksi wajib diisi.', { field: 'instruction' })
        const taskId = addAiTask(projectId, 'design_system_patch', instruction)
        ensureDefaultTokens(projectId, d)
        const comp = d.designComponents.find((c) => c.componentKey === 'ds-button-primary-001') ?? d.designComponents[0]
        const payload: Record<string, any> = {
          patches: [{ action: 'update', token_key: 'color-primary', value: '#111827' }],
          components: comp
            ? [{ component_key: comp.componentKey, css: comp.css + '\n.mf-btn-primary{font-weight:700}', note: 'Kontras dari AI' }]
            : [],
        }
        const preview = designPatchPreviewMock(d, payload)
        const prop = addAiProposal(p, d, {
          type: 'design_tokens_patch', schemaName: 'design_tokens_patch', sourceRef: 'design-system',
          title: 'Perubahan Design System', payload, taskId, preview,
        })
        return {
          taskId, valid: true, raw: JSON.stringify(payload), errors: [], attempts: 1,
          proposals: clone([prop]), data: clone(payload),
        }
      },
      UiUxAiGenerate: async (projectId: string, request: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const action = trimText(request?.action)
        let taskId = ''
        let prop: MockAiProposal
        if (action === 'generate_page') {
          const description = trimText(request?.description)
          if (!description) fail('MF-VAL-400', 'Deskripsi halaman wajib diisi.', { field: 'description' })
          taskId = addAiTask(projectId, 'ui_generate_page', description)
          const name = trimText(request?.name) || 'Halaman AI'
          const route = trimText(request?.route) || '/ai-page'
          const html =
            `<!doctype html>\n<html lang="id"><head><title>${escapeHtmlMock(name)}</title></head>` +
            `<body><main data-myflow-id="ai-page-main-01"><button type="button" data-myflow-id="ai-page-btn-01">Aksi</button>` +
            `<input type="text" placeholder="Cari"></main></body></html>`
          const payload = { name, route, description, html, notes: 'Halaman dari AI' }
          prop = addAiProposal(p, d, {
            type: 'ui_page_generation', schemaName: 'ui_page_generation', sourceRef: 'new-page',
            title: 'Halaman ' + name, payload, taskId, preview: uiPageProposalPreviewMock(d, payload),
          })
        } else if (action === 'modify_page') {
          const pageId = trimText(request?.pageId)
          const page = uiPageFor(d, pageId)
          const instruction = trimText(request?.instruction) || 'Modifikasi halaman'
          taskId = addAiTask(projectId, 'ui_modify_page', instruction)
          const marker = '<input type="text" placeholder="Cari dari AI">'
          let html = page.html
          if (html.includes('</body>')) html = html.replace('</body>', marker + '</body>')
          else html += marker
          const payload = { page_id: page.id, html, notes: 'Modifikasi AI: ' + instruction }
          prop = addAiProposal(p, d, {
            type: 'ui_page_generation', schemaName: 'ui_page_generation', sourceRef: page.id,
            title: 'Modifikasi halaman ' + page.name, payload, taskId,
            preview: uiPageProposalPreviewMock(d, payload),
          })
        } else if (action === 'suggest_ux') {
          const pageId = trimText(request?.pageId)
          const page = uiPageFor(d, pageId)
          const nodeKey = d.uiNodes.find((n) => n.pageId === page.id)?.nodeKey ?? ''
          taskId = addAiTask(projectId, 'ui_suggest_ux', trimText(request?.instruction) || 'Usulkan UX')
          const payload = {
            page_id: page.id,
            states: nodeKey ? [{ node_key: nodeKey, state: 'hover', spec: { opacity: 0.9 } }] : [],
            interactions: nodeKey
              ? [{ node_key: nodeKey, event: 'click', effect_type: 'navigate', target: '/produk', spec: { delay: 0 } }]
              : [],
            flow: nodeKey ? [{ from_node: nodeKey, event: 'click', to_page: '/produk' }] : [],
          }
          prop = addAiProposal(p, d, {
            type: 'ux_suggestion', schemaName: 'ux_suggestion', sourceRef: page.id,
            title: 'Usulan UX ' + page.name, payload, taskId,
          })
        } else {
          fail('MF-VAL-400', 'Aksi AI UI/UX tidak dikenal.', { field: 'action' })
          throw new Error('unreachable')
        }
        return {
          taskId, valid: true, raw: JSON.stringify(prop!.payload), errors: [], attempts: 1,
          proposals: clone([prop!]), data: clone(prop!.payload),
        }
      },
      BackendAiBindingDraft: async (projectId: string, request: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const node = d.uiNodes.find((n) => n.id === trimText(request?.nodeId))
        if (!node) fail('MF-VAL-400', 'Node tidak ditemukan di proyek.', { field: 'nodeId' })
        const instruction = trimText(request?.instruction) || 'Usulkan binding'
        const taskId = addAiTask(projectId, 'backend_binding_draft', instruction)
        const schema = d.dbSchemas[0]
        const table = schema?.tableName ?? ''
        const cols = schema ? schema.columns.slice(0, 2).map((c) => ({ name: c.name })) : []
        const payload: Record<string, any> = {
          node_key: node!.nodeKey,
          endpoint: { method: 'POST', route: '/api/ai-' + node!.nodeKey.slice(-8), summary: 'Endpoint dari AI' },
          binding: {
            request_schema: {
              type: 'object',
              required: cols.length ? [cols[0].name] : [],
              properties: Object.fromEntries(cols.map((c) => [c.name, { type: 'string' }])),
            },
            response_schema: { type: 'object', properties: { id: { type: 'integer' } } },
            db_mapping: table ? { table, columns: cols } : {},
            validation: cols.length ? [{ field: cols[0].name, rule: 'required', message: 'Wajib diisi' }] : [],
            error_handling: { errorStatus: 422, message: 'Data tidak valid' },
          },
        }
        const prop = addAiProposal(p, d, {
          type: 'binding_draft', schemaName: 'binding_draft', sourceRef: node!.id,
          title: 'Binding AI: ' + node!.nodeKey, payload, taskId,
        })
        return {
          taskId, valid: true, raw: JSON.stringify(payload), errors: [], attempts: 1,
          proposals: clone([prop]), data: clone(payload),
        }
      },
      DebugAiFix: async (projectId: string, errorId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const log = d.debugLogs.find((l) => l.id === trimText(errorId))
        if (!log) fail('MF-DB-404', 'Log error tidak ditemukan.')
        const taskId = addAiTask(projectId, 'debug_error_fix', 'Perbaiki error: ' + log!.message)
        const payload: Record<string, any> = {
          error_id: log!.id, page_id: log!.pageId, node_key: log!.nodeKey,
          analysis: 'Penyebab error ditemukan pada handler terkait.',
          root_cause: 'Fungsi yang dipanggil belum didefinisikan.',
          proposed_changes: [
            { file: 'src/app.ts', description: 'Perbaiki pemanggilan fungsi', diff: '- simpan()\n+ simpanProduk()' },
          ],
          verification_steps: ['Jalankan ulang halaman di mode DEBUG', 'Pastikan error tidak muncul lagi'],
        }
        const prop = addAiProposal(p, d, {
          type: 'error_fix', schemaName: 'error_fix', sourceRef: log!.id,
          title: 'Perbaikan error: ' + log!.message, payload, taskId,
        })
        const result = {
          taskId, valid: true, raw: JSON.stringify(payload), errors: [], attempts: 1,
          proposals: clone([prop]), data: clone(payload),
        }
        return { result, proposal: clone(prop) }
      },
      // --- Git integration & MyFlow Versioning (sesi 15) ---
      GitDetect: async (projectId: string) => {
        const p = findProject(projectId)
        return clone(gitStatusMock(p, domainFor(p)))
      },
      GitInit: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (g.initialized) fail('MF-GIT-EXISTS', 'Folder workspace sudah merupakan repositori Git.', { field: 'workspace' })
        g.initialized = true
        g.branch = 'main'
        g.branches = [{ name: 'main', current: true, commit: '' }]
        syncGitSummary(d)
        addActivity(p.id, 'git.init')
        persist()
        return clone(gitStatusMock(p, d))
      },
      GitStatus: async (projectId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        return clone(gitStatusMock(p, d))
      },
      GitBranches: async (projectId: string) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        return clone(g.branches)
      },
      GitBranchCreate: async (projectId: string, name: string) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const n = trimText(name)
        if (!n || !/^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$/.test(n) || n.includes('..') || n.startsWith('-')) {
          fail('MF-VAL-400', 'Nama branch tidak valid.', { field: 'name' })
        }
        if (g.branches.some((b) => b.name === n)) {
          fail('MF-GIT-EXISTS', 'Branch sudah ada: ' + n, { field: 'name' })
        }
        const branch = { name: n, current: false, commit: g.commits[0]?.hash ?? '' }
        g.branches.push(branch)
        addActivity(p.id, 'git.branch.create')
        persist()
        return clone(branch)
      },
      GitCheckout: async (projectId: string, name: string, force: boolean) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const n = trimText(name)
        const branch = g.branches.find((b) => b.name === n)
        if (!branch) fail('MF-GIT-NOT_FOUND', 'Branch tidak ditemukan: ' + n, { field: 'name' })
        const clean = g.staged.length === 0 && g.unstaged.length === 0 && g.untracked.length === 0 && g.conflicts.length === 0
        if (!force && !clean) gitDirtyFail(g)
        for (const b of g.branches) b.current = b.name === n
        g.branch = n
        addActivity(p.id, 'git.checkout')
        persist()
        return clone(gitStatusMock(p, d))
      },
      GitCommits: async (projectId: string, limit: number, _ref: string) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const max = typeof limit === 'number' && limit > 0 ? Math.min(limit, 500) : 50
        return clone(g.commits.slice(0, max))
      },
      GitDiff: async (projectId: string, ref: string, staged: boolean, path: string) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const cleanPath = trimText(path)
        let text = g.diffText
        if (!text) {
          const file = cleanPath || 'src/app.ts'
          text = `diff --git a/${file} b/${file}\n--- a/${file}\n+++ b/${file}\n@@ -1 +1 @@\n-old baris\n+new baris\n`
        }
        return { staged: !!staged, ref: trimText(ref), path: cleanPath, text, truncated: false }
      },
      GitStage: async (projectId: string, paths: string[]) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        if (!Array.isArray(paths) || paths.length === 0) fail('MF-VAL-400', 'Pilih minimal satu file.', { field: 'paths' })
        for (const raw of paths) {
          const path = trimText(raw)
          if (!path || path.includes('..') || path.startsWith('-') || path.startsWith('/') || path.includes(':') || path.includes('\\')) {
            fail('MF-VAL-400', 'Path tidak valid.', { field: 'path' })
          }
          const inUnstaged = g.unstaged.findIndex((f) => f.path === path)
          if (inUnstaged >= 0) {
            g.unstaged.splice(inUnstaged, 1)
            g.staged.push({ path, status: 'M' })
          } else if (g.untracked.includes(path)) {
            g.untracked = g.untracked.filter((x) => x !== path)
            g.staged.push({ path, status: 'A' })
          } else if (!g.staged.some((f) => f.path === path)) {
            fail('MF-GIT-FAILED', 'Operasi Git gagal (stage): pathspec tidak cocok: ' + path)
          }
        }
        addActivity(p.id, 'git.stage')
        persist()
        return clone(gitStatusMock(p, d))
      },
      GitUnstage: async (projectId: string, paths: string[]) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        if (!Array.isArray(paths) || paths.length === 0) fail('MF-VAL-400', 'Pilih minimal satu file.', { field: 'paths' })
        for (const raw of paths) {
          const path = trimText(raw)
          const idx = g.staged.findIndex((f) => f.path === path)
          if (idx >= 0) {
            const [moved] = g.staged.splice(idx, 1)
            if (moved.status === 'A') g.untracked.push(path)
            else g.unstaged.push({ path, status: 'M' })
          }
        }
        addActivity(p.id, 'git.unstage')
        persist()
        return clone(gitStatusMock(p, d))
      },
      GitCommit: async (projectId: string, message: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const msg = trimText(message)
        if (!msg) fail('MF-VAL-400', 'Pesan commit wajib diisi.', { field: 'message' })
        if (g.staged.length === 0) {
          fail('MF-GIT-NOTHING_STAGED', 'Tidak ada perubahan yang di-stage untuk di-commit.')
        }
        const hash = mockHexHash(g.commits.length + 10)
        const subject = msg.split(/\r?\n/)[0].slice(0, 300)
        const commit = {
          hash, shortHash: hash.slice(0, 7), author: 'Mock User', email: 'mock@example.com',
          date: nowIso(), subject,
        }
        g.commits.unshift(commit)
        g.staged = []
        addActivity(p.id, 'git.commit')
        syncGitSummary(d)
        persist()
        return { hash, shortHash: commit.shortHash, branch: g.branch, subject }
      },
      GitRevert: async (projectId: string, commitHash: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const h = trimText(commitHash)
        const target = g.commits.find((c) => c.hash === h || c.shortHash === h)
        if (!target) fail('MF-GIT-NOT_FOUND', 'Commit tidak ditemukan: ' + h, { field: 'commitHash' })
        const hash = mockHexHash(g.commits.length + 50)
        const subject = `Revert "${target!.subject}"`
        const commit = {
          hash, shortHash: hash.slice(0, 7), author: 'Mock User', email: 'mock@example.com',
          date: nowIso(), subject,
        }
        g.commits.unshift(commit)
        addActivity(p.id, 'git.revert')
        syncGitSummary(d)
        persist()
        return {
          revertedHash: h, newHead: hash, summary: subject, conflicted: false, conflicts: [],
        }
      },
      GitTagCreate: async (projectId: string, name: string, message: string) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const n = trimText(name)
        if (!n || !/^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$/.test(n) || n.includes('..')) {
          fail('MF-VAL-400', 'Nama tag tidak valid.', { field: 'name' })
        }
        if (g.tags.some((t) => t.name === n)) fail('MF-GIT-EXISTS', 'Tag sudah ada: ' + n, { field: 'name' })
        const tag = { name: n, message: trimText(message), commit: g.commits[0]?.hash ?? '' }
        g.tags.push(tag)
        addActivity(p.id, 'git.tag.create')
        persist()
        return clone(tag)
      },
      GitMerge: async (projectId: string, branch: string, strategy: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const b = trimText(branch)
        if (!g.branches.some((x) => x.name === b)) {
          fail('MF-GIT-NOT_FOUND', 'Branch tidak ditemukan: ' + b, { field: 'branch' })
        }
        const strat = !trimText(strategy) ? 'default' : trimText(strategy)
        if (b.toLowerCase().includes('konflik')) {
          if (!g.conflicts.includes('base.txt')) g.conflicts.push('base.txt')
          addActivity(p.id, 'git.merge')
          persist()
          return { branch: b, strategy: strat, merged: false, conflicted: true, conflicts: ['base.txt'], commit: '' }
        }
        const hash = g.commits[0]?.hash ?? ''
        addActivity(p.id, 'git.merge')
        persist()
        return { branch: b, strategy: strat, merged: true, conflicted: false, conflicts: [], commit: hash }
      },
      GitConflicts: async (projectId: string) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        return [...g.conflicts]
      },
      SnapshotsList: async (projectId: string, limit: number) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        const max = typeof limit === 'number' && limit > 0 ? Math.min(limit, 200) : 50
        return clone(g.snapshots.slice(0, max))
      },
      SnapshotCreate: async (projectId: string, note: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const snap = mockSnapshotFor(p.id, d, note)
        addActivity(p.id, 'versioning.snapshot.create')
        persist()
        return clone(snap)
      },
      SnapshotGet: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        const snap = findGitSnapshot(g, trimText(id))
        return { ...clone(snap), snapshotJson: JSON.stringify({ version: 1, projectId: p.id, tables: {} }) }
      },
      SnapshotDiff: async (projectId: string, fromId: string, toId: string) => {
        const p = findProject(projectId)
        const g = gitFor(domainFor(p))
        const fromSnap = findGitSnapshot(g, trimText(fromId))
        const toSnap = findGitSnapshot(g, trimText(toId))
        const changes: Array<Record<string, unknown>> = []
        if (fromSnap.id !== toSnap.id && fromSnap.rev !== toSnap.rev) {
          changes.push({
            entityType: 'requirements', entityId: 'req-1', changeType: 'changed',
            summary: 'Berubah: title, version', fields: ['title', 'version'],
          })
          changes.push({
            entityType: 'ui_pages', entityId: 'page-1', changeType: 'added',
            summary: 'Ditambahkan: Produk', fields: [],
          })
        }
        addActivity(p.id, 'versioning.snapshot.diff')
        persist()
        return {
          projectId: p.id,
          fromSnapshotId: fromSnap.id,
          toSnapshotId: toSnap.id,
          fromHash: fromSnap.hash,
          toHash: toSnap.hash,
          changes,
          added: changes.filter((c) => c.changeType === 'added').length,
          removed: changes.filter((c) => c.changeType === 'removed').length,
          changed: changes.filter((c) => c.changeType === 'changed').length,
          createdAt: nowIso(),
        }
      },
      SnapshotRestore: async (projectId: string, id: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        const target = findGitSnapshot(g, trimText(id))
        const pre = mockSnapshotFor(p.id, d, 'Pre-restore sebelum memulihkan snapshot ' + target.id)
        // Simulasikan restore: requirement terakhir dikembalikan ke kondisi snapshot (tidak menambah data baru).
        addActivity(p.id, 'versioning.snapshot.restore')
        persist()
        return {
          restoredSnapshotId: target.id,
          preRestoreSnapshot: clone(pre),
          counts: clone(target.counts),
          restoredAt: nowIso(),
        }
      },
      McpStatus: async () => mcpStatusPayload(),
      McpSetPort: async (port: number) => {
        if (mcpEnabled) fail('MF-MCP-INVALID_REQUEST', 'Nonaktifkan server MCP sebelum mengubah port.', { field: 'port' })
        mcpPort = validatePort(port, 'Port MCP')
        persist()
        return mcpStatusPayload()
      },
      McpEnable: async (port: number) => {
        const p = Number(port) > 0 ? Number(port) : mcpPort
        mcpPort = validatePort(p, 'Port MCP')
        mcpEnabled = true
        persist()
        return mcpStatusPayload()
      },
      McpDisable: async () => {
        mcpEnabled = false
        persist()
        return mcpStatusPayload()
      },
      McpTokenGenerate: async (input: { label?: string; scopes?: string; projectId?: string }) => {
        const label = trimText(input?.label) || 'Token MCP'
        const scopes = trimText(input?.scopes) || 'read'
        if (!['read', 'write', 'read_write'].includes(scopes)) fail('MF-VAL-400', 'Scope token harus read, write, atau read_write.', { field: 'scopes' })
        const projectId = trimText(input?.projectId)
        if (projectId) findProject(projectId)
        const row: MockTokenRow = { id: nextId('mcptok'), label, scopes, projectId, revokedAt: '', lastUsedAt: '', createdAt: nowIso() }
        mcpTokens.unshift(row)
        persist()
        return { token: `mfmcp_mock_${row.id}_rahasia-sekali`, ...tokenRowView(row, 'mfmcp_••••••••') }
      },
      McpPermissionsList: async () => mcpTokens.map((t) => tokenRowView(t, 'mfmcp_••••••••')),
      McpPermissionsSet: async (upd: { id: string; label?: string; scopes?: string; projectId?: string }) => {
        const row = mcpTokens.find((t) => t.id === upd.id)
        if (!row) fail('MF-DB-404', 'Token MCP tidak ditemukan.')
        const scopes = trimText(upd.scopes)
        if (scopes && !['read', 'write', 'read_write'].includes(scopes)) fail('MF-VAL-400', 'Scope token harus read, write, atau read_write.', { field: 'scopes' })
        if (trimText(upd.label)) row!.label = trimText(upd.label)
        if (scopes) row!.scopes = scopes
        const projectId = trimText(upd.projectId)
        if (projectId) findProject(projectId)
        row!.projectId = projectId
        persist()
        return tokenRowView(row!, 'mfmcp_••••••••')
      },
      McpTokenRevoke: async (id: string) => {
        const row = mcpTokens.find((t) => t.id === id)
        if (!row) fail('MF-DB-404', 'Token MCP tidak ditemukan.')
        if (!row!.revokedAt) row!.revokedAt = nowIso()
        persist()
      },
      LocalApiStatus: async () => localStatusPayload(),
      LocalApiSetPort: async (port: number) => {
        if (localApiEnabled) fail('MF-MCP-INVALID_REQUEST', 'Nonaktifkan Local API sebelum mengubah port.', { field: 'port' })
        localApiPort = validatePort(port, 'Port Local API')
        persist()
        return localStatusPayload()
      },
      LocalApiEnable: async (port: number) => {
        const p = Number(port) > 0 ? Number(port) : localApiPort
        localApiPort = validatePort(p, 'Port Local API')
        localApiEnabled = true
        persist()
        return localStatusPayload()
      },
      LocalApiDisable: async () => {
        localApiEnabled = false
        persist()
        return localStatusPayload()
      },
      LocalApiTokenGenerate: async (input: { label?: string; scopes?: string; projectId?: string }) => {
        const label = trimText(input?.label) || 'Token Local API'
        const scopes = trimText(input?.scopes) || 'read'
        if (!['read', 'write', 'read_write'].includes(scopes)) fail('MF-VAL-400', 'Scope token harus read, write, atau read_write.', { field: 'scopes' })
        const projectId = trimText(input?.projectId)
        if (projectId) findProject(projectId)
        const row: MockTokenRow = { id: nextId('latok'), label, scopes, projectId, revokedAt: '', lastUsedAt: '', createdAt: nowIso() }
        localApiTokens.unshift(row)
        persist()
        return { token: `mflapi_mock_${row.id}_rahasia-sekali`, ...tokenRowView(row, 'mflapi_••••••••') }
      },
      LocalApiTokensList: async () => localApiTokens.map((t) => tokenRowView(t, 'mflapi_••••••••')),
      LocalApiTokenRevoke: async (id: string) => {
        const row = localApiTokens.find((t) => t.id === id)
        if (!row) fail('MF-DB-404', 'Token Local API tidak ditemukan.')
        if (!row!.revokedAt) row!.revokedAt = nowIso()
        persist()
      },
      OpenCodeStatus: async () => openCodeStatusPayload(),
      OpenCodeSetEnabled: async (enabled: boolean) => {
        openCodeEnabled = Boolean(enabled)
        persist()
        return openCodeStatusPayload()
      },
      AgentEnginesList: async () => [
        {
          engineId: 'native', displayName: 'Native Agent', streaming: false,
          toolEvents: true, fileChanges: true, terminal: true, git: true, available: true,
        },
        {
          engineId: 'opencode', displayName: 'OpenCode', streaming: true,
          toolEvents: true, fileChanges: true, terminal: true, git: true,
          available: openCodeEnabled,
          unavailableReason: openCodeEnabled ? '' : 'Fitur eksperimental OpenCode dinonaktifkan (Settings → Agent).',
        },
      ],
      AgentTaskStart: async (projectId: string, input: Record<string, unknown>) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const instruction = trimText(input?.instruction)
        if (!instruction) fail('MF-VAL-400', 'Instruksi wajib diisi.', { field: 'instruction' })
        const engineId = trimText(input?.engineId) || 'native'
        if (engineId !== 'native') fail('MF-AI-UNSUPPORTED', 'Engine agent tidak tersedia: ' + engineId, { field: 'engineId' })
        const level = Number(input?.permissionLevel ?? 2)
        if (![1, 2, 3].includes(level)) fail('MF-VAL-400', 'Level izin agent harus L1, L2, atau L3.', { field: 'permissionLevel' })
        const taskId = nextId('aitask')
        if (input?.prepareBranch === true) {
          const g = gitFor(d)
          if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
          const clean = g.staged.length === 0 && g.unstaged.length === 0 && g.untracked.length === 0 && g.conflicts.length === 0
          if (!clean) fail('MF-GIT-DIRTY', 'Working tree memiliki perubahan pengguna yang belum di-commit.', { field: 'workspace' })
          const branchName = 'myflow/task-' + taskId
          if (g.branches.some((b) => b.name === branchName)) fail('MF-GIT-EXISTS', 'Branch task sudah ada: ' + branchName)
          for (const b of g.branches) b.current = false
          g.branches.push({ name: branchName, current: true, commit: g.commits[0]?.hash ?? '' })
          g.branch = branchName
          addActivity(p.id, 'git.task_branch')
        }
        const now = nowIso()
        const approvalId = nextId('appr')
        const task: MockTask = {
          id: taskId, projectId: p.id, agentId: 'native', engine: 'native', taskType: 'agent_task',
          permissionLevel: level, status: 'waiting_approval', instruction, contextHash: 'sha256:mock',
          contextJson: '{}', inputSummary: instruction.slice(0, 500), changedFiles: [], commandHistory: [],
          testResults: [], finalSummary: '', createdAt: now, startedAt: now, finishedAt: '', updatedAt: now,
          agentEvents: [
            { seq: 1, type: 'task.status', payload: { from: 'queued', to: 'running' } },
            { seq: 2, type: 'task.context', payload: { context_hash: 'sha256:mock', input_summary: instruction.slice(0, 200) } },
            { seq: 3, type: 'task.log', payload: { message: 'Menyusun rencana agent…' } },
            { seq: 4, type: 'tool.activity', payload: { tool: 'fs.read', title: 'Baca file', target: 'src/app.ts', level: 'L1_READ', approved: false, status: 'ok', output: '1\tisi lama' } },
            { seq: 5, type: 'task.status', payload: { from: 'running', to: 'waiting_approval' } },
            { seq: 6, type: 'approval.request', payload: { approvalId, actionType: 'terminal.exec', target: 'npm test', level: 'L4_PROTECTED', risk: 'high' } },
          ],
        }
        taskRows.unshift(task)
        approvalRows.push({
          id: approvalId, projectId: p.id, taskId, actionType: 'terminal.exec', actionHash: 'sha256:mock',
          action: { type: 'terminal.exec', projectId: p.id, taskId, target: 'npm test', params: { command: 'npm test' } },
          target: 'npm test', level: 'L4_PROTECTED', risk: 'high', status: 'pending',
          requestedAt: now, decidedAt: '', decidedNote: '', expiresAt: new Date(Date.now() + 15 * 60 * 1000).toISOString(),
        })
        addActivity(p.id, 'ai.task.create')
        persist()
        return clone({ ...task, contextJson: '' })
      },
      AgentTaskEvents: async (projectId: string, taskId: string, afterSeq: number) => {
        const p = findProject(projectId)
        const t = taskRows.find((x) => x.id === taskId && x.projectId === p.id)
        if (!t) fail('MF-AI-TASK_NOT_FOUND', 'Task AI tidak ditemukan.')
        const list = (t!.agentEvents ?? []).filter((ev) => ev.seq > (afterSeq ?? 0)).map((ev) => ({
          id: 'evt-mock-' + t!.id + '-' + ev.seq, projectId: p.id, taskId: t!.id, seq: ev.seq,
          type: ev.type, payload: clone(ev.payload), createdAt: t!.updatedAt,
        }))
        return clone(list)
      },
      GitTaskBranchCreate: async (projectId: string, taskId: string) => {
        const p = findProject(projectId)
        const d = domainFor(p)
        const g = gitFor(d)
        if (!g.initialized) fail('MF-GIT-NOT_REPO', 'Folder workspace belum merupakan repositori Git.')
        const id = trimText(taskId)
        if (!id || !/^[A-Za-z0-9._-]{1,80}$/.test(id)) fail('MF-VAL-400', 'Task ID tidak valid untuk nama branch.', { field: 'taskId' })
        const clean = g.staged.length === 0 && g.unstaged.length === 0 && g.untracked.length === 0 && g.conflicts.length === 0
        if (!clean) fail('MF-GIT-DIRTY', 'Working tree memiliki perubahan pengguna yang belum di-commit.', { field: 'workspace' })
        const name = 'myflow/task-' + id
        if (g.branches.some((b) => b.name === name)) fail('MF-GIT-EXISTS', 'Branch task sudah ada: ' + name, { field: 'taskId' })
        for (const b of g.branches) b.current = false
        const br = { name, current: true, commit: g.commits[0]?.hash ?? '' }
        g.branches.push(br)
        g.branch = name
        addActivity(p.id, 'git.task_branch')
        persist()
        return clone(br)
      },
      // --- sesi 18: Backup & Restore ---
      BackupsList: async () => clone(backups.map(backupView)),
      BackupCreate: async () => {
        const item = createMockBackup('manual')
        addActivity(projects[0]?.id ?? '', 'backup.create')
        persist()
        return backupView(item)
      },
      BackupDelete: async (file: string, confirm: boolean) => {
        if (!confirm) fail('MF-BKP-CONFIRM', 'Penghapusan backup memerlukan konfirmasi.')
        const idx = backups.findIndex((b) => b.file === file)
        if (idx < 0) fail('MF-BKP-NOT_FOUND', 'Backup tidak ditemukan.')
        backups.splice(idx, 1)
        addActivity(projects[0]?.id ?? '', 'backup.delete')
        persist()
        return undefined
      },
      BackupPickFile: async () => backupPickPath,
      BackupValidate: async (path: string) => validationForPath(path),
      BackupRestore: async (path: string, confirm: string) => {
        const v = validationForPath(path)
        if (trimText(confirm) !== String(v.projectCount)) {
          fail('MF-BKP-CONFIRM', 'Konfirmasi tidak cocok. Ketik jumlah proyek pada backup untuk melanjutkan.', { field: 'confirm' })
        }
        const pre = createMockBackup('pre_restore')
        const base = path.split(/[\\/]/).pop() ?? ''
        const item = backups.find((b) => b.file === base && b.snapshot)
        if (item?.snapshot) {
          projects = clone(item.snapshot.projects)
          domain = clone(item.snapshot.domain)
          projectSettings = clone(item.snapshot.projectSettings)
        }
        sessionCleared = true
        const invalidKeys = aiProviders.filter((p) => p.hasKey).map((p) => p.name)
        if (projects[0]) addActivity(projects[0].id, 'backup.restore')
        persist()
        return {
          restoredFrom: v.file,
          preRestoreBackup: backupView(pre),
          validation: v,
          projectCount: projects.length,
          schemaVersion: 14,
          providersKeyInvalid: invalidKeys,
          reloginRequired: true,
        }
      },
      BackupSettingsGet: async () => backupSettingsPayload(),
      BackupSettingsSet: async (input: { autoEnabled: boolean; intervalHours: number; retention: number }) => {
        if (!(input.intervalHours >= 1 && input.intervalHours <= 720)) {
          fail('MF-VAL-400', 'Interval backup harus antara 1 dan 720 jam.', { field: 'intervalHours' })
        }
        if (!(input.retention >= 1 && input.retention <= 100)) {
          fail('MF-VAL-400', 'Retensi backup harus antara 1 dan 100.', { field: 'retention' })
        }
        backupSettings = { autoEnabled: !!input.autoEnabled, intervalHours: input.intervalHours, retention: input.retention }
        addActivity(projects[0]?.id ?? '', 'backup.settings.update')
        persist()
        return backupSettingsPayload()
      },
      // --- sesi 18: Import / Export ---
      ExportProject: async (projectId: string, sections: string[], format: string) => {
        const project = findProject(projectId)
        const validFormats = ['json', 'markdown', 'html', 'zip', 'sql', 'openapi', 'git']
        if (!validFormats.includes(format)) fail('MF-VAL-400', 'Format export tidak didukung: ' + format, { field: 'format' })
        const allowed = ['entire', 'requirements', 'architecture', 'design', 'uiux', 'backend', 'ai_context', 'knowledge']
        const list = Array.isArray(sections) ? sections : []
        if (list.length === 0) fail('MF-VAL-400', 'Pilih minimal satu bagian untuk diekspor.', { field: 'sections' })
        for (const sec of list) {
          if (!allowed.includes(sec)) fail('MF-VAL-400', 'Bagian export tidak dikenal: ' + sec, { field: 'sections' })
        }
        const extMap: Record<string, string> = {
          json: 'json', markdown: 'md', html: 'html', zip: 'zip', sql: 'sql', openapi: 'json', git: 'zip',
        }
        const slug = project.name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'project'
        const label = list.length === 1 ? list[0] : list.includes('entire') ? 'entire' : 'multiple'
        const stamp = new Date().toISOString().replace(/[-:TZ.]/g, '').slice(0, 14)
        const fileName = `myflow-${slug}-${label}-${stamp}.${extMap[format]}`
        exportSeq++
        addActivity(projectId, 'export.project')
        persist()
        return `C:\\mock\\exports\\${fileName}`
      },
      ImportProjectPreview: async (sourcePath: string) => {
        const path = trimText(sourcePath) || 'C:\\mock\\exports\\import-proyek.zip'
        return {
          ...importPreviewPayload(),
          sourcePath: path,
          fileName: path.split(/[\\/]/).pop() ?? 'import-proyek.zip',
        }
      },
      ImportProject: async (sourcePath: string) => {
        const path = trimText(sourcePath) || 'C:\\mock\\exports\\import-proyek.zip'
        if (!path.toLowerCase().endsWith('.zip') && !path.toLowerCase().endsWith('.json')) {
          fail('MF-EXP-INVALID', 'File import tidak valid.')
        }
        const pv = importPreviewPayload()
        const id = nextId('proj')
        const now = nowIso()
        const tpl = templates[0]
        const project: MockProject = {
          id,
          userId: '',
          name: pv.project.name,
          description: pv.project.description,
          status: 'active',
          templateId: tpl.id,
          templateKey: tpl.templateKey,
          templateName: tpl.name,
          deletedAt: '',
          createdAt: now,
          updatedAt: now,
        }
        projects.unshift(project)
        domain[id] = emptyDomain()
        projectSettings[id] = {}
        addActivity(id, 'project.import')
        persist()
        return {
          projectId: id,
          projectName: project.name,
          status: 'active',
          sections: pv.sections,
          counts: pv.counts,
          warnings: pv.warnings,
          reindexed: true,
        }
      },
      // --- Convert proyek lama (sesi 21) ---
      ConvertGet: async (projectId: string) => clone(convertPayload(requireConversion(projectId))),
      ConvertStart: async (input: {
        sourceKind?: string
        name?: string
        description?: string
        gitUrl?: string
        sourcePath?: string
        targetPath?: string
      }) => {
        if (!input?.name || !input.name.trim()) fail('MF-VAL-400', 'Nama proyek wajib diisi.', { field: 'name' })
        const kind = input.sourceKind || 'existing'
        if (kind === 'clone' && (!input.gitUrl || !input.gitUrl.trim())) {
          fail('MF-VAL-400', 'URL repo wajib diisi.', { field: 'gitUrl' })
        }
        if ((kind === 'copy' || kind === 'existing') && (!input.sourcePath || !input.sourcePath.trim())) {
          fail('MF-VAL-400', 'Path folder wajib diisi.', { field: 'sourcePath' })
        }
        if ((kind === 'clone' || kind === 'copy') && (!input.targetPath || !input.targetPath.trim())) {
          fail('MF-VAL-400', 'Folder tujuan wajib diisi.', { field: 'targetPath' })
        }
        const tpl = templates.find((t) => t.templateKey === 'blank') ?? templates[0]
        const id = nextId('proj')
        const now = nowIso()
        const folderPath = kind === 'existing' ? input.sourcePath!.trim() : input.targetPath!.trim()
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
          folder: {
            id: nextId('folder'),
            projectId: id,
            path: folderPath,
            kind: kind === 'existing' ? 'connected' : 'created',
            isActive: true,
            isNetwork: false,
            createdAt: now,
            updatedAt: now,
          },
        }
        projects.unshift(project)
        domain[id] = emptyDomain()
        projectSettings[id] = {}
        addActivity(id, 'convert.start')
        const conv: MockConversion = {
          id: nextId('conv'),
          projectId: id,
          sourceKind: kind,
          sourceRef: kind === 'clone' ? input.gitUrl!.trim() : input.sourcePath!.trim(),
          targetPath: input.targetPath ?? '',
          status: 'ready',
          pointers: { idea: [{ relPath: 'README.md', lineStart: 1, note: 'ringkasan proyek' }] },
        }
        conversions[id] = conv
        persist()
        return { project: clone(project), conversion: clone(convertPayload(conv)) }
      },
      ConvertStartAnalysis: async (projectId: string) => {
        const conv = requireConversion(projectId)
        conv.status = 'ready'
        conv.steps = mockConvertNoAiSteps()
        persist()
        return clone(convertPayload(conv))
      },
      ConvertRetryStep: async (projectId: string, step: string) => {
        const conv = requireConversion(projectId)
        const steps = conv.steps ?? mockConvertNoAiSteps()
        const idx = steps.findIndex((st) => st.step === step)
        if (idx < 0) fail('MF-VAL-400', 'Langkah konversi tidak valid.', { field: 'step' })
        steps[idx] = { step, status: 'done', summary: { retried: true } }
        conv.steps = steps
        persist()
        return clone(convertPayload(conv))
      },
      ConvertCancel: async (projectId: string) => {
        const conv = requireConversion(projectId)
        conv.status = 'cancelled'
        conv.steps = (conv.steps ?? mockConvertNoAiSteps()).map((st) =>
          st.status === 'running' ? { ...st, status: 'cancelled' } : st,
        )
        persist()
        return clone(convertPayload(conv))
      },
      ConvertPointersList: async (projectId: string, module: string) => {
        const conv = requireConversion(projectId)
        const entries = module
          ? [[module, conv.pointers?.[module] ?? []] as const]
          : Object.entries(conv.pointers ?? {})
        const out: Array<Record<string, unknown>> = []
        let i = 0
        for (const [mod, list] of entries) {
          for (const p of list) {
            i++
            out.push({
              id: `ptr-${projectId}-${i}`,
              module: mod,
              entityType: mod === 'idea' ? 'project_idea' : 'ui_page',
              entityId: `entity-${mod}`,
              relPath: p.relPath,
              lineStart: p.lineStart ?? 0,
              lineEnd: 0,
              symbol: p.symbol ?? '',
              note: p.note ?? '',
            })
          }
        }
        return out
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

    if (!restored) {
      for (const p of seedArg.aiProviders ?? []) {
        const now = nowIso()
        aiProviders.push({
          id: p.id, kind: p.kind ?? 'openai_compatible', name: p.name, baseUrl: p.baseUrl ?? 'http://127.0.0.1:9',
          hasKey: p.hasKey ?? false, extra: {}, health: blankHealth(), lastTestedAt: '', createdAt: now, updatedAt: now,
        })
      }
      for (const m of seedArg.aiModels ?? []) {
        const now = nowIso()
        aiModels.push({
          id: m.id, providerId: m.providerId, modelId: m.modelId, displayName: m.displayName ?? m.modelId,
          contextBudget: 16000, maxOutputTokens: 4096, supportsJsonSchema: true, cost: {}, createdAt: now, updatedAt: now,
        })
      }
      for (const pid of Object.keys(seedArg.projectDefaults ?? {})) {
        projectSettingsFor(pid)['ai.default_model_id'] = seedArg.projectDefaults![pid]
      }
      persist()
    }

    w.go = { main: { App: api } }
  }, seed)
}
