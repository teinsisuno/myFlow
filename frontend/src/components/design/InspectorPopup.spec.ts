import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import InspectorPopup from './InspectorPopup.vue'
import type { InspectorData } from '../../lib/canvasBridge'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

enableAutoUnmount(afterEach)

function data(over: Partial<InspectorData> = {}): InspectorData {
  return {
    id: 'ds-button-primary-001',
    tag: 'button',
    cssClass: 'mf-btn mf-btn-primary',
    tailwindClass: 'bg-blue-500 px-4',
    designToken: 'color-primary radius-md',
    dimensions: 'min-height 36px',
    states: ['default', 'hover', 'focus'],
    events: ['click'],
    accessibility: 'Label teks jelas',
    description: 'Tombol aksi utama',
    x: 100,
    y: 120,
    ...over,
  }
}

function field(wrapper: ReturnType<typeof mount>, name: string) {
  return wrapper.find(`[data-inspector-field="${name}"]`)
}

describe('InspectorPopup', () => {
  beforeEach(() => {
    setI18nLocale('id')
  })

  afterEach(() => {
    setI18nLocale('id')
  })

  it('menampilkan seluruh field Inspector dari data komponen', () => {
    const wrapper = mount(InspectorPopup, { props: { data: data() } })
    expect(wrapper.find('[data-inspector]').attributes('aria-label')).toBe(id.design.inspector.title)

    const expectations: Array<[string, string]> = [
      ['componentId', 'ds-button-primary-001'],
      ['tag', 'button'],
      ['cssClass', 'mf-btn mf-btn-primary'],
      ['tailwind', 'bg-blue-500 px-4'],
      ['designToken', 'color-primary radius-md'],
      ['dimensions', 'min-height 36px'],
      ['states', 'default, hover, focus'],
      ['events', 'click'],
      ['accessibility', 'Label teks jelas'],
      ['description', 'Tombol aksi utama'],
    ]
    for (const [name, value] of expectations) {
      const row = field(wrapper, name)
      expect(row.exists(), name).toBe(true)
      expect(row.text()).toContain(value)
    }
    expect(field(wrapper, 'componentId').text()).toContain(id.design.inspector.componentId)
    expect(field(wrapper, 'tag').text()).toContain(id.design.inspector.tag)
    expect(field(wrapper, 'cssClass').text()).toContain(id.design.inspector.cssClass)
    expect(field(wrapper, 'tailwind').text()).toContain(id.design.inspector.tailwind)
    expect(field(wrapper, 'designToken').text()).toContain(id.design.inspector.designToken)
    expect(field(wrapper, 'dimensions').text()).toContain(id.design.inspector.dimensions)
    expect(field(wrapper, 'states').text()).toContain(id.design.inspector.states)
    expect(field(wrapper, 'events').text()).toContain(id.design.inspector.events)
    expect(field(wrapper, 'accessibility').text()).toContain(id.design.inspector.accessibility)
    expect(field(wrapper, 'description').text()).toContain(id.design.inspector.description)
  })

  it('menampilkan tanda kosong untuk field opsional yang tidak ada', () => {
    const wrapper = mount(InspectorPopup, {
      props: { data: data({ designToken: '', states: [], events: [], accessibility: '', description: '' }) },
    })
    expect(field(wrapper, 'designToken').text()).toContain(id.design.inspector.empty)
    expect(field(wrapper, 'states').text()).toContain(id.design.inspector.empty)
    expect(field(wrapper, 'events').text()).toContain(id.design.inspector.empty)
    expect(field(wrapper, 'accessibility').text()).toContain(id.design.inspector.empty)
    expect(field(wrapper, 'description').text()).toContain(id.design.inspector.empty)
  })

  it('memposisikan popup dekat koordinat klik dan meng-clamp ke viewport', async () => {
    // jsdom: innerWidth 1024, innerHeight 768.
    const near = mount(InspectorPopup, { props: { data: data({ x: 10, y: 10 }) } })
    expect(near.find('[data-inspector]').attributes('style')).toContain('left: 22px')
    expect(near.find('[data-inspector]').attributes('style')).toContain('top: 22px')

    const far = mount(InspectorPopup, { props: { data: data({ x: 1010, y: 760 }) } })
    const style = far.find('[data-inspector]').attributes('style')
    // left clamp = 1024 - 300 - 12 = 712; top clamp = 768 - 320 - 12 = 436.
    expect(style).toContain('left: 712px')
    expect(style).toContain('top: 436px')
  })

  it('tombol tutup emit close', async () => {
    const wrapper = mount(InspectorPopup, { props: { data: data() } })
    await wrapper.find('[data-action="close-inspector"]').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('meng-clamp posisi memakai tinggi popup terukur, bukan konstanta', async () => {
    const spy = vi
      .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
      .mockImplementation(function (this: HTMLElement) {
        const height = this.hasAttribute('data-inspector') ? 500 : 0
        return {
          width: 300,
          height,
          top: 0,
          left: 0,
          right: 300,
          bottom: height,
          x: 0,
          y: 0,
          toJSON() {
            return {}
          },
        } as DOMRect
      })
    try {
      const wrapper = mount(InspectorPopup, { props: { data: data({ x: 1010, y: 760 }) } })
      await flushPromises()
      // vh 768 → tinggi terukur 500 → maxTop = 768 - 500 - 12 = 256.
      expect(wrapper.find('[data-inspector]').attributes('style')).toContain('top: 256px')
    } finally {
      spy.mockRestore()
    }
  })
})
