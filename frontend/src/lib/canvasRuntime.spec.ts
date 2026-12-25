import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  CANVAS_RUNTIME_MARKER,
  CANVAS_RUNTIME_SCRIPT,
  postCanvasHighlight,
  sanitizeHighlightKeys,
  withCanvasRuntime,
} from './canvasRuntime'

describe('withCanvasRuntime', () => {
  it('mengganti penanda runtime dengan script inline', () => {
    const doc = `<!doctype html><html><head><style>:root{}</style>${CANVAS_RUNTIME_MARKER}<title>X</title></head><body><main data-myflow-id="a-b-01">Hai</main></body></html>`
    const out = withCanvasRuntime(doc)
    expect(out).not.toContain(CANVAS_RUNTIME_MARKER)
    expect(out).toContain('<script>')
    expect(out).toContain('runtime-error')
    const markerPos = out.indexOf('<script>')
    const mainPos = out.indexOf('data-myflow-id="a-b-01"')
    expect(markerPos).toBeGreaterThan(0)
    expect(markerPos).toBeLessThan(mainPos)
    // Script runtime harus di dalam <head> sebelum </head> (terpasang sebelum halaman).
    expect(markerPos).toBeLessThan(out.indexOf('<title>'))
    expect(out).toContain('</body>')
  })

  it('menyisipkan sebelum </body> bila penanda tidak ada, atau di akhir jika tak ada body', () => {
    const withBody = '<!doctype html><html><body><main data-myflow-id="a-b-01">Hai</main></body></html>'
    const out1 = withCanvasRuntime(withBody)
    expect(out1.indexOf('<script>')).toBeLessThan(out1.lastIndexOf('</body>'))
    expect(out1.indexOf('<script>')).toBeGreaterThan(out1.indexOf('data-myflow-id="a-b-01"'))

    const fragment = '<main data-myflow-id="a-b-01">Hai</main>'
    const out2 = withCanvasRuntime(fragment)
    expect(out2.startsWith(fragment)).toBe(true)
    expect(out2).toContain('<script>')
  })

  it('menetralkan urutan penutup script di sumber runtime kustom', () => {
    const out = withCanvasRuntime('<body></body>', 'var x = "</script><img>";')
    expect(out).not.toContain('</script><img>')
    expect(out).toContain('<\\/script><img>')
  })
})

describe('highlight protocol', () => {
  it('sanitizeHighlightKeys membersihkan input', () => {
    expect(sanitizeHighlightKeys(['btn-x-01', ' btn-y-02 ', '', 42, null])).toEqual(['btn-x-01', 'btn-y-02'])
    expect(sanitizeHighlightKeys('bukan array')).toEqual([])
    expect(sanitizeHighlightKeys(null)).toEqual([])
    expect(sanitizeHighlightKeys(['k'.repeat(300)])[0]).toHaveLength(128)
    const many = Array.from({ length: 250 }, (_, i) => `kunci-${i}`)
    expect(sanitizeHighlightKeys(many)).toHaveLength(200)
  })

  it('postCanvasHighlight mengirim pesan protokol parent dan menolak window null', () => {
    const postMessage = vi.fn()
    const win = { postMessage } as unknown as Window
    expect(postCanvasHighlight(win, ['btn-x-01'])).toBe(true)
    expect(postMessage).toHaveBeenCalledWith(
      {
        source: 'myflow-parent',
        type: 'highlight',
        node_keys: ['btn-x-01'],
        payload: { node_keys: ['btn-x-01'] },
      },
      '*',
    )
    expect(postCanvasHighlight(null, ['btn-x-01'])).toBe(false)
  })
})

