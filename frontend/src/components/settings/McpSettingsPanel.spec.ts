import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  LocalApiDisable,
  LocalApiEnable,
  LocalApiStatus,
  LocalApiTokenGenerate,
  LocalApiTokenRevoke,
  LocalApiTokensList,
  McpDisable,
  McpEnable,
  McpPermissionsList,
  McpPermissionsSet,
  McpStatus,
  McpTokenGenerate,
  McpTokenRevoke,
} from '../../../wailsjs/go/main/App'
import McpSettingsPanel from './McpSettingsPanel.vue'
import { useProjectStore } from '../../stores/project'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  McpStatus: vi.fn(),
  McpSetPort: vi.fn(),
  McpEnable: vi.fn(),
  McpDisable: vi.fn(),
  McpTokenGenerate: vi.fn(),
  McpPermissionsList: vi.fn(),
  McpPermissionsSet: vi.fn(),
  McpTokenRevoke: vi.fn(),
  LocalApiStatus: vi.fn(),
  LocalApiSetPort: vi.fn(),
  LocalApiEnable: vi.fn(),
  LocalApiDisable: vi.fn(),
  LocalApiTokenGenerate: vi.fn(),
  LocalApiTokensList: vi.fn(),
  LocalApiTokenRevoke: vi.fn(),
}))

enableAutoUnmount(afterEach)

const SECRET_MCP = 'mfmcp_token-rahasia-sekali-tampil-0123456789'
const SECRET_LOCAL = 'mflapi_token-rahasia-sekali-tampil-0123456789'

function mcpStatus(overrides: Record<string, unknown> = {}) {
  return {
    enabled: false,
    running: false,
    host: '127.0.0.1',
    port: 34115,
    url: 'http://127.0.0.1:34115/mcp',
    rateLimitPerMinute: 60,
    activeTokens: 0,
    lastError: '',
    ...overrides,
  }
}

function localStatus(overrides: Record<string, unknown> = {}) {
  return {
    enabled: false,
    running: false,
    host: '127.0.0.1',
    port: 34116,
    baseUrl: 'http://127.0.0.1:34116',
    rateLimitPerMinute: 60,
    activeTokens: 0,
    lastError: '',
    ...overrides,
  }
}

function perm(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    label: 'Token Uji',
    scopes: 'read',
    projectId: '',
    projectName: '',
    revokedAt: '',
    lastUsedAt: '',
    createdAt: '2026-12-25T00:00:00Z',
    tokenMask: 'mfmcp_••••••••',
    ...overrides,
  }
}

function localTok(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    label: 'CLI Lokal',
    scopes: 'read',
    projectId: '',
    projectName: '',
    revokedAt: '',
    lastUsedAt: '',
    createdAt: '2026-12-25T00:00:00Z',
    tokenMask: 'mflapi_••••••••',
    ...overrides,
  }
}

async function mountPanel() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const projectStore = useProjectStore()
  projectStore.projects = [
    { id: 'p1', name: 'Proyek Satu' } as never,
    { id: 'p2', name: 'Proyek Dua' } as never,
  ]
  const wrapper = mount(McpSettingsPanel, { global: { plugins: [pinia] } })
  await flushPromises()
  return { wrapper, pinia }
}

