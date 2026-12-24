import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { GetSetting, SetSetting } from '../../wailsjs/go/main/App'
import { i18n, setI18nLocale } from '../i18n'
import { parseSettingsTab, useUiStore } from './ui'

vi.mock('../../wailsjs/go/main/App', () => ({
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

const mockedGetSetting = vi.mocked(GetSetting)
const mockedSetSetting = vi.mocked(SetSetting)

describe('useUiStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    mockedGetSetting.mockReset().mockResolvedValue('')
    mockedSetSetting.mockReset().mockResolvedValue(undefined)
    setI18nLocale('id')
    document.documentElement.dataset.theme = 'dark'
  })

  it('memulai dengan default: tema gelap, locale id, panel tertutup, tab umum, badge 0', () => {
    const ui = useUiStore()
    expect(ui.theme).toBe('dark')
    expect(ui.locale).toBe('id')
    expect(ui.activityPanelOpen).toBe(false)
    expect(ui.settingsTab).toBe('umum')
    expect(ui.activityBadgeCount).toBe(0)
    expect(ui.prefsLoaded).toBe(false)
  })

  it('toggleTheme mengubah data-theme dan menyimpan app_settings', async () => {
    const ui = useUiStore()
    await ui.toggleTheme()

    expect(ui.theme).toBe('light')
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(mockedSetSetting).toHaveBeenCalledWith('ui.theme', 'light')

    await ui.toggleTheme()

    expect(ui.theme).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(mockedSetSetting).toHaveBeenLastCalledWith('ui.theme', 'dark')
  })

  it('mengembalikan pilihan tema bila persist gagal', async () => {
    mockedSetSetting.mockRejectedValue(
      JSON.stringify({ code: 'MF-DB-500', message: 'gagal menyimpan setting' }),
    )
    const ui = useUiStore()

    await ui.toggleTheme()

    expect(ui.theme).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(ui.prefsError).toBe('gagal menyimpan setting')
  })

  it('tidak memanggil backend saat memilih tema yang sama', async () => {
    const ui = useUiStore()
    await ui.setTheme('dark')
    expect(mockedSetSetting).not.toHaveBeenCalled()
  })

  it('setLocale mengganti locale i18n, document.lang, dan menyimpan app_settings', async () => {
    const ui = useUiStore()
    await ui.setLocale('en')

    expect(ui.locale).toBe('en')
    expect(i18n.global.locale.value).toBe('en')
    expect(document.documentElement.lang).toBe('en')
    expect(mockedSetSetting).toHaveBeenCalledWith('ui.locale', 'en')
  })

  it('mengembalikan locale bila persist gagal', async () => {
    mockedSetSetting.mockRejectedValue(
      JSON.stringify({ code: 'MF-DB-500', message: 'gagal menyimpan setting' }),
    )
    const ui = useUiStore()

    await ui.setLocale('en')

    expect(ui.locale).toBe('id')
    expect(i18n.global.locale.value).toBe('id')
    expect(document.documentElement.lang).toBe('id')
    expect(ui.prefsError).toBe('gagal menyimpan setting')
  })

  it('loadPreferences memuat tema dan locale tersimpan', async () => {
    mockedGetSetting.mockImplementation(async (key: string) => {
      if (key === 'ui.theme') return 'light'
      if (key === 'ui.locale') return 'en'
      return ''
    })
    const ui = useUiStore()

    await ui.loadPreferences()

    expect(ui.theme).toBe('light')
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(ui.locale).toBe('en')
    expect(i18n.global.locale.value).toBe('en')
    expect(document.documentElement.lang).toBe('en')
    expect(ui.prefsLoaded).toBe(true)
    expect(mockedGetSetting).toHaveBeenCalledWith('ui.theme')
    expect(mockedGetSetting).toHaveBeenCalledWith('ui.locale')
  })

  it('loadPreferences mengabaikan nilai tersimpan yang tidak dikenal', async () => {
    mockedGetSetting.mockImplementation(async (key: string) => {
      if (key === 'ui.theme') return 'neon'
      if (key === 'ui.locale') return 'fr'
      return ''
    })
    const ui = useUiStore()

    await ui.loadPreferences()

    expect(ui.theme).toBe('dark')
    expect(ui.locale).toBe('id')
    expect(ui.prefsLoaded).toBe(true)
  })

  it('loadPreferences hanya memanggil backend sekali', async () => {
    const ui = useUiStore()
    await ui.loadPreferences()
    await ui.loadPreferences()
    expect(mockedGetSetting).toHaveBeenCalledTimes(2)
  })

  it('loadPreferences mencatat error tanpa melempar', async () => {
    mockedGetSetting.mockRejectedValue(
      JSON.stringify({ code: 'MF-AUTH-401', message: 'Sesi tidak valid' }),
    )
    const ui = useUiStore()

    await ui.loadPreferences()

    expect(ui.prefsLoaded).toBe(false)
    expect(ui.prefsError).toBe('Sesi tidak valid')
  })

  it('membuka, menutup, dan mengganti status panel aktivitas', () => {
    const ui = useUiStore()
    ui.openActivityPanel()
    expect(ui.activityPanelOpen).toBe(true)
    ui.toggleActivityPanel()
    expect(ui.activityPanelOpen).toBe(false)
    ui.toggleActivityPanel()
    expect(ui.activityPanelOpen).toBe(true)
    ui.closeActivityPanel()
    expect(ui.activityPanelOpen).toBe(false)
  })

  it('resetSession menutup panel dan menghapus hitungan aktivitas', () => {
    const ui = useUiStore()
    ui.openActivityPanel()
    ui.activityCount = 3

    ui.resetSession()

    expect(ui.activityPanelOpen).toBe(false)
    expect(ui.activityCount).toBe(0)
    expect(ui.prefsLoaded).toBe(false)
  })

  it('parseSettingsTab menerima tab valid dan fallback ke umum', () => {
    expect(parseSettingsTab('ai')).toBe('ai')
    expect(parseSettingsTab('tentang')).toBe('tentang')
    expect(parseSettingsTab('tidak-ada')).toBe('umum')
    expect(parseSettingsTab(undefined)).toBe('umum')
    expect(parseSettingsTab(['ai', 'mcp'])).toBe('umum')
  })
})
