import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  ArchitectureDiagramsList,
  ArchitectureMessagesList,
  ArchitectureModulesList,
  DecisionsList,
  ProjectsList,
} from '../../wailsjs/go/main/App'
import type { architecture, projects } from '../../wailsjs/go/models'
import ArchitectureView from './ArchitectureView.vue'
import { useProjectStore } from '../stores/project'
import { t as id } from '../i18n/id'
import { setI18nLocale } from '../i18n'

vi.mock('../../wailsjs/go/main/App', () => ({
  ArchitectureDiagramCreate: vi.fn(),
  ArchitectureDiagramDelete: vi.fn(),
  ArchitectureDiagramUpdate: vi.fn(),
  ArchitectureDiagramsList: vi.fn(),
  ArchitectureExport: vi.fn(),
  ArchitectureMessageAppend: vi.fn(),
  ArchitectureMessagesList: vi.fn(),
  ArchitectureModuleCreate: vi.fn(),
  ArchitectureModuleDelete: vi.fn(),
  ArchitectureModuleUpdate: vi.fn(),
  ArchitectureModulesList: vi.fn(),
  DashboardSummary: vi.fn(),
  DecisionsCompare: vi.fn(),
  DecisionsCreate: vi.fn(),
  DecisionsDelete: vi.fn(),
  DecisionsList: vi.fn(),
  DecisionsSetStatus: vi.fn(),
  DecisionsUnlock: vi.fn(),
  DecisionsUpdate: vi.fn(),
  GetSetting: vi.fn(),
  ProjectArchive: vi.fn(),
  ProjectCreate: vi.fn(),
  ProjectDelete: vi.fn(),
  ProjectDuplicate: vi.fn(),
  ProjectFolderConnect: vi.fn(),
  ProjectFolderCreate: vi.fn(),
  ProjectFolderDetach: vi.fn(),
  ProjectFolderScan: vi.fn(),
  ProjectGet: vi.fn(),
  ProjectPurge: vi.fn(),
  ProjectRestore: vi.fn(),
  ProjectTemplateDelete: vi.fn(),
  ProjectTemplateSave: vi.fn(),
  ProjectUpdate: vi.fn(),
  ProjectsList: vi.fn(),
  ProjectsTemplates: vi.fn(),
  SetSetting: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedMessages = vi.mocked(ArchitectureMessagesList)
const mockedDecisions = vi.mocked(DecisionsList)
const mockedModules = vi.mocked(ArchitectureModulesList)
const mockedDiagrams = vi.mocked(ArchitectureDiagramsList)
const mockedProjectsList = vi.mocked(ProjectsList)

function proj(projId: string, name: string): projects.Project {
  return {
    id: projId,
    userId: '',
    name,
    description: '',
    status: 'active',
    templateId: 't1',
    templateKey: 'blank',
    templateName: 'Blank Project',
    deletedAt: '',
    createdAt: '',
    updatedAt: '',
  } as unknown as projects.Project
}

function message(msgId: string, content: string, projectId = 'p1'): architecture.Message {
  return {
    id: msgId,
    projectId,
    sessionId: '',
    role: 'user',
    content,
    meta: {},
    createdAt: '2026-12-24T10:00:00Z',
  } as unknown as architecture.Message
}

function decision(decId: string, title: string, projectId = 'p1'): architecture.Decision {
  return {
    id: decId,
    projectId,
    decisionCode: 'ADR-001',
    title,
    description: '',
    rationale: '',
    alternatives: [],
    status: 'draft',
    version: 1,
    createdAt: '',
    updatedAt: '',
    approvedAt: '',
    lockedAt: '',
  } as unknown as architecture.Decision
}

function module(modId: string, name: string, projectId = 'p1'): architecture.Module {
  return {
    id: modId,
    projectId,
    name,
    description: '',
    responsibility: '',
    dependsOn: [],
    createdAt: '',
    updatedAt: '',
  } as unknown as architecture.Module
}

function diagram(diagId: string, title: string, projectId = 'p1'): architecture.Diagram {
  return {
    id: diagId,
    projectId,
    title,
    kind: 'mermaid',
    source: 'graph TD',
    createdAt: '',
    updatedAt: '',
  } as unknown as architecture.Diagram
}

async function setup(projectList: projects.Project[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedProjectsList.mockResolvedValueOnce(projectList)
  const store = useProjectStore()
  await store.loadProjects()
  const wrapper = mount(ArchitectureView, { global: { plugins: [pinia] } })
  await flushPromises()
  await flushPromises()
  return { wrapper, store }
}

describe('ArchitectureView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedProjectsList.mockReset().mockResolvedValue([])
    mockedMessages.mockReset().mockResolvedValue([])
    mockedDecisions.mockReset().mockResolvedValue([])
    mockedModules.mockReset().mockResolvedValue([])
    mockedDiagrams.mockReset().mockResolvedValue([])
  })

  afterEach(() => {
    setI18nLocale('id')
  })

  it('tanpa proyek aktif menampilkan empty state jujur tanpa memanggil binding arsitektur', async () => {
    const { wrapper } = await setup([])

    expect(wrapper.text()).toContain(id.architecture.noProjectTitle)
    expect(wrapper.text()).toContain(id.architecture.noProjectBody)
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(0)
    expect(mockedMessages).not.toHaveBeenCalled()
    expect(mockedDecisions).not.toHaveBeenCalled()
  })

  it('memuat chat & panel kanan proyek aktif lalu berpindah tab kanan', async () => {
    mockedMessages.mockResolvedValue([message('m1', 'Gunakan **PostgreSQL**')])
    mockedDecisions.mockResolvedValue([decision('d1', 'Pakai SQLite')])
    mockedModules.mockResolvedValue([module('mod1', 'Auth')])
    mockedDiagrams.mockResolvedValue([diagram('dg1', 'Alur login')])
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    expect(mockedMessages).toHaveBeenCalledWith('p1', '')
    expect(mockedDecisions).toHaveBeenCalledWith('p1', '')
    expect(mockedModules).toHaveBeenCalledWith('p1')
    expect(mockedDiagrams).toHaveBeenCalledWith('p1')

    // Kiri: chat dengan pesan tersanitasi + catatan AI.
    expect(wrapper.find('[data-message-id="m1"]').html()).toContain('<strong>PostgreSQL</strong>')
    expect(wrapper.find('#arch-chat-input').exists()).toBe(true)
    expect(wrapper.find('[data-action="decision-from-message"]').exists()).toBe(true)

    // Kanan: tab Decisions default aktif.
    const rightTabs = wrapper.findAll('[role="tab"]')
    expect(rightTabs.map((t) => t.attributes('data-right-tab'))).toEqual([
      'decisions',
      'modules',
      'diagrams',
      'export',
      'ai',
    ])
    expect(wrapper.find('[data-right-tab="decisions"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.text()).toContain('Pakai SQLite')

    await wrapper.find('[data-right-tab="modules"]').trigger('click')
    expect(wrapper.text()).toContain('Auth')

    await wrapper.find('[data-right-tab="diagrams"]').trigger('click')
    expect(wrapper.text()).toContain('Alur login')
    expect(wrapper.find('[data-diagram-source]').text()).toContain('graph TD')

    await wrapper.find('[data-right-tab="export"]').trigger('click')
    expect(wrapper.find('[data-export="markdown"]').exists()).toBe(true)
    expect(wrapper.find('[data-export="json"]').exists()).toBe(true)
  })

  it('error memuat daftar ditampilkan dan Coba lagi memuat ulang', async () => {
    mockedDecisions
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'database sibuk' }))
      .mockResolvedValueOnce([decision('d1', 'Pulih')])
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    expect(wrapper.text()).toContain(id.architecture.loadError)
    expect(wrapper.text()).toContain('database sibuk')

    const retry = wrapper.findAll('button').filter((b) => b.text() === id.common.retry)
    expect(retry.length).toBeGreaterThan(0)
    await retry[0].trigger('click')
    await flushPromises()

    expect(mockedDecisions).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Pulih')
  })

  it('mengganti proyek aktif memuat ulang chat dan panel untuk proyek baru', async () => {
    mockedMessages.mockImplementation(async (projectId: string) =>
      projectId === 'p1' ? [message('m1', 'Pesan Alpha', 'p1')] : [message('m2', 'Pesan Beta', 'p2')],
    )
    mockedDecisions.mockImplementation(async (projectId: string) =>
      projectId === 'p1' ? [decision('d1', 'Keputusan Alpha', 'p1')] : [decision('d2', 'Keputusan Beta', 'p2')],
    )
    const { wrapper, store } = await setup([proj('p1', 'Alpha'), proj('p2', 'Beta')])

    expect(wrapper.text()).toContain('Pesan Alpha')
    expect(wrapper.text()).toContain('Keputusan Alpha')

    await store.setActiveProject('p2')
    await flushPromises()
    await flushPromises()

    expect(mockedMessages).toHaveBeenLastCalledWith('p2', '')
    expect(mockedDecisions).toHaveBeenLastCalledWith('p2', '')
    expect(wrapper.text()).toContain('Pesan Beta')
    expect(wrapper.text()).toContain('Keputusan Beta')
    expect(wrapper.text()).not.toContain('Pesan Alpha')
    expect(wrapper.text()).not.toContain('Keputusan Alpha')
  })
})
