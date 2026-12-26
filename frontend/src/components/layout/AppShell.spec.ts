import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router'
import { AuthLogout, GetSetting, ProjectsList, SetSetting } from '../../../wailsjs/go/main/App'
import AppShell from './AppShell.vue'
import { useAuthStore } from '../../stores/auth'
import { useUiStore } from '../../stores/ui'
import { i18n, setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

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

const mockedGetSetting = vi.mocked(GetSetting)
const mockedProjectsList = vi.mocked(ProjectsList)
const mockedSetSetting = vi.mocked(SetSetting)
const mockedLogout = vi.mocked(AuthLogout)

const Dummy = { template: '<div />' }
const routes: RouteRecordRaw[] = [
  { path: '/login', name: 'login', component: Dummy },
  { path: '/dashboard', name: 'dashboard', component: Dummy, meta: { titleKey: 'pages.dashboard.title' } },
  { path: '/idea', name: 'idea', component: Dummy, meta: { titleKey: 'pages.idea.title' } },
  { path: '/architecture', name: 'architecture', component: Dummy },
  { path: '/design-system', name: 'design-system', component: Dummy },
  { path: '/ui-ux', name: 'ui-ux', component: Dummy },
  { path: '/backend-wiring', name: 'backend-wiring', component: Dummy },
  { path: '/settings', name: 'settings', component: Dummy, meta: { titleKey: 'pages.settings.title' } },
  { path: '/convert', name: 'convert', component: Dummy, meta: { titleKey: 'pages.convert.title' } },
]

async function mountShell() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push('/dashboard')
  const auth = useAuthStore()
  auth.markAuthenticated('tengku')
  const wrapper = mount(AppShell, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { wrapper, router, auth, pinia }
}

describe('AppShell + Header', () => {
  beforeEach(() => {
    setI18nLocale('id')
    document.documentElement.dataset.theme = 'dark'
    mockedGetSetting.mockReset().mockResolvedValue('')
    mockedProjectsList.mockReset().mockResolvedValue([])
    mockedSetSetting.mockReset().mockResolvedValue(undefined)
    mockedLogout.mockReset().mockResolvedValue(undefined)
  })

  it('merender Sidebar, Header (judul halaman), dan konten rute', async () => {
    const { wrapper } = await mountShell()

    expect(wrapper.find('aside').exists()).toBe(true)
    expect(wrapper.find('header h1').text()).toBe(id.pages.dashboard.title)
    expect(wrapper.findAll('nav a')).toHaveLength(7)
  })

  it('memuat preferensi tema dan bahasa saat AppShell dipasang', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const router = createRouter({ history: createMemoryHistory(), routes })
    await router.push('/dashboard')
    useAuthStore().markAuthenticated('tengku')
    mockedGetSetting.mockImplementation(async (key: string) => {
      if (key === 'ui.theme') return 'light'
      if (key === 'ui.locale') return 'en'
      return ''
    })

    const wrapper = mount(AppShell, { global: { plugins: [pinia, router] } })
    await flushPromises()

    expect(document.documentElement.dataset.theme).toBe('light')
    expect(document.documentElement.lang).toBe('en')
    expect(wrapper.find('header h1').text()).toBe('Dashboard')
  })

  it('judul header mengikuti konteks rute', async () => {
    const { wrapper, router } = await mountShell()

    await router.push('/idea')
    await flushPromises()

    expect(wrapper.find('header h1').text()).toBe(id.pages.idea.title)
  })

  it('membuka dan menutup ActivityPanel dari tombol Activity', async () => {
    const { wrapper } = await mountShell()
    const activityLabel = i18n.global.t('header.activityBadge', { count: 0 })
    const button = wrapper.find(`button[aria-label="${activityLabel}"]`)

    expect(button.exists()).toBe(true)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)

    await button.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    expect(wrapper.text()).toContain(id.activity.tasksEmpty)

    await wrapper.find(`button[aria-label="${id.activity.close}"]`).trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('badge Activity mengikuti jumlah task/approval di store', async () => {
    const { wrapper } = await mountShell()
    const ui = useUiStore()
    ui.activityCount = 3
    await nextTick()

    const label = i18n.global.t('header.activityBadge', { count: 3 })
    const button = wrapper.find(`button[aria-label="${label}"]`)
    expect(button.exists()).toBe(true)
    expect(button.text()).toContain('3')
  })

  it('toggle tema mengubah data-theme dan menyimpan app_settings', async () => {
    const { wrapper } = await mountShell()
    const toggle = wrapper.find(`button[aria-label="${id.header.themeToLight}"]`)

    await toggle.trigger('click')
    await flushPromises()

    expect(document.documentElement.dataset.theme).toBe('light')
    expect(mockedSetSetting).toHaveBeenCalledWith('ui.theme', 'light')
    expect(wrapper.find(`button[aria-label="${id.header.themeToDark}"]`).exists()).toBe(true)
  })

  it('tombol Settings menuju /settings', async () => {
    const { wrapper, router } = await mountShell()

    await wrapper.find(`a[aria-label="${id.header.settings}"]`).trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('settings')
    expect(wrapper.find('header h1').text()).toBe(id.pages.settings.title)
  })

  it('menu pengguna menampilkan username dan logout mengakhiri sesi', async () => {
    const { wrapper, router, auth } = await mountShell()

    await wrapper.find(`button[aria-label="${id.header.userMenu}"]`).trigger('click')
    await nextTick()

    const menu = wrapper.find('[role="menu"]')
    expect(menu.exists()).toBe(true)
    expect(menu.text()).toContain('tengku')
    expect(menu.text()).toContain(i18n.global.t('header.signedInAs', { username: 'tengku' }))

    await menu.find('[role="menuitem"]').trigger('click')
    await flushPromises()

    expect(mockedLogout).toHaveBeenCalledTimes(1)
    expect(auth.authenticated).toBe(false)
    expect(router.currentRoute.value.name).toBe('login')
  })

  it('menu pengguna tertutup dengan Escape dan klik di luar', async () => {
    const { wrapper } = await mountShell()
    const button = wrapper.find(`button[aria-label="${id.header.userMenu}"]`)

    await button.trigger('click')
    expect(wrapper.find('[role="menu"]').exists()).toBe(true)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)

    await button.trigger('click')
    expect(wrapper.find('[role="menu"]').exists()).toBe(true)

    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await nextTick()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })
})
