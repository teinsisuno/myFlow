import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router'
import { AuthStatus } from '../../wailsjs/go/main/App'
import type { auth } from '../../wailsjs/go/models'
import { installAuthGuard } from './guard'
import { useAuthStore } from '../stores/auth'

vi.mock('../../wailsjs/go/main/App', () => ({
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

const mockedStatus = vi.mocked(AuthStatus)
const Dummy = { template: '<div />' }

const routes: RouteRecordRaw[] = [
  { path: '/setup', name: 'setup', component: Dummy },
  { path: '/login', name: 'login', component: Dummy },
  {
    path: '/',
    component: Dummy,
    children: [
      { path: '', redirect: { name: 'dashboard' } },
      { path: 'dashboard', name: 'dashboard', component: Dummy },
      { path: 'idea', name: 'idea', component: Dummy },
      { path: 'settings', name: 'settings', component: Dummy },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

function status(over: Partial<auth.StatusResult> = {}): auth.StatusResult {
  return { needsSetup: false, authenticated: false, username: '', ...over } as unknown as auth.StatusResult
}

function makeRouter() {
  const router = createRouter({ history: createMemoryHistory(), routes })
  installAuthGuard(router)
  return router
}

async function go(path: string) {
  const router = makeRouter()
  await router.push(path)
  return router
}

describe('auth guard', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    mockedStatus.mockReset()
  })

  describe('belum setup', () => {
    beforeEach(() => {
      mockedStatus.mockResolvedValue(status({ needsSetup: true }))
    })

    it.each(['/', '/dashboard', '/login', '/settings'])('mengalihkan %s ke /setup', async (path) => {
      const router = await go(path)
      expect(router.currentRoute.value.name).toBe('setup')
      expect(router.currentRoute.value.path).toBe('/setup')
    })

    it('mengizinkan /setup', async () => {
      const router = await go('/setup')
      expect(router.currentRoute.value.name).toBe('setup')
    })
  })

  describe('sudah setup tetapi belum login', () => {
    beforeEach(() => {
      mockedStatus.mockResolvedValue(status())
    })

    it.each(['/', '/dashboard', '/idea', '/setup', '/settings'])('mengalihkan %s ke /login', async (path) => {
      const router = await go(path)
      expect(router.currentRoute.value.name).toBe('login')
      expect(router.currentRoute.value.path).toBe('/login')
    })

    it('mengizinkan /login', async () => {
      const router = await go('/login')
      expect(router.currentRoute.value.name).toBe('login')
    })
  })

  describe('sudah login', () => {
    beforeEach(() => {
      mockedStatus.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    })

    it('mengalihkan / ke /dashboard', async () => {
      const router = await go('/')
      expect(router.currentRoute.value.name).toBe('dashboard')
    })

    it.each(['/setup', '/login'])('menolak %s dan mengalihkan ke /dashboard', async (path) => {
      const router = await go(path)
      expect(router.currentRoute.value.name).toBe('dashboard')
    })

    it.each([
      ['/dashboard', 'dashboard'],
      ['/idea', 'idea'],
      ['/settings?tab=ai', 'settings'],
    ])('mengizinkan %s', async (path, name) => {
      const router = await go(path)
      expect(router.currentRoute.value.name).toBe(name)
    })

    it('mempertahankan query tab pada /settings', async () => {
      const router = await go('/settings?tab=ai')
      expect(router.currentRoute.value.query.tab).toBe('ai')
    })

    it('mengalihkan path tidak dikenal ke /dashboard', async () => {
      const router = await go('/tidak-ada')
      expect(router.currentRoute.value.name).toBe('dashboard')
    })
  })

  it('mengisi store auth setelah guard berjalan', async () => {
    mockedStatus.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    const router = await go('/dashboard')
    const authStore = useAuthStore()
    expect(authStore.initialized).toBe(true)
    expect(authStore.authenticated).toBe(true)
    expect(authStore.username).toBe('tengku')
    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('mendeteksi sesi kedaluwarsa pada navigasi berikutnya', async () => {
    mockedStatus.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    const router = await go('/dashboard')
    expect(router.currentRoute.value.name).toBe('dashboard')

    mockedStatus.mockResolvedValue(status())
    await router.push('/idea')
    expect(router.currentRoute.value.name).toBe('login')
  })

  it('menghentikan navigasi dan mencatat fatalError bila AuthStatus gagal', async () => {
    mockedStatus.mockRejectedValue(
      JSON.stringify({ code: 'MF-APP-500', message: 'aplikasi gagal diinisialisasi' }),
    )
    const router = await go('/dashboard')
    const authStore = useAuthStore()

    expect(router.currentRoute.value.matched).toHaveLength(0)
    expect(authStore.fatalError).toBe('aplikasi gagal diinisialisasi')
  })
})
