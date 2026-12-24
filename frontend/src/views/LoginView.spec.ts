import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import LoginView from './LoginView.vue'
import { AuthLogin } from '../../wailsjs/go/main/App'
import type { auth } from '../../wailsjs/go/models'
import { t } from '../i18n/id'

vi.mock('../../wailsjs/go/main/App', () => ({
  AuthLogin: vi.fn(),
  AuthSetup: vi.fn(),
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

const mockedLogin = vi.mocked(AuthLogin)

const okStatus = { needsSetup: false, authenticated: true, username: 'tengku' } as unknown as auth.StatusResult

describe('LoginView', () => {
  beforeEach(() => {
    mockedLogin.mockReset()
  })

  it('menolak submit kosong tanpa memanggil backend', async () => {
    const wrapper = mount(LoginView)
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toBe(t.login.required)
    expect(mockedLogin).not.toHaveBeenCalled()
  })

  it('menampilkan pesan error login dan mempertahankan username', async () => {
    mockedLogin.mockRejectedValue(
      JSON.stringify({ code: 'MF-AUTH-401', message: 'Username atau password salah' }),
    )
    const wrapper = mount(LoginView)
    await wrapper.find('#login-username').setValue('tengku')
    await wrapper.find('#login-password').setValue('salah-sekali')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toBe('Username atau password salah')
    expect((wrapper.find('#login-username').element as HTMLInputElement).value).toBe('tengku')
    expect(wrapper.emitted('authenticated')).toBeUndefined()
  })

  it('menampilkan pesan terkunci dari backend', async () => {
    mockedLogin.mockRejectedValue(
      JSON.stringify({
        code: 'MF-AUTH-429',
        message: 'Terlalu banyak percobaan login. Coba lagi dalam 42 detik.',
        details: { retry_after_seconds: 42 },
      }),
    )
    const wrapper = mount(LoginView)
    await wrapper.find('#login-username').setValue('tengku')
    await wrapper.find('#login-password').setValue('salah')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('42 detik')
  })

  it('emit authenticated saat login sukses', async () => {
    mockedLogin.mockResolvedValue(okStatus)
    const wrapper = mount(LoginView)
    await wrapper.find('#login-username').setValue('  tengku  ')
    await wrapper.find('#login-password').setValue('rahasia-kuat-123')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedLogin).toHaveBeenCalledWith('tengku', 'rahasia-kuat-123')
    expect(wrapper.emitted('authenticated')).toEqual([['tengku']])
  })
})
