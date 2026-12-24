import { afterEach, describe, expect, it } from 'vitest'
import { i18n, setI18nLocale } from './index'
import { t as id } from './id'
import { t as en } from './en'

type Messages = Record<string, unknown>

function flatten(messages: Messages, prefix = ''): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [key, value] of Object.entries(messages)) {
    const path = prefix ? `${prefix}.${key}` : key
    if (typeof value === 'string') {
      out[path] = value
    } else if (value && typeof value === 'object') {
      Object.assign(out, flatten(value as Messages, path))
    }
  }
  return out
}

function placeholders(text: string): string[] {
  return [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort()
}

describe('i18n', () => {
  afterEach(() => {
    setI18nLocale('id')
  })

  it('memiliki himpunan key yang identik antara id dan en', () => {
    expect(Object.keys(flatten(en as Messages)).sort()).toEqual(Object.keys(flatten(id as Messages)).sort())
  })

  it('tidak memiliki string kosong dan placeholder parameternya sama', () => {
    const idFlat = flatten(id as Messages)
    const enFlat = flatten(en as Messages)
    for (const [key, value] of Object.entries(idFlat)) {
      expect(value.trim().length, key).toBeGreaterThan(0)
    }
    for (const [key, value] of Object.entries(enFlat)) {
      expect(value.trim().length, key).toBeGreaterThan(0)
      expect(placeholders(value), key).toEqual(placeholders(idFlat[key]))
    }
  })

  it('default locale adalah id dan dapat diganti ke en', () => {
    expect(i18n.global.locale.value).toBe('id')
    expect(i18n.global.t('nav.architecture')).toBe(id.nav.architecture)

    setI18nLocale('en')
    expect(i18n.global.locale.value).toBe('en')
    expect(document.documentElement.lang).toBe('en')
    expect(i18n.global.t('nav.architecture')).toBe(en.nav.architecture)
  })

  it('menginterpolasi parameter pada pesan', () => {
    setI18nLocale('id')
    expect(i18n.global.t('header.activityBadge', { count: 3 })).toContain('3')
    setI18nLocale('en')
    expect(i18n.global.t('header.signedInAs', { username: 'tengku' })).toContain('tengku')
  })
})
