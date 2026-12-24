import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import { AuthLogin, AuthLogout, AuthSetup, AuthStatus, GetAppInfo, GetSetting, ProjectsList, SetSetting } from '../wailsjs/go/main/App'
import type { appmeta, auth } from '../wailsjs/go/models'
import App from './App.vue'
import { createAppRouter } from './router'
import { setI18nLocale } from './i18n'
import { t as id } from './i18n/id'

vi.mock('../wailsjs/go/main/App', () => ({
  AuthStatus: vi.fn(),
  AuthLogin: vi.fn(),
  AuthSetup: vi.fn(),
  AuthLogout: vi.fn(),
  GetAppInfo: vi.fn(),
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

const mockedStatus = vi.mocked(AuthStatus)
const mockedLogin = vi.mocked(AuthLogin)
const mockedSetup = vi.mocked(AuthSetup)
const mockedLogout = vi.mocked(AuthLogout)
const mockedGetAppInfo = vi.mocked(GetAppInfo)
const mockedGetSetting = vi.mocked(GetSetting)
const mockedProjectsList = vi.mocked(ProjectsList)
const mockedSetSetting = vi.mocked(SetSetting)

const appInfo = {
  name: 'MyFlow',
  version: '1.2.3',
  platform: 'windows/amd64',
  dataDir: 'C:\\data',
  dbPath: 'C:\\data\\myflow.db',
  logsDir: 'C:\\logs',
  schemaVersion: 13,
  dbOk: true,
} as unknown as appmeta.AppInfo

interface BackendState {
  needsSetup: boolean
  authed: boolean
}

let backend: BackendState

function statusResult(): auth.StatusResult {
  return {
    needsSetup: backend.needsSetup,
    authenticated: backend.authed,
    username: backend.authed ? 'tengku' : '',
  } as unknown as auth.StatusResult
}

async function settle() {
  await flushPromises()
  await flushPromises()
  await flushPromises()
}

async function mountApp() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createAppRouter(createMemoryHistory())
  await router.push('/')
  await settle()
  const wrapper = mount(App, { global: { plugins: [pinia, router] } })
  await settle()
  return { wrapper, router, pinia }
}

describe('App (alur autentikasi + App Shell)', () => {
  beforeEach(() => {
    setI18nLocale('id')
    document.documentElement.dataset.theme = 'dark'
    backend = { needsSetup: false, authed: false }

    mockedStatus.mockReset().mockImplementation(async () => statusResult())
    mockedLogin.mockReset().mockImplementation(async (_username: string, password: string) => {
      if (password !== 'rahasia-kuat-123') {
        throw JSON.stringify({ code: 'MF-AUTH-401', message: 'Username atau password salah' })
      }
      backend.authed = true
      return statusResult()
    })
    mockedSetup.mockReset().mockImplementation(async (username: string) => {
      backend.needsSetup = false
      backend.authed = true
      return { needsSetup: false, authenticated: true, username } as unknown as auth.StatusResult
    })
    mockedLogout.mockReset().mockImplementation(async () => {
      backend.authed = false
    })
    mockedGetAppInfo.mockReset().mockResolvedValue(appInfo)
    mockedGetSetting.mockReset().mockResolvedValue('')
    mockedProjectsList.mockReset().mockResolvedValue([])
    mockedSetSetting.mockReset().mockResolvedValue(undefined)
  })

  it('login berhasil membawa pengguna ke /dashboard dalam App Shell, logout kembali ke /login', async () => {
    const { wrapper, router } = await mountApp()

    expect(router.currentRoute.value.name).toBe('login')
    expect(wrapper.find('#login-username').exists()).toBe(true)

    await wrapper.find('#login-username').setValue('tengku')
    await wrapper.find('#login-password').setValue('rahasia-kuat-123')
    await wrapper.find('form').trigger('submit')
    await settle()

    expect(router.currentRoute.value.path).toBe('/dashboard')
    expect(wrapper.find('header h1').text()).toBe(id.pages.dashboard.title)
    expect(wrapper.findAll('nav a')).toHaveLength(6)
    expect(wrapper.text()).toContain(id.nav.backendWiring)
    expect(mockedGetSetting).toHaveBeenCalledWith('ui.theme')
    expect(mockedGetSetting).toHaveBeenCalledWith('ui.locale')

    await wrapper.find('footer button').trigger('click')
    await settle()

    expect(mockedLogout).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.name).toBe('login')
    expect(wrapper.find('#login-username').exists()).toBe(true)
  })

  it('login gagal menampilkan pesan error dan tetap di /login', async () => {
    const { wrapper, router } = await mountApp()

    await wrapper.find('#login-username').setValue('tengku')
    await wrapper.find('#login-password').setValue('salah')
    await wrapper.find('form').trigger('submit')
    await settle()

    expect(router.currentRoute.value.name).toBe('login')
    expect(wrapper.find('[role="alert"]').text()).toBe('Username atau password salah')
  })

  it('first-run: setup akun lalu masuk ke /dashboard', async () => {
    backend.needsSetup = true
    const { wrapper, router } = await mountApp()

    expect(router.currentRoute.value.name).toBe('setup')
    expect(wrapper.find('#setup-username').exists()).toBe(true)

    await wrapper.find('#setup-username').setValue('tengku')
    await wrapper.find('#setup-password').setValue('rahasia-kuat-123')
    await wrapper.find('#setup-confirm').setValue('rahasia-kuat-123')
    await wrapper.find('form').trigger('submit')
    await settle()

    expect(mockedSetup).toHaveBeenCalledWith('tengku', 'rahasia-kuat-123')
    expect(router.currentRoute.value.path).toBe('/dashboard')
    expect(wrapper.findAll('nav a')).toHaveLength(6)
  })

  it('semua enam menu dapat diklik dan judul halaman berganti', async () => {
    backend.authed = true
    const { wrapper, router } = await mountApp()
    const links = wrapper.findAll('nav a')

    const expected = [
      ['dashboard', id.pages.dashboard.title],
      ['idea', id.pages.idea.title],
      ['architecture', id.pages.architecture.title],
      ['design-system', id.pages.designSystem.title],
      ['ui-ux', id.pages.uiUx.title],
      ['backend-wiring', id.pages.backendWiring.title],
    ] as const

    for (let i = 0; i < expected.length; i++) {
      const [name, title] = expected[i]
      await links[i].trigger('click')
      await settle()
      expect(router.currentRoute.value.name).toBe(name)
      expect(wrapper.find('header h1').text()).toBe(title)
    }
  })

  it('error fatal saat start menampilkan layar error dan tombol Coba lagi memulihkan', async () => {
    mockedStatus.mockRejectedValue(
      JSON.stringify({ code: 'MF-APP-500', message: 'aplikasi gagal diinisialisasi' }),
    )
    const { wrapper, router } = await mountApp()

    expect(wrapper.text()).toContain(id.errors.fatalTitle)
    expect(wrapper.text()).toContain('aplikasi gagal diinisialisasi')

    backend.authed = true
    mockedStatus.mockImplementation(async () => statusResult())
    const retryButton = wrapper.findAll('button').find((b) => b.text() === id.errors.retry)
    expect(retryButton).toBeDefined()
    await retryButton!.trigger('click')
    await settle()

    expect(router.currentRoute.value.path).toBe('/dashboard')
    expect(wrapper.findAll('nav a')).toHaveLength(6)
  })

  it('membuka Settings dari gear dan berpindah tab lewat query', async () => {
    backend.authed = true
    const { wrapper, router } = await mountApp()

    await wrapper.find(`a[aria-label="${id.header.settings}"]`).trigger('click')
    await settle()

    expect(router.currentRoute.value.name).toBe('settings')
    expect(wrapper.find('header h1').text()).toBe(id.pages.settings.title)

    const aboutTab = wrapper.findAll('[role="tab"]')[6]
    await aboutTab.trigger('click')
    await settle()

    expect(router.currentRoute.value.query.tab).toBe('tentang')
    expect(wrapper.text()).toContain(appInfo.version)
  })
})
