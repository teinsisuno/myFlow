import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ActivityPanel from './ActivityPanel.vue'
import { useUiStore } from '../../stores/ui'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  AuthStatus: vi.fn(),
  AuthLogin: vi.fn(),
  AuthSetup: vi.fn(),
  AuthLogout: vi.fn(),
  GetSetting: vi.fn(),
  SetSetting: vi.fn(),
  DashboardSummary: vi.fn(),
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
}))

enableAutoUnmount(afterEach)

async function openPanel() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const ui = useUiStore()
  ui.openActivityPanel()
  const wrapper = mount(ActivityPanel, { global: { plugins: [pinia] }, attachTo: document.body })
  await flushPromises()
  return { wrapper, ui }
}

describe('ActivityPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
  })

  it('dirender sebagai dialog dengan judul dan tab Task/Approval', async () => {
    const { wrapper } = await openPanel()
    const dialog = wrapper.find('[role="dialog"]')

    expect(dialog.exists()).toBe(true)
    expect(dialog.attributes('aria-modal')).toBe('true')
    expect(dialog.attributes('aria-label')).toBe(id.activity.title)

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(2)
    expect(tabs[0].text()).toBe(id.activity.tabTasks)
    expect(tabs[1].text()).toBe(id.activity.tabApprovals)
    expect(tabs[0].attributes('aria-selected')).toBe('true')
    expect(tabs[1].attributes('aria-selected')).toBe('false')
  })

  it('menampilkan empty state jujur untuk Task dan Approval', async () => {
    const { wrapper } = await openPanel()

    expect(wrapper.text()).toContain(id.activity.tasksEmpty)
    expect(wrapper.text()).toContain(id.activity.tasksEmptyHint)
    expect(wrapper.text()).not.toContain(id.activity.approvalsEmpty)

    await wrapper.findAll('[role="tab"]')[1].trigger('click')

    expect(wrapper.text()).toContain(id.activity.approvalsEmpty)
    expect(wrapper.text()).toContain(id.activity.approvalsEmptyHint)
    expect(wrapper.text()).not.toContain(id.activity.tasksEmpty)
    expect(wrapper.findAll('[role="tab"]')[1].attributes('aria-selected')).toBe('true')
  })

  it('tombol tutup menutup panel melalui store', async () => {
    const { wrapper, ui } = await openPanel()
    const closeButton = wrapper.find(`button[aria-label="${id.activity.close}"]`)
    expect(closeButton.exists()).toBe(true)

    await closeButton.trigger('click')

    expect(ui.activityPanelOpen).toBe(false)
  })

  it('klik backdrop menutup panel', async () => {
    const { wrapper, ui } = await openPanel()

    await wrapper.find('.inset-0').trigger('click')

    expect(ui.activityPanelOpen).toBe(false)
  })

  it('tombol Escape menutup panel', async () => {
    const { ui } = await openPanel()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))

    expect(ui.activityPanelOpen).toBe(false)
  })

  it('memindahkan fokus ke tombol tutup saat panel terbuka', async () => {
    const { wrapper } = await openPanel()
    const closeButton = wrapper.find(`button[aria-label="${id.activity.close}"]`)
    expect(document.activeElement).toBe(closeButton.element)
  })

  it('tidak memiliki tombol aksi palsu di empty state', async () => {
    const { wrapper } = await openPanel()
    const buttons = wrapper.findAll('button')
    // hanya tombol tutup + 2 tab
    expect(buttons).toHaveLength(3)
  })
})
