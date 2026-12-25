import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import {
  BackupsList,
  BackupSettingsGet,
  GetAppInfo,
  LocalApiStatus,
  LocalApiTokensList,
  McpPermissionsList,
  McpStatus,
  OpenCodeStatus,
  ProjectsList,
  SetSetting,
} from '../../wailsjs/go/main/App'
import type { appmeta } from '../../wailsjs/go/models'
import SettingsView from './SettingsView.vue'
import { useUiStore } from '../stores/ui'
import { i18n, setI18nLocale } from '../i18n'
import { t as id } from '../i18n/id'
import { t as en } from '../i18n/en'

vi.mock('../../wailsjs/go/main/App', () => ({
  AuthStatus: vi.fn(),
  AuthLogin: vi.fn(),
  AuthSetup: vi.fn(),
  AuthLogout: vi.fn(),
  AIProvidersList: vi.fn(),
  AIModelsList: vi.fn(),
  AIProjectDefaultModelGet: vi.fn(),
  AgentPolicyGet: vi.fn(),
  AgentPolicySet: vi.fn(),
  AiUsageSummary: vi.fn(),
  ApprovalDecide: vi.fn(),
  ApprovalsHistoryList: vi.fn(),
  ApprovalsPendingList: vi.fn(),
  TasksList: vi.fn(),
  TaskCancel: vi.fn(),
  TaskGet: vi.fn(),
  TerminalAllowlistGet: vi.fn(),
  TerminalAllowlistSet: vi.fn(),
  GetAppInfo: vi.fn(),
  GetSetting: vi.fn(),
  McpStatus: vi.fn(),
  McpPermissionsList: vi.fn(),
  McpSetPort: vi.fn(),
  McpEnable: vi.fn(),
  McpDisable: vi.fn(),
  McpTokenGenerate: vi.fn(),
  McpPermissionsSet: vi.fn(),
  McpTokenRevoke: vi.fn(),
  LocalApiStatus: vi.fn(),
  LocalApiTokensList: vi.fn(),
  LocalApiSetPort: vi.fn(),
  LocalApiEnable: vi.fn(),
  LocalApiDisable: vi.fn(),
  LocalApiTokenGenerate: vi.fn(),
  LocalApiTokenRevoke: vi.fn(),
  OpenCodeStatus: vi.fn(),
  OpenCodeSetEnabled: vi.fn(),
  BackupsList: vi.fn(),
  BackupCreate: vi.fn(),
  BackupDelete: vi.fn(),
  BackupPickFile: vi.fn(),
  BackupValidate: vi.fn(),
  BackupRestore: vi.fn(),
  BackupSettingsGet: vi.fn(),
  BackupSettingsSet: vi.fn(),
  ExportProject: vi.fn(),
  ImportProject: vi.fn(),
  ImportProjectPreview: vi.fn(),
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

const mockedGetAppInfo = vi.mocked(GetAppInfo)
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

const Dummy = { template: '<div />' }

async function mountAt(path: string) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/settings', name: 'settings', component: Dummy }],
  })
  await router.push(path)
  const wrapper = mount(SettingsView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { wrapper, router, pinia }
}

describe('SettingsView', () => {
  beforeEach(() => {
    setI18nLocale('id')
    document.documentElement.dataset.theme = 'dark'
    mockedGetAppInfo.mockReset().mockResolvedValue(appInfo)
    mockedSetSetting.mockReset().mockResolvedValue(undefined)
    vi.mocked(McpStatus).mockReset().mockResolvedValue({
      enabled: false, running: false, host: '127.0.0.1', port: 34115,
      url: 'http://127.0.0.1:34115/mcp', rateLimitPerMinute: 60, activeTokens: 0,
    } as never)
    vi.mocked(McpPermissionsList).mockReset().mockResolvedValue([])
    vi.mocked(LocalApiStatus).mockReset().mockResolvedValue({
      enabled: false, running: false, host: '127.0.0.1', port: 34116,
      baseUrl: 'http://127.0.0.1:34116', rateLimitPerMinute: 60, activeTokens: 0,
    } as never)
    vi.mocked(LocalApiTokensList).mockReset().mockResolvedValue([])
    vi.mocked(OpenCodeStatus).mockReset().mockResolvedValue({
      enabled: false, available: false, version: '', verifiedAgainst: 'v2.0.16',
      binaryPath: '', contract: 'OpenCode v2 HTTP API', unavailableReason: 'Feature flag nonaktif.',
    } as never)
    vi.mocked(BackupsList).mockReset().mockResolvedValue([])
    vi.mocked(BackupSettingsGet).mockReset().mockResolvedValue({
      autoEnabled: true, intervalHours: 24, retention: 7, folder: 'C:\\data\\backups', lastAutoAt: '',
    } as never)
    vi.mocked(ProjectsList).mockReset().mockResolvedValue([])
  })

  it('default menampilkan tab Umum dengan 7 tab dan pilihan bahasa/tema', async () => {
    const { wrapper } = await mountAt('/settings')

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(7)
    expect(tabs[0].attributes('aria-selected')).toBe('true')
    expect(tabs[0].text()).toBe(id.settings.tabs.umum)
    expect(tabs[1].text()).toBe(id.settings.tabs.ai)
    expect(tabs[6].text()).toBe(id.settings.tabs.tentang)

    expect(wrapper.text()).toContain(id.settings.general.languageTitle)
    expect(wrapper.text()).toContain(id.settings.general.themeTitle)
    expect(wrapper.findAll('input[type="radio"]')).toHaveLength(4)
    expect(wrapper.findAll('button')).toHaveLength(0)
  })

  it('?tab=tentang menampilkan informasi aplikasi dari binding', async () => {
    const { wrapper } = await mountAt('/settings?tab=tentang')
    const text = wrapper.text()

    expect(mockedGetAppInfo).toHaveBeenCalled()
    expect(text).toContain('MyFlow')
    expect(text).toContain('1.2.3')
    expect(text).toContain('windows/amd64')
    expect(text).toContain('C:\\data')
    expect(text).toContain('C:\\data\\myflow.db')
    expect(text).toContain('C:\\logs')
    expect(text).toContain(id.settings.about.connected)
    expect(text).toContain('13')
  })

  it('?tab=backup menampilkan panel Backup & Restore nyata', async () => {
    const { wrapper } = await mountAt('/settings?tab=backup')
    await flushPromises()
    const text = wrapper.text()
    expect(text).toContain(id.settings.backup.title)
    expect(text).toContain(id.settings.backup.listTitle)
    expect(wrapper.find('[data-action="backup-create"]').exists()).toBe(true)
    expect(text).not.toContain(id.settings.unavailable.title)
  })

  it('?tab=io menampilkan panel Import/Export nyata', async () => {
    const { wrapper } = await mountAt('/settings?tab=io')
    await flushPromises()
    const text = wrapper.text()
    expect(text).toContain(id.settings.io.title)
    expect(text).toContain(id.settings.io.exportTitle)
    expect(wrapper.find('[data-action="import-pick"]').exists()).toBe(true)
    expect(text).not.toContain(id.settings.unavailable.title)
  })

  it('?tab=ai menampilkan panel AI Providers dengan kontrol nyata', async () => {
    const { wrapper } = await mountAt('/settings?tab=ai')
    await flushPromises()
    const text = wrapper.text()

    expect(text).toContain(id.settings.ai.providersTitle)
    expect(text).toContain(id.settings.ai.emptyTitle)
    expect(wrapper.find('[data-action="ai-add-provider"]').exists()).toBe(true)
    expect(text).not.toContain(id.settings.unavailable.title)
  })

  it('?tab=mcp menampilkan panel MCP & Local API dengan kontrol nyata', async () => {
    const { wrapper } = await mountAt('/settings?tab=mcp')
    await flushPromises()
    const text = wrapper.text()
    expect(text).toContain(id.settings.mcp.title)
    expect(text).toContain(id.settings.mcp.serverTitle)
    expect(wrapper.find('[data-mcp-section]').exists()).toBe(true)
    expect(wrapper.find('[data-local-section]').exists()).toBe(true)
    expect(text).not.toContain(id.settings.unavailable.title)
  })

  it('?tab=agent menampilkan panel Agent & Permission dengan pesan tanpa proyek', async () => {
    const { wrapper } = await mountAt('/settings?tab=agent')
    await flushPromises()
    const text = wrapper.text()
    expect(text).toContain(id.settings.agent.title)
    expect(text).toContain(id.settings.agent.noProject)
    expect(text).not.toContain(id.settings.unavailable.title)
  })

  it('query tab tidak dikenal jatuh ke tab Umum', async () => {
    const { wrapper } = await mountAt('/settings?tab=tidak-ada')

    expect(wrapper.findAll('[role="tab"]')[0].attributes('aria-selected')).toBe('true')
    expect(wrapper.findAll('input[type="radio"]')).toHaveLength(4)
  })

  it('mengubah bahasa memperbarui i18n, document.lang, dan menyimpan app_settings', async () => {
    const { wrapper } = await mountAt('/settings')

    await wrapper.find('input[name="ui-locale"][value="en"]').setValue(true)
    await flushPromises()

    expect(mockedSetSetting).toHaveBeenCalledWith('ui.locale', 'en')
    expect(i18n.global.locale.value).toBe('en')
    expect(document.documentElement.lang).toBe('en')
    expect(wrapper.findAll('[role="tab"]')[0].text()).toBe(en.settings.tabs.umum)
    expect(wrapper.text()).toContain(en.settings.general.themeTitle)
  })

  it('mengubah tema memperbarui data-theme dan menyimpan app_settings', async () => {
    const { wrapper } = await mountAt('/settings')

    await wrapper.find('input[name="ui-theme"][value="light"]').setValue(true)
    await flushPromises()

    expect(mockedSetSetting).toHaveBeenCalledWith('ui.theme', 'light')
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(useUiStore().theme).toBe('light')
  })

  it('menampilkan error persistensi dan mengembalikan pilihan', async () => {
    mockedSetSetting.mockRejectedValue(
      JSON.stringify({ code: 'MF-DB-500', message: 'gagal menyimpan setting' }),
    )
    const { wrapper } = await mountAt('/settings')

    await wrapper.find('input[name="ui-locale"][value="en"]').setValue(true)
    await flushPromises()

    expect(useUiStore().locale).toBe('id')
    expect(wrapper.find('[role="alert"]').text()).toContain('gagal menyimpan setting')
  })

  it('klik tab Tentang memperbarui query rute dan menampilkan info', async () => {
    const { wrapper, router } = await mountAt('/settings')
    const aboutTab = wrapper.findAll('[role="tab"]')[6]

    await aboutTab.trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.query.tab).toBe('tentang')
    expect(wrapper.text()).toContain(appInfo.version)
    expect(useUiStore().settingsTab).toBe('tentang')
  })

  it('gagal memuat info menampilkan error dan tombol coba lagi berfungsi', async () => {
    mockedGetAppInfo
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'database tidak dapat dihubungi' }))
      .mockResolvedValueOnce(appInfo)
    const { wrapper } = await mountAt('/settings?tab=tentang')

    expect(wrapper.text()).toContain(id.settings.about.loadError)
    expect(wrapper.text()).toContain('database tidak dapat dihubungi')

    const retry = wrapper.findAll('button').find((b) => b.text().includes(id.common.retry))
    expect(retry).toBeDefined()
    await retry!.trigger('click')
    await flushPromises()

    expect(mockedGetAppInfo).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain(appInfo.version)
  })
})
