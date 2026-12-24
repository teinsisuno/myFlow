import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { AuthLogin, AuthLogout, AuthSetup, AuthStatus } from '../../wailsjs/go/main/App'
import type { auth } from '../../wailsjs/go/models'
import { useAuthStore } from './auth'
import { useUiStore } from './ui'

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
const mockedLogin = vi.mocked(AuthLogin)
const mockedSetup = vi.mocked(AuthSetup)
const mockedLogout = vi.mocked(AuthLogout)

function status(over: Partial<auth.StatusResult> = {}): auth.StatusResult {
  return { needsSetup: false, authenticated: false, username: '', ...over } as unknown as auth.StatusResult
}

describe('useAuthStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    mockedStatus.mockReset()
    mockedLogin.mockReset()
    mockedSetup.mockReset()
    mockedLogout.mockReset()
  })

  it('refresh mengisi status terautentikasi', async () => {
    mockedStatus.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    const authStore = useAuthStore()

    await expect(authStore.refresh()).resolves.toBe(true)

    expect(authStore.needsSetup).toBe(false)
    expect(authStore.authenticated).toBe(true)
    expect(authStore.username).toBe('tengku')
    expect(authStore.initialized).toBe(true)
    expect(authStore.fatalError).toBeNull()
  })

  it('refresh mengisi status needsSetup', async () => {
    mockedStatus.mockResolvedValue(status({ needsSetup: true }))
    const authStore = useAuthStore()

    await expect(authStore.refresh()).resolves.toBe(true)

    expect(authStore.needsSetup).toBe(true)
    expect(authStore.authenticated).toBe(false)
  })

  it('refresh gagal mencatat fatalError dan mengembalikan false', async () => {
    mockedStatus.mockRejectedValue(
      JSON.stringify({ code: 'MF-APP-500', message: 'aplikasi gagal diinisialisasi' }),
    )
    const authStore = useAuthStore()

    await expect(authStore.refresh()).resolves.toBe(false)

    expect(authStore.fatalError).toBe('aplikasi gagal diinisialisasi')
    expect(authStore.initialized).toBe(true)
    expect(authStore.authenticated).toBe(false)
  })

  it('setup dan login menerapkan status hasil backend', async () => {
    mockedSetup.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    mockedLogin.mockResolvedValue(status({ authenticated: true, username: 'tengku' }))
    const authStore = useAuthStore()

    await authStore.setup('tengku', 'rahasia-kuat-123')
    expect(authStore.authenticated).toBe(true)
    expect(authStore.username).toBe('tengku')
    expect(authStore.initialized).toBe(true)

    authStore.markAuthenticated('')
    await authStore.login('tengku', 'rahasia-kuat-123')
    expect(authStore.authenticated).toBe(true)
    expect(authStore.username).toBe('tengku')
  })

  it('logout sukses membersihkan sesi dan state UI', async () => {
    mockedLogout.mockResolvedValue(undefined)
    const authStore = useAuthStore()
    const ui = useUiStore()
    authStore.markAuthenticated('tengku')
    ui.openActivityPanel()

    await expect(authStore.logout()).resolves.toBe(true)

    expect(mockedLogout).toHaveBeenCalledTimes(1)
    expect(authStore.authenticated).toBe(false)
    expect(authStore.username).toBe('')
    expect(ui.activityPanelOpen).toBe(false)
  })

  it('logout gagal mencatat fatalError dan mempertahankan status login', async () => {
    mockedLogout.mockRejectedValue(
      JSON.stringify({ code: 'MF-AUTH-500', message: 'gagal mengakhiri sesi' }),
    )
    const authStore = useAuthStore()
    authStore.markAuthenticated('tengku')

    await expect(authStore.logout()).resolves.toBe(false)

    expect(authStore.authenticated).toBe(true)
    expect(authStore.username).toBe('tengku')
    expect(authStore.fatalError).toBe('gagal mengakhiri sesi')
  })

  it('markAuthenticated menyinkronkan user hasil login/setup', () => {
    const authStore = useAuthStore()
    authStore.markAuthenticated('tengku')
    expect(authStore.needsSetup).toBe(false)
    expect(authStore.authenticated).toBe(true)
    expect(authStore.username).toBe('tengku')
    expect(authStore.initialized).toBe(true)
    expect(authStore.fatalError).toBeNull()
  })
})
