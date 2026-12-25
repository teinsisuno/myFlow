import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import SandboxFrame from './SandboxFrame.vue'

enableAutoUnmount(afterEach)

async function mountFrame() {
  const wrapper = mount(SandboxFrame, {
    props: { srcdoc: '<!doctype html><html><body><p>hai</p></body></html>', title: 'Preview Design System' },
    attachTo: document.body,
  })
  const iframe = wrapper.find('iframe')
  const el = iframe.element as HTMLIFrameElement
  return { wrapper, iframe, frameWindow: el.contentWindow }
}

function dispatchMessage(data: unknown, source: unknown, origin = 'null') {
  const event = new MessageEvent('message', { data, origin })
  Object.defineProperty(event, 'source', { value: source })
  window.dispatchEvent(event)
}

describe('SandboxFrame', () => {
  it('merender iframe sandbox allow-scripts tanpa allow-same-origin dengan srcdoc & title', async () => {
    const { iframe } = await mountFrame()
    expect(iframe.attributes('sandbox')).toBe('allow-scripts')
    expect(iframe.attributes('sandbox')).not.toContain('allow-same-origin')
    expect(iframe.attributes('srcdoc')).toContain('<p>hai</p>')
    expect(iframe.attributes('title')).toBe('Preview Design System')
    expect(iframe.attributes('data-sandbox-frame')).toBeDefined()
  })

  it('meneruskan pesan inspect yang valid dari iframe sebagai payload tersanitasi', async () => {
    const { wrapper, frameWindow } = await mountFrame()
    expect(frameWindow).toBeTruthy()
    dispatchMessage(
      {
        source: 'myflow-canvas',
        type: 'inspect',
        payload: {
          id: 'ds-button-primary-001',
          tag: 'BUTTON',
          classes: 'mf-btn mf-btn-primary',
          tailwind: 'px-4',
          tokens: 'color-primary',
          x: 40,
          y: 52,
        },
        extra: 'dibuang',
      },
      frameWindow,
    )
    const events = wrapper.emitted('inspect')!
    expect(events).toHaveLength(1)
    expect(events[0][0]).toEqual({
      id: 'ds-button-primary-001',
      tag: 'button',
      classes: 'mf-btn mf-btn-primary',
      tailwind: 'px-4',
      tokens: 'color-primary',
      x: 40,
      y: 52,
    })
  })

  it('mengabaikan pesan dari sumber asing, origin salah, tipe tak dikenal, dan payload invalid', async () => {
    const { wrapper, frameWindow } = await mountFrame()

    // Sumber asing (window parent sendiri).
    dispatchMessage({ source: 'myflow-canvas', type: 'inspect', payload: { id: 'x' } }, window)
    // Origin salah walau sumber benar.
    dispatchMessage({ source: 'myflow-canvas', type: 'inspect', payload: { id: 'x' } }, frameWindow, 'https://evil.test')
    // Tipe tidak dikenal.
    dispatchMessage({ source: 'myflow-canvas', type: 'bogus', payload: { id: 'x' } }, frameWindow)
    // Payload inspect tanpa id.
    dispatchMessage({ source: 'myflow-canvas', type: 'inspect', payload: { tag: 'button' } }, frameWindow)
    // Payload navigate tidak valid (tanpa target string).
    dispatchMessage({ source: 'myflow-canvas', type: 'navigate', payload: { to: '/' } }, frameWindow)

    expect(wrapper.emitted('inspect')).toBeUndefined()
    expect(wrapper.emitted('ready')).toBeUndefined()
    expect(wrapper.emitted('console')).toBeUndefined()
    expect(wrapper.emitted('error')).toBeUndefined()
    expect(wrapper.emitted('navigate')).toBeUndefined()
  })

  it('meneruskan navigate internal yang valid sebagai payload tersanitasi', async () => {
    const { wrapper, frameWindow } = await mountFrame()
    dispatchMessage({ source: 'myflow-canvas', type: 'navigate', payload: { target: ' /produk ' } }, frameWindow)
    expect(wrapper.emitted('navigate')![0][0]).toEqual({ target: '/produk' })

    dispatchMessage({ source: 'myflow-canvas', type: 'navigate', payload: { target: 'javascript:alert(1)' } }, frameWindow)
    dispatchMessage({ source: 'other', type: 'navigate', payload: { target: '/produk' } }, frameWindow)
    expect(wrapper.emitted('navigate')).toHaveLength(1)

    // resize belum dipakai (masih diabaikan).
    dispatchMessage({ source: 'myflow-canvas', type: 'resize', payload: { height: 400 } }, frameWindow)
    expect(wrapper.emitted('navigate')).toHaveLength(1)
  })

  it('meneruskan runtime-error tersanitasi dan console debug (payload node_key/timestamp)', async () => {
    const { wrapper, frameWindow } = await mountFrame()
    dispatchMessage(
      {
        source: 'myflow-canvas',
        type: 'runtime-error',
        payload: {
          message: ' TypeError: boom ',
          stack: 'at onclick',
          level: 'error',
          node_key: 'btn-x-01',
          timestamp: '2026-01-02T03:04:05Z',
        },
      },
      frameWindow,
    )
    expect(wrapper.emitted('runtime-error')![0][0]).toEqual({
      message: 'TypeError: boom',
      stack: 'at onclick',
      level: 'error',
      nodeKey: 'btn-x-01',
      timestamp: '2026-01-02T03:04:05Z',
    })

    // Payload runtime-error invalid diabaikan.
    dispatchMessage({ source: 'myflow-canvas', type: 'runtime-error', payload: { message: '  ' } }, frameWindow)
    expect(wrapper.emitted('runtime-error')).toHaveLength(1)

    // console dari runtime DEBUG (ada node_key/timestamp) juga menjadi runtime-error.
    dispatchMessage(
      {
        source: 'myflow-canvas',
        type: 'console',
        payload: { message: 'console boom', stack: '', level: 'warning', node_key: null, timestamp: 't' },
      },
      frameWindow,
    )
    expect(wrapper.emitted('console')).toHaveLength(1)
    const runtimeEvents = wrapper.emitted('runtime-error')!
    expect(runtimeEvents).toHaveLength(2)
    expect(runtimeEvents[1][0]).toEqual({
      message: 'console boom',
      stack: '',
      level: 'warning',
      nodeKey: null,
      timestamp: 't',
    })

    // console biasa (Design System) tidak menjadi runtime-error.
    dispatchMessage({ source: 'myflow-canvas', type: 'console', payload: { level: 'error', message: 'biasa' } }, frameWindow)
    expect(wrapper.emitted('runtime-error')).toHaveLength(2)
    expect(wrapper.emitted('console')).toHaveLength(2)
  })

  it('mengirim pesan highlight ke iframe saat prop highlightKeys berubah atau frame siap', async () => {
    const wrapper = mount(SandboxFrame, {
      props: { srcdoc: '<!doctype html><html><body><button></button></body></html>', title: 'Debug', highlightKeys: [] },
      attachTo: document.body,
    })
    const frameWindow = (wrapper.find('iframe').element as HTMLIFrameElement).contentWindow!
    const postSpy = vi.spyOn(frameWindow, 'postMessage')

    await wrapper.setProps({ highlightKeys: ['btn-x-01', 'btn-y-02'] })
    expect(postSpy).toHaveBeenLastCalledWith(
      {
        source: 'myflow-parent',
        type: 'highlight',
        node_keys: ['btn-x-01', 'btn-y-02'],
        payload: { node_keys: ['btn-x-01', 'btn-y-02'] },
      },
      '*',
    )

    // Saat frame siap (mis. srcdoc dimuat ulang), highlight aktif dikirim ulang.
    postSpy.mockClear()
    dispatchMessage({ source: 'myflow-canvas', type: 'ready', payload: {} }, frameWindow)
    expect(postSpy).toHaveBeenCalledWith(
      {
        source: 'myflow-parent',
        type: 'highlight',
        node_keys: ['btn-x-01', 'btn-y-02'],
        payload: { node_keys: ['btn-x-01', 'btn-y-02'] },
      },
      '*',
    )

    await wrapper.setProps({ highlightKeys: [] })
    expect(postSpy).toHaveBeenLastCalledWith(
      { source: 'myflow-parent', type: 'highlight', node_keys: [], payload: { node_keys: [] } },
      '*',
    )
  })

  it('meneruskan ready, console, dan error dari iframe', async () => {
    const { wrapper, frameWindow } = await mountFrame()
    dispatchMessage({ source: 'myflow-canvas', type: 'ready', payload: { items: 10 } }, frameWindow)
    dispatchMessage({ source: 'myflow-canvas', type: 'console', payload: { level: 'error', message: 'boom' } }, frameWindow)
    dispatchMessage({ source: 'myflow-canvas', type: 'error', payload: { message: 'gagal' } }, frameWindow)

    expect(wrapper.emitted('ready')![0][0]).toEqual({ items: 10 })
    expect(wrapper.emitted('console')![0][0]).toEqual({ level: 'error', message: 'boom' })
    expect(wrapper.emitted('error')![0][0]).toEqual({ message: 'gagal' })
  })
})
