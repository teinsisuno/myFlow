import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import { AuthStatus } from '../../wailsjs/go/main/App'
import type { auth } from '../../wailsjs/go/models'
import { createAppRouter } from './index'

vi.mock('../../wailsjs/go/main/App', () => ({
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

const mockedStatus = vi.mocked(AuthStatus)

function status(over: Partial<auth.StatusResult> = {}): auth.StatusResult {
  return { needsSetup: false, authenticated: false, username: '', ...over } as unknown as auth.StatusResult
}

describe('app router', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    mockedStatus.mockReset()
  })

  it('mendefinisikan seluruh rute sesi_04 dengan nama yang benar', () => {
    const router = createAppRouter(createMemoryHistory())
    const expected: Array<[string, string]> = [
      ['/setup', 'setup'],
      ['/login', 'login'],
      ['/dashboard', 'dashboard'],
      ['/idea', 'idea'],
      ['/architecture', 'architecture'],
      ['/design-system', 'design-system'],
      ['/ui-ux', 'ui-ux'],
      ['/backend-wiring', 'backend-wiring'],
      ['/settings', 'settings'],
    ]
    for (const [path, name] of expected) {
      expect(router.resolve(path).name, path).toBe(name)
    }
    const settings = router.resolve('/settings?tab=ai')
    expect(settings.name).toBe('settings')
    expect(settings.query.tab).toBe('ai')
  })

  it('mengalihkan / ke /dashboard saat sudah login dan menampilkan AppShell', async () => {
    mockedStatus.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    const router = createAppRouter(createMemoryHistory())

    await router.push('/')

    expect(router.currentRoute.value.name).toBe('dashboard')
    expect(router.currentRoute.value.path).toBe('/dashboard')
    expect(router.currentRoute.value.matched.map((r) => r.name)).toEqual([undefined, 'dashboard'])
  })

  it('mengalihkan path tidak dikenal ke /dashboard', async () => {
    mockedStatus.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    const router = createAppRouter(createMemoryHistory())

    await router.push('/tidak-ada')

    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it.each([
    ['/idea', 'idea'],
    ['/architecture', 'architecture'],
    ['/design-system', 'design-system'],
    ['/ui-ux', 'ui-ux'],
    ['/backend-wiring', 'backend-wiring'],
    ['/settings', 'settings'],
    ['/settings?tab=tentang', 'settings'],
  ])('rute %s dapat dinavigasi saat login dan me-resolve komponen', async (path, name) => {
    mockedStatus.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    const router = createAppRouter(createMemoryHistory())

    await router.push(path)

    expect(router.currentRoute.value.name).toBe(name)
    const leaf = router.currentRoute.value.matched[router.currentRoute.value.matched.length - 1]
    expect(leaf.components?.default).toBeDefined()
  })

  it('guard terpasang: belum setup → /setup, belum login → /login', async () => {
    mockedStatus.mockResolvedValue(status({ needsSetup: true }))
    const router = createAppRouter(createMemoryHistory())
    await router.push('/dashboard')
    expect(router.currentRoute.value.name).toBe('setup')

    setActivePinia(createPinia())
    mockedStatus.mockResolvedValue(status())
    const router2 = createAppRouter(createMemoryHistory())
    await router2.push('/dashboard')
    expect(router2.currentRoute.value.name).toBe('login')
  })

  it.each(['/setup', '/login'])('route %s me-resolve komponen', async (path) => {
    const router = createAppRouter(createMemoryHistory())
    const resolved = router.resolve(path)
    expect(resolved.matched[0].components?.default).toBeDefined()
  })
})
