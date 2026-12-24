import { createI18n } from 'vue-i18n'
import { t as id } from './id'
import { t as en } from './en'

export type Locale = 'id' | 'en'

export const LOCALES: readonly Locale[] = ['id', 'en']
export const DEFAULT_LOCALE: Locale = 'id'

/** Key `app_settings` untuk preferensi bahasa (PRD §12.6). */
export const LOCALE_SETTING_KEY = 'ui.locale'

export function isLocale(value: string): value is Locale {
  return (LOCALES as readonly string[]).includes(value)
}

export const i18n = createI18n({
  legacy: false,
  locale: DEFAULT_LOCALE,
  fallbackLocale: DEFAULT_LOCALE,
  messages: { id, en },
})

/** Mengganti locale aktif dan menyinkronkan `document.documentElement.lang`. */
export function setI18nLocale(locale: Locale): void {
  i18n.global.locale.value = locale
  if (typeof document !== 'undefined') {
    document.documentElement.lang = locale
  }
}

/**
 * Helper terjemahan untuk template & store. Membaca `locale` secara eksplisit
 * agar render effect Vue melacak perubahan bahasa.
 */
export function t(key: string, named?: Record<string, unknown>): string {
  void i18n.global.locale.value
  if (named === undefined) {
    return i18n.global.t(key)
  }
  return i18n.global.t(key, named)
}
