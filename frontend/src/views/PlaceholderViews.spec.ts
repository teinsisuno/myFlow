import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import DashboardView from './DashboardView.vue'
import IdeaView from './IdeaView.vue'
import ArchitectureView from './ArchitectureView.vue'
import DesignSystemView from './DesignSystemView.vue'
import UiUxView from './UiUxView.vue'
import BackendWiringView from './BackendWiringView.vue'
import { t as id } from '../i18n/id'
import { t as en } from '../i18n/en'
import { setI18nLocale } from '../i18n'

const cases = [
  { name: 'DashboardView', component: DashboardView, page: id.pages.dashboard, pageEn: en.pages.dashboard },
  { name: 'IdeaView', component: IdeaView, page: id.pages.idea, pageEn: en.pages.idea },
  { name: 'ArchitectureView', component: ArchitectureView, page: id.pages.architecture, pageEn: en.pages.architecture },
  { name: 'DesignSystemView', component: DesignSystemView, page: id.pages.designSystem, pageEn: en.pages.designSystem },
  { name: 'UiUxView', component: UiUxView, page: id.pages.uiUx, pageEn: en.pages.uiUx },
  { name: 'BackendWiringView', component: BackendWiringView, page: id.pages.backendWiring, pageEn: en.pages.backendWiring },
]

describe.each(cases)('$name', ({ component, page, pageEn }) => {
  afterEach(() => {
    setI18nLocale('id')
  })

  it('merender PageHeader dan placeholder berlabel jelas tanpa tombol mati', () => {
    const wrapper = mount(component)
    const text = wrapper.text()

    expect(wrapper.find('h2').text()).toBe(page.title)
    expect(text).toContain(page.description)
    expect(text).toContain(id.placeholder.title)
    expect(text).toContain(id.placeholder.description)
    expect(wrapper.findAll('button')).toHaveLength(0)
    expect(wrapper.findAll('a')).toHaveLength(0)
    expect(wrapper.findAll('input')).toHaveLength(0)
  })

  it('teks mengikuti locale aktif', () => {
    setI18nLocale('en')
    const wrapper = mount(component)

    expect(wrapper.find('h2').text()).toBe(pageEn.title)
    expect(wrapper.text()).toContain(pageEn.description)
    expect(wrapper.text()).toContain(en.placeholder.title)
  })
})
