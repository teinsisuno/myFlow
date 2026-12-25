import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { GetSetting, SetSetting } from '../../wailsjs/go/main/App'
import { call, toApiError } from '../lib/api'
import { DEFAULT_LOCALE, LOCALE_SETTING_KEY, isLocale, setI18nLocale, type Locale } from '../i18n'

export type Theme = 'dark' | 'light'

/** Key `app_settings` untuk preferensi tema (PRD §12.2). */
export const THEME_SETTING_KEY = 'ui.theme'

export const SETTINGS_TABS = ['umum', 'ai', 'agent', 'mcp', 'backup', 'io', 'tentang'] as const
export type SettingsTab = (typeof SETTINGS_TABS)[number]

/** Memvalidasi query `?tab=` halaman Settings; nilai asing jatuh ke `umum`. */
export function parseSettingsTab(raw: unknown): SettingsTab {
  return typeof raw === 'string' && (SETTINGS_TABS as readonly string[]).includes(raw)
    ? (raw as SettingsTab)
    : 'umum'
}

export const useUiStore = defineStore('ui', () => {
  const theme = ref<Theme>('dark')
  const locale = ref<Locale>(DEFAULT_LOCALE)
  const activityPanelOpen = ref(false)
  const gitDialogOpen = ref(false)
  const snapshotsOpen = ref(false)
  const settingsTab = ref<SettingsTab>('umum')
  const prefsLoaded = ref(false)
  const prefsError = ref<string | null>(null)
  // Jumlah task berjalan + approval menunggu. Diisi data nyata mulai sesi_13.
  const activityCount = ref(0)

  const activityBadgeCount = computed(() => activityCount.value)

  function applyTheme(next: Theme) {
    theme.value = next
    if (typeof document !== 'undefined') {
      document.documentElement.dataset.theme = next
    }
  }

  function applyLocale(next: Locale) {
    locale.value = next
    setI18nLocale(next)
  }

  async function persist(key: string, value: string): Promise<boolean> {
    try {
      await call(SetSetting, key, value)
      prefsError.value = null
      return true
    } catch (e) {
      prefsError.value = toApiError(e).message
      return false
    }
  }

  async function setTheme(next: Theme): Promise<void> {
    if (theme.value === next) return
    const previous = theme.value
    applyTheme(next)
    if (!(await persist(THEME_SETTING_KEY, next))) {
      applyTheme(previous)
    }
  }

  async function toggleTheme(): Promise<void> {
    await setTheme(theme.value === 'dark' ? 'light' : 'dark')
  }

  async function setLocale(next: Locale): Promise<void> {
    if (locale.value === next) return
    const previous = locale.value
    applyLocale(next)
    if (!(await persist(LOCALE_SETTING_KEY, next))) {
      applyLocale(previous)
    }
  }

  /** Membaca preferensi tersimpan setelah sesi terautentikasi. */
  async function loadPreferences(): Promise<void> {
    if (prefsLoaded.value) return
    try {
      const [savedTheme, savedLocale] = await Promise.all([
        call(GetSetting, THEME_SETTING_KEY),
        call(GetSetting, LOCALE_SETTING_KEY),
      ])
      if (savedTheme === 'dark' || savedTheme === 'light') applyTheme(savedTheme)
      if (isLocale(savedLocale)) applyLocale(savedLocale)
      prefsLoaded.value = true
      prefsError.value = null
    } catch (e) {
      prefsError.value = toApiError(e).message
    }
  }

  function openActivityPanel() {
    activityPanelOpen.value = true
  }

  function closeActivityPanel() {
    activityPanelOpen.value = false
  }

  function toggleActivityPanel() {
    activityPanelOpen.value = !activityPanelOpen.value
  }

  /** Membersihkan state sesi saat logout; preferensi tema/bahasa tetap dipakai di layar login. */
  function resetSession() {
    activityPanelOpen.value = false
    gitDialogOpen.value = false
    snapshotsOpen.value = false
    activityCount.value = 0
    prefsLoaded.value = false
    prefsError.value = null
  }

  return {
    theme,
    locale,
    activityPanelOpen,
    gitDialogOpen,
    snapshotsOpen,
    settingsTab,
    prefsLoaded,
    prefsError,
    activityCount,
    activityBadgeCount,
    setTheme,
    toggleTheme,
    setLocale,
    loadPreferences,
    openActivityPanel,
    closeActivityPanel,
    toggleActivityPanel,
    resetSession,
  }
})
