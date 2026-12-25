import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  AcceptanceCriteriaList,
  IdeaGet,
  IdeaSave,
  RequirementsList,
  UserStoriesList,
} from '../../wailsjs/go/main/App'
import { ProjectsList } from '../../wailsjs/go/main/App'
import type { idea, projects } from '../../wailsjs/go/models'
import IdeaView from './IdeaView.vue'
import { useProjectStore } from '../stores/project'
import { t as id } from '../i18n/id'
import { setI18nLocale } from '../i18n'

vi.mock('../../wailsjs/go/main/App', () => ({
  AcceptanceCriteriaCreate: vi.fn(),
  AcceptanceCriteriaDelete: vi.fn(),
  AcceptanceCriteriaList: vi.fn(),
  AcceptanceCriteriaUpdate: vi.fn(),
  DashboardSummary: vi.fn(),
  GetSetting: vi.fn(),
  IdeaGet: vi.fn(),
  IdeaSave: vi.fn(),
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
  RequirementsCreate: vi.fn(),
  RequirementsDelete: vi.fn(),
  RequirementsList: vi.fn(),
  RequirementsSetStatus: vi.fn(),
  RequirementsUpdate: vi.fn(),
  SetSetting: vi.fn(),
  UserStoriesCreate: vi.fn(),
  UserStoriesDelete: vi.fn(),
  UserStoriesList: vi.fn(),
  UserStoriesUpdate: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedRequirements = vi.mocked(RequirementsList)
const mockedStories = vi.mocked(UserStoriesList)
const mockedCriteria = vi.mocked(AcceptanceCriteriaList)
const mockedIdeaGet = vi.mocked(IdeaGet)
const mockedIdeaSave = vi.mocked(IdeaSave)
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

function emptyIdea(projectId: string): idea.Idea {
  return {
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
  } as unknown as idea.Idea
}

function req(reqId: string, title: string): idea.Requirement {
  return {
    id: reqId,
    projectId: 'p1',
    title,
    description: '',
    kind: 'functional',
    status: 'draft',
    source: 'user',
    version: 1,
    createdAt: '2026-12-24T00:00:00Z',
    updatedAt: '2026-12-24T00:00:00Z',
  } as unknown as idea.Requirement
}

function story(storyId: string, title: string): idea.UserStory {
  return {
    id: storyId,
    projectId: 'p1',
    requirementId: '',
    title,
    asA: 'pelanggan',
    iWant: 'masuk',
    soThat: 'pesanan tersimpan',
    priority: 'medium',
    status: 'draft',
    source: 'user',
    version: 1,
    createdAt: '',
    updatedAt: '',
  } as unknown as idea.UserStory
}

function ac(cid: string, given: string): idea.AcceptanceCriterion {
  return {
    id: cid,
    projectId: 'p1',
    requirementId: '',
    storyId: '',
    given,
    when: 'w',
    then: 't',
    status: 'draft',
    source: 'user',
    version: 1,
    createdAt: '',
    updatedAt: '',
  } as unknown as idea.AcceptanceCriterion
}

async function setup(projectList: projects.Project[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  mockedProjectsList.mockResolvedValueOnce(projectList)
  const store = useProjectStore()
  await store.loadProjects()
  const wrapper = mount(IdeaView, { global: { plugins: [pinia] } })
  await flushPromises()
  await flushPromises()
  return { wrapper, store }
}

describe('IdeaView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedProjectsList.mockReset().mockResolvedValue([])
    mockedRequirements.mockReset().mockResolvedValue([])
    mockedStories.mockReset().mockResolvedValue([])
    mockedCriteria.mockReset().mockResolvedValue([])
    mockedIdeaGet.mockReset().mockImplementation(async (projectId: string) => emptyIdea(projectId))
    mockedIdeaSave.mockReset().mockImplementation(async (projectId: string, input: idea.IdeaInput) =>
      ({ ...emptyIdea(projectId), ...input, status: 'complete' }) as unknown as idea.Idea,
    )
  })

  afterEach(() => {
    setI18nLocale('id')
  })

  it('tanpa proyek aktif menampilkan empty state jujur tanpa memanggil binding data', async () => {
    const { wrapper } = await setup([])

    expect(wrapper.text()).toContain(id.idea.noProjectTitle)
    expect(wrapper.text()).toContain(id.idea.noProjectBody)
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(0)
    expect(mockedRequirements).not.toHaveBeenCalled()
    expect(mockedIdeaGet).not.toHaveBeenCalled()
  })

  it('menampilkan empat tab, memuat gagasan proyek aktif, dan tab menampilkan daftar masing-masing', async () => {
    mockedRequirements.mockResolvedValue([req('r1', 'Login pengguna')])
    mockedStories.mockResolvedValue([story('s1', 'User story satu')])
    mockedCriteria.mockResolvedValue([ac('a1', 'given satu')])
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs.map((x) => x.text().replace(/\d+/g, '').trim())).toEqual([
      id.idea.tabs.idea,
      id.idea.tabs.requirements,
      id.idea.tabs.stories,
      id.idea.tabs.criteria,
      id.ai.idea.tab,
    ])
    expect(tabs[0].attributes('aria-selected')).toBe('true')
    expect(mockedRequirements).toHaveBeenCalledWith('p1', '', '')
    expect(mockedStories).toHaveBeenCalledWith('p1')
    expect(mockedCriteria).toHaveBeenCalledWith('p1')
    expect(mockedIdeaGet).toHaveBeenCalledWith('p1')
    // Area AI hanya catatan, tanpa tombol aktif.
    expect(wrapper.find('[data-idea-ai-actions]').text()).toContain(id.ai.idea.actionsLabel)

    await wrapper.find('[data-tab="requirements"]').trigger('click')
    expect(wrapper.text()).toContain('Login pengguna')

    await wrapper.find('[data-tab="stories"]').trigger('click')
    expect(wrapper.text()).toContain('User story satu')

    await wrapper.find('[data-tab="criteria"]').trigger('click')
    expect(wrapper.text()).toContain('given satu')
  })

  it('error memuat daftar menampilkan pesan dan Coba lagi memuat ulang', async () => {
    mockedRequirements
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'database sibuk' }))
      .mockResolvedValueOnce([req('r1', 'Pulih')])
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    await wrapper.find('[data-tab="requirements"]').trigger('click')
    expect(wrapper.text()).toContain(id.idea.loadError)
    expect(wrapper.text()).toContain('database sibuk')

    const retry = wrapper.findAll('button').find((b) => b.text() === id.common.retry)!
    await retry.trigger('click')
    await flushPromises()

    expect(mockedRequirements).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Pulih')
  })

  it('mengganti proyek aktif memuat ulang daftar dan gagasan proyek baru', async () => {
    mockedRequirements.mockImplementation(async (projectId: string) =>
      projectId === 'p1' ? [req('r1', 'Milik Alpha')] : [req('r2', 'Milik Beta')],
    )
    const { wrapper, store } = await setup([proj('p1', 'Alpha'), proj('p2', 'Beta')])

    expect(mockedIdeaGet).toHaveBeenLastCalledWith('p1')
    await wrapper.find('[data-tab="requirements"]').trigger('click')
    expect(wrapper.text()).toContain('Milik Alpha')

    await store.setActiveProject('p2')
    await flushPromises()
    await flushPromises()

    expect(mockedRequirements).toHaveBeenLastCalledWith('p2', '', '')
    expect(wrapper.text()).toContain('Milik Beta')
    expect(wrapper.text()).not.toContain('Milik Alpha')

    await wrapper.find('[data-tab="idea"]').trigger('click')
    await flushPromises()
    expect(mockedIdeaGet).toHaveBeenLastCalledWith('p2')
  })

  it('label tab mengikuti locale aktif', async () => {
    setI18nLocale('en')
    const { wrapper } = await setup([proj('p1', 'Toko Online')])

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs[0].text()).toContain('Idea')
    expect(tabs[1].text()).toContain('Requirements')
    expect(tabs[2].text()).toContain('User Stories')
    expect(tabs[3].text()).toContain('Acceptance Criteria')
  })
})
