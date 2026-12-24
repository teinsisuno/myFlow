import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SetupView from './SetupView.vue'
import { AuthSetup } from '../../wailsjs/go/main/App'
import type { auth } from '../../wailsjs/go/models'
import { t } from '../i18n/id'

vi.mock('../../wailsjs/go/main/App', () => ({
  AuthSetup: vi.fn(),
  AuthLogin: vi.fn(),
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

const mockedSetup = vi.mocked(AuthSetup)

const okStatus = { needsSetup: false, authenticated: true, username: 'tengku' } as unknown as auth.StatusResult

async function fill(wrapper: ReturnType<typeof mount>, username: string, password: string, confirm: string) {
  await wrapper.find('#setup-username').setValue(username)
  await wrapper.find('#setup-password').setValue(password)
  await wrapper.find('#setup-confirm').setValue(confirm)
}

describe('SetupView', () => {
  beforeEach(() => {
    mockedSetup.mockReset()
  })

  it('menampilkan error validasi tanpa memanggil backend', async () => {
    const wrapper = mount(SetupView)
    await fill(wrapper, 'ab', '123', '456')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain(t.setup.usernameInvalid)
    expect(wrapper.text()).toContain(t.setup.passwordTooShort)
    expect(wrapper.text()).toContain(t.setup.passwordMismatch)
    expect(mockedSetup).not.toHaveBeenCalled()
    expect(wrapper.emitted('authenticated')).toBeUndefined()
  })

  it('mengirim username ter-trim dan emit authenticated saat sukses', async () => {
    mockedSetup.mockResolvedValue(okStatus)
    const wrapper = mount(SetupView)
    await fill(wrapper, '  tengku  ', 'rahasia-kuat-123', 'rahasia-kuat-123')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedSetup).toHaveBeenCalledWith('tengku', 'rahasia-kuat-123')
    expect(wrapper.emitted('authenticated')).toEqual([['tengku']])
  })

  it('menampilkan pesan error backend dan tidak emit authenticated', async () => {
    mockedSetup.mockRejectedValue(
      JSON.stringify({ code: 'MF-AUTH-409', message: 'Akun sudah dibuat. Silakan login.' }),
    )
    const wrapper = mount(SetupView)
    await fill(wrapper, 'tengku', 'rahasia-kuat-123', 'rahasia-kuat-123')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('Akun sudah dibuat')
    expect(wrapper.emitted('authenticated')).toBeUndefined()
  })
})
