import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router'
import { AuthLogout, SetSetting } from '../../../wailsjs/go/main/App'
import Sidebar from './Sidebar.vue'
import { useAuthStore } from '../../stores/auth'
import { useUiStore } from '../../stores/ui'
import { t as id } from '../../i18n/id'
import { t as en } from '../../i18n/en'
import { i18n, setI18nLocale } from '../../i18n'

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

const mockedLogout = vi.mocked(AuthLogout)
const mockedSetSetting = vi.mocked(SetSetting)

const Dummy = { template: '<div />' }
const routes: RouteRecordRaw[] = [
  { path: '/setup', name: 'setup', component: Dummy },
  { path: '/login', name: 'login', component: Dummy },
  { path: '/dashboard', name: 'dashboard', component: Dummy },
  { path: '/idea', name: 'idea', component: Dummy },
  { path: '/architecture', name: 'architecture', component: Dummy },
  { path: '/design-system', name: 'design-system', component: Dummy },
  { path: '/ui-ux', name: 'ui-ux', component: Dummy },
  { path: '/backend-wiring', name: 'backend-wiring', component: Dummy },
  { path: '/settings', name: 'settings', component: Dummy },
  { path: '/convert', name: 'convert', component: Dummy },
]

async function setup(slots?: Record<string, string>) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push('/dashboard')
  const auth = useAuthStore()
  auth.markAuthenticated('tengku')
  const wrapper = mount(Sidebar, {
    global: { plugins: [pinia, router] },
    slots,
  })
  return { wrapper, router, auth, pinia }
}

describe('Sidebar', () => {
  beforeEach(() => {
    mockedLogout.mockReset().mockResolvedValue(undefined)
    mockedSetSetting.mockReset().mockResolvedValue(undefined)
    setI18nLocale('id')
  })

  it('merender 6 menu bernomor plus tautan Convert dengan label i18n dan href yang benar', async () => {
    const { wrapper } = await setup()
    const links = wrapper.findAll('nav a')

    expect(links).toHaveLength(7)
    expect(links.map((l) => l.attributes('href'))).toEqual([
      '/dashboard',
      '/idea',
      '/architecture',
      '/design-system',
      '/ui-ux',
      '/backend-wiring',
      '/convert',
    ])
    expect(links[6].text()).toContain(id.nav.convert)
    expect(links[6].text()).not.toContain('07')

    const labels = [id.nav.dashboard, id.nav.idea, id.nav.architecture, id.nav.designSystem, id.nav.uiUx, id.nav.backendWiring]
    links.slice(0, 6).forEach((link, index) => {
      expect(link.text()).toContain(`0${index + 1}`)
      expect(link.text()).toContain(labels[index])
    })
    expect(links[0].attributes('aria-current')).toBe('page')
  })

  it('klik menu menavigasi ke rute tujuan dan memindahkan active state', async () => {
    const { wrapper, router } = await setup()
    const links = wrapper.findAll('nav a')

    await links[1].trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('idea')
    expect(links[1].attributes('aria-current')).toBe('page')
    expect(links[0].attributes('aria-current')).toBeUndefined()
  })

  it('menampilkan status proyek kosong dan akun pengguna di footer', async () => {
    const { wrapper } = await setup()
    const text = wrapper.text()

    expect(text).toContain(id.sidebar.projectLabel)
    expect(text).toContain(id.sidebar.noProject)
    expect(text).toContain('tengku')
    expect(wrapper.find('footer button').text()).toContain(id.sidebar.logout)
  })

  it('slot project-switcher dapat diisi komponen lain dan menggantikan status kosong', async () => {
    const { wrapper } = await setup({ 'project-switcher': '<div data-testid="custom-switcher">Proyek A</div>' })
    expect(wrapper.find('[data-testid="custom-switcher"]').text()).toBe('Proyek A')
    expect(wrapper.text()).not.toContain(id.sidebar.noProject)
  })

  it('switch locale mengubah label sidebar', async () => {
    const { wrapper } = await setup()
    const ui = useUiStore()

    await ui.setLocale('en')
    await nextTick()

    expect(i18n.global.locale.value).toBe('en')
    expect(wrapper.text()).toContain(en.nav.architecture)
    expect(wrapper.text()).toContain(en.sidebar.noProject)
    expect(wrapper.find('footer button').text()).toContain(en.sidebar.logout)
    expect(wrapper.text()).not.toContain(id.nav.architecture)
    expect(wrapper.text()).not.toContain(id.sidebar.noProject)
  })

  it('tombol logout memanggil AuthLogout dan kembali ke /login', async () => {
    const { wrapper, router, auth } = await setup()

    await wrapper.find('footer button').trigger('click')
    await flushPromises()

    expect(mockedLogout).toHaveBeenCalledTimes(1)
    expect(auth.authenticated).toBe(false)
    expect(router.currentRoute.value.name).toBe('login')
  })
})