describe('McpSettingsPanel', () => {
  let status: ReturnType<typeof mcpStatus>
  let perms: ReturnType<typeof perm>[]
  let lStatus: ReturnType<typeof localStatus>
  let lTokens: ReturnType<typeof localTok>[]

  beforeEach(() => {
    setI18nLocale('id')
    vi.resetAllMocks()
    status = mcpStatus()
    perms = []
    lStatus = localStatus()
    lTokens = []

    vi.mocked(McpStatus).mockImplementation(async () => status as never)
    vi.mocked(McpPermissionsList).mockImplementation(async () => perms as never)
    vi.mocked(McpEnable).mockImplementation(async (port: number) => {
      const p = port || status.port
      status = mcpStatus({ enabled: true, running: true, port: p, url: `http://127.0.0.1:${p}/mcp` })
      return status as never
    })
    vi.mocked(McpDisable).mockImplementation(async () => {
      status = mcpStatus({ enabled: false, running: false, port: status.port, url: `http://127.0.0.1:${status.port}/mcp` })
      return status as never
    })
    vi.mocked(McpTokenGenerate).mockImplementation(async (input: { label: string; scopes: string; projectId: string }) => {
      const p = perm('tok-1', {
        label: input.label || 'Token MCP',
        scopes: input.scopes,
        projectId: input.projectId,
        projectName: input.projectId === 'p1' ? 'Proyek Satu' : '',
      })
      perms = [p, ...perms]
      status = { ...status, activeTokens: perms.filter((x) => !x.revokedAt).length }
      return { token: SECRET_MCP, ...p } as never
    })
    vi.mocked(McpPermissionsSet).mockImplementation(async (upd: { id: string; scopes: string }) => {
      const idx = perms.findIndex((x) => x.id === upd.id)
      perms[idx] = { ...perms[idx], scopes: upd.scopes }
      return perms[idx] as never
    })
    vi.mocked(McpTokenRevoke).mockImplementation(async (tokId: string) => {
      const idx = perms.findIndex((x) => x.id === tokId)
      perms[idx] = { ...perms[idx], revokedAt: '2026-12-25T01:00:00Z' }
    })
    vi.mocked(LocalApiStatus).mockImplementation(async () => lStatus as never)
    vi.mocked(LocalApiTokensList).mockImplementation(async () => lTokens as never)
    vi.mocked(LocalApiEnable).mockImplementation(async (port: number) => {
      const p = port || lStatus.port
      lStatus = localStatus({ enabled: true, running: true, port: p, baseUrl: `http://127.0.0.1:${p}` })
      return lStatus as never
    })
    vi.mocked(LocalApiDisable).mockImplementation(async () => {
      lStatus = localStatus({ enabled: false, running: false, port: lStatus.port, baseUrl: `http://127.0.0.1:${lStatus.port}` })
      return lStatus as never
    })
    vi.mocked(LocalApiTokenGenerate).mockImplementation(async (input: { label: string; scopes: string; projectId: string }) => {
      const t = localTok('ltok-1', { label: input.label || 'Token Local API', scopes: input.scopes, projectId: input.projectId })
      lTokens = [t, ...lTokens]
      return { token: SECRET_LOCAL, ...t } as never
    })
    vi.mocked(LocalApiTokenRevoke).mockImplementation(async (tokId: string) => {
      const idx = lTokens.findIndex((x) => x.id === tokId)
      lTokens[idx] = { ...lTokens[idx], revokedAt: '2026-12-25T01:00:00Z' }
    })
  })

  it('menampilkan status MCP & Local API nonaktif by default dengan URL loopback dan contoh konfigurasi', async () => {
    const { wrapper } = await mountPanel()
    expect(McpStatus).toHaveBeenCalled()
    expect(LocalApiStatus).toHaveBeenCalled()
    expect(wrapper.find('[data-mcp-status]').text()).toBe(id.settings.mcp.statusStopped)
    expect(wrapper.find('[data-mcp-url]').text()).toBe('http://127.0.0.1:34115/mcp')
    expect(wrapper.find('[data-local-url]').text()).toBe('http://127.0.0.1:34116')
    const example = wrapper.find('[data-mcp-config-example]').text()
    expect(example).toContain('"mcpServers"')
    expect(example).toContain('"url": "http://127.0.0.1:34115/mcp"')
    expect(example).toContain('Bearer <token-anda>')
    expect(wrapper.text()).toContain(id.settings.mcp.rateLimitInfo.replace('{limit}', '60'))
  })

  it('mengaktifkan MCP membutuhkan konfirmasi lalu memanggil McpEnable', async () => {
    const { wrapper } = await mountPanel()
    await wrapper.find('[data-action="mcp-enable"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    expect(wrapper.find('[role="dialog"]').text()).toContain(
      id.settings.mcp.enableConfirm.replace('{port}', '34115'),
    )
    expect(McpEnable).not.toHaveBeenCalled()

    await wrapper.find('[data-action="confirm-dialog-submit"]').trigger('click')
    await flushPromises()
    expect(McpEnable).toHaveBeenCalledWith(0)
    expect(wrapper.find('[data-mcp-status]').text()).toBe(id.settings.mcp.statusRunning)
    expect((wrapper.find('[data-mcp-port]').element as HTMLInputElement).disabled).toBe(true)
    expect(wrapper.find('[data-action="mcp-disable"]').exists()).toBe(true)
  })

  it('token MCP ditampilkan sekali, lalu tersamar setelah ditutup dan tidak muncul lagi di DOM', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    const { wrapper } = await mountPanel()

    await wrapper.find('#mcp-token-label').setValue('OpenCode lokal')
    await wrapper.find('[data-mcp-token-scope]').setValue('read_write')
    await wrapper.find('[data-mcp-token-project]').setValue('p1')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(McpTokenGenerate).toHaveBeenCalledWith({ label: 'OpenCode lokal', scopes: 'read_write', projectId: 'p1' })
    const once = wrapper.find('[data-mcp-new-token]')
    expect(once.exists()).toBe(true)
    expect(wrapper.find('[data-mcp-token-value]').text()).toBe(SECRET_MCP)

    await wrapper.find('[data-action="mcp-copy-token"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(SECRET_MCP)
    expect(wrapper.find('[data-action="mcp-copy-token"]').text()).toContain(id.settings.mcp.copied)

    // Daftar token hanya menampilkan mask, bukan token asli.
    expect(wrapper.find('[data-token-id="tok-1"]').text()).toContain('mfmcp_••••••••')
    expect(wrapper.find('[data-token-id="tok-1"]').text()).not.toContain(SECRET_MCP)

    // Tutup panel sekali-tampil: token hilang dari DOM dan daftar tetap tersamar.
    await wrapper.find('[data-action="mcp-dismiss-token"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-mcp-new-token]').exists()).toBe(false)
    expect(wrapper.html()).not.toContain(SECRET_MCP)
    expect(wrapper.find('[data-token-id="tok-1"]').text()).toContain('mfmcp_••••••••')
    expect(wrapper.find('[data-token-id="tok-1"]').text()).toContain('Proyek Satu')
  })

  it('mengubah scope token memanggil McpPermissionsSet dan mencabut token lewat konfirmasi', async () => {
    perms = [perm('tok-1', { label: 'Agent A' })]
    const { wrapper } = await mountPanel()
    expect(wrapper.find('[data-token-id="tok-1"]').exists()).toBe(true)

    await wrapper.find('[data-perm-scope="tok-1"]').setValue('read_write')
    await flushPromises()
    expect(McpPermissionsSet).toHaveBeenCalledWith({
      id: 'tok-1', label: 'Agent A', scopes: 'read_write', projectId: '',
    })

    await wrapper.find('[data-action="mcp-token-revoke"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').text()).toContain('Agent A')
    await wrapper.find('[data-action="confirm-dialog-submit"]').trigger('click')
    await flushPromises()
    expect(McpTokenRevoke).toHaveBeenCalledWith('tok-1')
    const row = wrapper.find('[data-token-id="tok-1"]')
    expect(row.text()).toContain(id.settings.mcp.tokenStatusRevoked)
    expect(row.find('[data-action="mcp-token-revoke"]').exists()).toBe(false)
  })

  it('Local API: enable dengan konfirmasi, token sekali tampil, revoke', async () => {
    const { wrapper } = await mountPanel()
    expect(wrapper.find('[data-local-status]').text()).toBe(id.settings.mcp.statusStopped)

    await wrapper.find('[data-action="local-enable"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').text()).toContain(
      id.settings.mcp.localEnableConfirm.replace('{port}', '34116'),
    )
    await wrapper.find('[data-action="confirm-dialog-submit"]').trigger('click')
    await flushPromises()
    expect(LocalApiEnable).toHaveBeenCalledWith(0)
    expect(wrapper.find('[data-local-status]').text()).toBe(id.settings.mcp.statusRunning)

    await wrapper.find('#local-token-label').setValue('CLI Klien')
    await wrapper.find('form[data-local-form]').exists()
    const forms = wrapper.findAll('form')
    await forms[1].trigger('submit.prevent')
    await flushPromises()
    expect(LocalApiTokenGenerate).toHaveBeenCalledWith({ label: 'CLI Klien', scopes: 'read', projectId: '' })
    expect(wrapper.find('[data-local-new-token]').exists()).toBe(true)
    expect(wrapper.find('[data-local-token-value]').text()).toBe(SECRET_LOCAL)

    await wrapper.find('[data-action="local-dismiss-token"]').trigger('click')
    await flushPromises()
    expect(wrapper.html()).not.toContain(SECRET_LOCAL)
    expect(wrapper.find('[data-local-token-id="ltok-1"]').text()).toContain('mflapi_••••••••')

    await wrapper.find('[data-action="local-token-revoke"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-action="confirm-dialog-submit"]').trigger('click')
    await flushPromises()
    expect(LocalApiTokenRevoke).toHaveBeenCalledWith('ltok-1')
    expect(wrapper.find('[data-local-token-id="ltok-1"]').text()).toContain(id.settings.mcp.tokenStatusRevoked)

    await wrapper.find('[data-action="local-disable"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-action="confirm-dialog-submit"]').trigger('click')
    await flushPromises()
    expect(LocalApiDisable).toHaveBeenCalled()
    expect(wrapper.find('[data-local-status]').text()).toBe(id.settings.mcp.statusStopped)
  })

  it('menampilkan error backend saat enable gagal tanpa mengubah status', async () => {
    vi.mocked(McpEnable).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-MCP-INVALID_REQUEST', message: 'Server MCP gagal bind ke 127.0.0.1:34115.' }),
    )
    const { wrapper } = await mountPanel()
    await wrapper.find('[data-action="mcp-enable"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-action="confirm-dialog-submit"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-mcp-error]').text()).toContain('gagal bind')
    expect(wrapper.find('[data-mcp-status]').text()).toBe(id.settings.mcp.statusStopped)
  })
})