describe('CANVAS_RUNTIME_SCRIPT di dokumen jsdom', () => {
  const posted: Array<{ source: string; type: string; payload: Record<string, unknown> }> = []
  const originalPostMessage = window.postMessage
  let readyMessage: { type: string; payload: Record<string, unknown> } | null = null

  beforeAll(() => {
    // Di jsdom top-level window.parent === window; rekam parent.postMessage.
    window.postMessage = ((data: unknown) => {
      const msg = data as { source?: string; type?: string; payload?: Record<string, unknown> }
      if (msg && msg.source === 'myflow-canvas') {
        posted.push({ source: String(msg.source), type: String(msg.type), payload: msg.payload ?? {} })
      }
    }) as typeof window.postMessage
    // eslint-disable-next-line no-new-func
    new Function(CANVAS_RUNTIME_SCRIPT)()
    readyMessage = posted.find((m) => m.type === 'ready') ?? null
  })

  afterAll(() => {
    window.postMessage = originalPostMessage
  })

  beforeEach(() => {
    posted.length = 0
    document.body.innerHTML = ''
  })

  it('mengirim ready dengan mode debug', () => {
    expect(readyMessage).not.toBeNull()
    expect(readyMessage!.payload.mode).toBe('debug')
  })

  it('menangkap window error & unhandledrejection lalu memetakan node_key dari interaksi DOM sinkron', async () => {
    document.body.innerHTML = '<button data-myflow-id="btn-rusak-01">Rusak</button>'
    const button = document.querySelector('button') as HTMLButtonElement

    // Error tanpa konteks DOM → node_key null (tidak menebak).
    window.dispatchEvent(new ErrorEvent('error', { message: 'Error tanpa node', error: new Error('Error tanpa node') }))
    let runtime = posted.filter((m) => m.type === 'runtime-error')
    expect(runtime).toHaveLength(1)
    expect(runtime[0].payload).toMatchObject({ message: 'Error tanpa node', level: 'error', node_key: null })
    expect(typeof runtime[0].payload.stack).toBe('string')
    expect(typeof runtime[0].payload.timestamp).toBe('string')

    // Interaksi click pada elemen ber-ID diikuti error sinkron → node_key elemen.
    button.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    window.dispatchEvent(new ErrorEvent('error', { message: 'Gagal beli', error: new Error('Gagal beli') }))
    runtime = posted.filter((m) => m.type === 'runtime-error')
    expect(runtime).toHaveLength(2)
    expect(runtime[1].payload.node_key).toBe('btn-rusak-01')

    // Setelah event loop, interaksi lama tidak lagi melekat ke error asinkron.
    await new Promise((resolve) => setTimeout(resolve, 10))
    document.body.innerHTML = ''
    window.dispatchEvent(new ErrorEvent('error', { message: 'Error asinkron', error: new Error('Error asinkron') }))
    runtime = posted.filter((m) => m.type === 'runtime-error')
    expect(runtime[2].payload.node_key).toBeNull()

    // unhandledrejection juga ditangani.
    const rej = new Event('unhandledrejection') as Event & { reason?: unknown }
    rej.reason = new Error('Promise gagal')
    window.dispatchEvent(rej)
    runtime = posted.filter((m) => m.type === 'runtime-error')
    expect(runtime).toHaveLength(4)
    expect(runtime[3].payload.message).toBe('Promise gagal')
  })

  it('membungkus console.error & console.warn menjadi pesan console dengan level benar', () => {
    document.body.innerHTML = '<button data-myflow-id="btn-konsol-01">Konsol</button>'
    const button = document.querySelector('button') as HTMLButtonElement
    button.focus()
    const origError = console.error
    const origWarn = console.warn
    try {
      console.error('console error', new Error('detail'))
      console.warn('console warning')
    } finally {
      console.error = origError
      console.warn = origWarn
    }
    const consoles = posted.filter((m) => m.type === 'console')
    expect(consoles).toHaveLength(2)
    expect(consoles[0].payload).toMatchObject({ level: 'error', node_key: 'btn-konsol-01' })
    expect(String(consoles[0].payload.message)).toContain('console error')
    expect(consoles[1].payload).toMatchObject({ level: 'warning', message: 'console warning', node_key: 'btn-konsol-01' })
  })

  it('menerapkan dan membersihkan highlight berdasarkan pesan parent', () => {
    document.body.innerHTML =
      '<button data-myflow-id="btn-hl-01" style="outline: 1px solid blue">A</button><button data-myflow-id="btn-hl-02">B</button>'
    const a = document.querySelector('[data-myflow-id="btn-hl-01"]') as HTMLElement
    const b = document.querySelector('[data-myflow-id="btn-hl-02"]') as HTMLElement

    window.dispatchEvent(
      new MessageEvent('message', {
        data: { source: 'myflow-parent', type: 'highlight', payload: { node_keys: ['btn-hl-01'] } },
        source: window,
      }),
    )
    expect(a.getAttribute('data-mf-error-highlight')).toBe('1')
    expect(a.style.outline).toBe('2px solid rgb(239, 68, 68)')
    expect(a.style.outlineOffset).toBe('2px')
    expect(b.getAttribute('data-mf-error-highlight')).toBeNull()

    // Ganti highlight ke node lain → outline lama dipulihkan.
    window.dispatchEvent(
      new MessageEvent('message', {
        data: { source: 'myflow-parent', type: 'highlight', payload: { node_keys: ['btn-hl-02'] } },
        source: window,
      }),
    )
    expect(a.getAttribute('data-mf-error-highlight')).toBeNull()
    expect(a.style.outline).toBe('1px solid blue')
    expect(b.style.outline).toBe('2px solid rgb(239, 68, 68)')

    // Sumber asing / tipe tak dikenal diabaikan.
    window.dispatchEvent(
      new MessageEvent('message', {
        data: { source: 'asing', type: 'highlight', payload: { node_keys: ['btn-hl-01'] } },
        source: window,
      }),
    )
    expect(a.getAttribute('data-mf-error-highlight')).toBeNull()

    // Bentuk pesan top-level node_keys juga diterima.
    window.dispatchEvent(
      new MessageEvent('message', {
        data: { source: 'myflow-parent', type: 'highlight', node_keys: ['btn-hl-01'] },
        source: window,
      }),
    )
    expect(a.getAttribute('data-mf-error-highlight')).toBe('1')

    // Highlight kosong membersihkan semua.
    window.dispatchEvent(
      new MessageEvent('message', {
        data: { source: 'myflow-parent', type: 'highlight', payload: { node_keys: [] } },
        source: window,
      }),
    )
    expect(a.style.outline).toBe('1px solid blue')
    expect(b.style.outline).toBe('')
    expect(b.getAttribute('data-mf-error-highlight')).toBeNull()
  })

  it('memetakan error ke elemen dengan data-myflow-node sebagai fallback', () => {
    document.body.innerHTML = '<div data-myflow-node="node-lama-01">Lama</div>'
    const el = document.querySelector('div') as HTMLElement
    el.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    window.dispatchEvent(new ErrorEvent('error', { message: 'Error node lama', error: new Error('Error node lama') }))
    const runtime = posted.filter((m) => m.type === 'runtime-error')
    expect(runtime[runtime.length - 1].payload.node_key).toBe('node-lama-01')
  })
})
