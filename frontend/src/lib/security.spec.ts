import { describe, expect, it } from 'vitest'
import { CANVAS_SOURCE, parseCanvasMessage, sanitizeInspectPayload, sanitizeNavigatePayload, sanitizeRuntimeErrorPayload } from './canvasBridge'
import { renderMarkdown } from './markdown'

const parse = (html: string): HTMLElement => {
  const div = document.createElement('div')
  div.innerHTML = html
  return div
}

describe('security: markdown XSS payloads', () => {
  const payloads: Array<{ name: string; input: string }> = [
    { name: 'script tag', input: '<script>alert(1)</script>' },
    { name: 'script mixed case', input: '<ScRiPt src="https://evil.test/x.js"></ScRiPt>' },
    { name: 'img onerror', input: '<img src=x onerror="alert(1)">' },
    { name: 'svg onload', input: '<svg onload="alert(1)"></svg>' },
    { name: 'iframe srcdoc', input: '<iframe srcdoc="<script>alert(1)</script>"></iframe>' },
    { name: 'object/embed', input: '<object data="javascript:alert(1)"></object><embed src="x">' },
    { name: 'body onload', input: '<body onload="alert(1)">' },
    { name: 'style expression', input: '<div style="background:url(javascript:alert(1))">x</div>' },
    { name: 'meta refresh', input: '<meta http-equiv="refresh" content="0;url=javascript:alert(1)">' },
    { name: 'anchor event', input: '<a href="javascript:alert(1)" onclick="alert(1)">klik</a>' },
    { name: 'details ontoggle', input: '<details open ontoggle="alert(1)">x</details>' },
    { name: 'markdown javascript link', input: '[klik](javascript:alert(1))' },
    { name: 'markdown javascript link mixed case', input: '[klik](JaVaScRiPt:alert(1))' },
    { name: 'markdown data link', input: '[klik](data:text/html,<script>alert(1)</script>)' },
    { name: 'markdown vbscript link', input: '[klik](vbscript:msgbox(1))' },
    { name: 'markdown image javascript', input: '![x](javascript:alert(1))' },
    { name: 'markdown image data svg', input: '![x](data:image/svg+xml,<svg onload=alert(1)>)' },
    { name: 'entity encoded javascript href', input: '<a href="&#106;&#97;&#118;&#97;&#115;&#99;&#114;&#105;&#112;&#116;&#58;alert(1)">x</a>' },
    { name: 'null byte in script', input: '<scr\u0000ipt>alert(1)</script>' },
    { name: 'autolink expression', input: 'https://example.test/"><img src=x onerror=alert(1)>' },
  ]

  for (const { name, input } of payloads) {
    it(`menetralkan ${name}`, () => {
      const html = renderMarkdown(input)
      const dom = parse(html)
      expect(dom.querySelector('script')).toBeNull()
      expect(dom.querySelector('iframe')).toBeNull()
      expect(dom.querySelector('object')).toBeNull()
      expect(dom.querySelector('embed')).toBeNull()
      expect(dom.querySelector('meta')).toBeNull()
      expect(dom.querySelector('svg')).toBeNull()
      expect(dom.querySelector('[onerror]')).toBeNull()
      expect(dom.querySelector('[onload]')).toBeNull()
      expect(dom.querySelector('[onclick]')).toBeNull()
      expect(dom.querySelector('[ontoggle]')).toBeNull()
      for (const a of Array.from(dom.querySelectorAll('a'))) {
        const href = (a.getAttribute('href') ?? '').trim().toLowerCase()
        expect(href.startsWith('javascript:')).toBe(false)
        expect(href.startsWith('data:')).toBe(false)
        expect(href.startsWith('vbscript:')).toBe(false)
      }
      for (const img of Array.from(dom.querySelectorAll('img'))) {
        const src = (img.getAttribute('src') ?? '').trim().toLowerCase()
        expect(src.startsWith('javascript:')).toBe(false)
        expect(src.startsWith('data:')).toBe(false)
      }
      // HTML mentah di-escape menjadi teks (tidak menjadi elemen/atribut aktif);
      // pemeriksaan DOM di atas memastikan tidak ada elemen/event handler hidup.
      expect(html.toLowerCase()).not.toContain('<script')
      expect(dom.querySelector('img[onerror]')).toBeNull()
      expect(dom.querySelector('svg[onload]')).toBeNull()
      expect(dom.querySelector('body[onload]')).toBeNull()
    })
  }

  it('markdown aman menampilkan format dasar dan tautan https', () => {
    const html = renderMarkdown('**tebal** [situs](https://example.test) \n\n- satu\n- dua')
    const dom = parse(html)
    expect(dom.querySelector('strong')?.textContent).toBe('tebal')
    const a = dom.querySelector('a')
    expect(a?.getAttribute('href')).toBe('https://example.test')
    expect(dom.querySelectorAll('li').length).toBe(2)
  })
})

describe('security: canvas bridge spoofing', () => {
  const iframeWindow = {} as Window
  const attackerWindow = {} as Window

  it('menolak pesan dengan source jendela lain walau origin null dan tipe valid', () => {
    const data = { source: CANVAS_SOURCE, type: 'inspect', payload: { id: 'btn-1' } }
    expect(parseCanvasMessage({ source: attackerWindow, origin: 'null', data }, iframeWindow)).toBeNull()
    expect(parseCanvasMessage({ source: iframeWindow, origin: 'https://evil.test', data }, iframeWindow)).toBeNull()
    expect(parseCanvasMessage({ source: iframeWindow, origin: 'null', data }, null)).toBeNull()
  })

  it('menolak tipe tidak dikenal dan source palsu', () => {
    const bad = [
      { source: 'evil', type: 'inspect', payload: {} },
      { source: CANVAS_SOURCE, type: 'eval', payload: {} },
      { source: CANVAS_SOURCE, type: 'inspect;alert(1)', payload: {} },
      { source: CANVAS_SOURCE, type: 12, payload: {} },
      null,
      'ready',
    ]
    for (const data of bad) {
      expect(parseCanvasMessage({ source: iframeWindow, origin: 'null', data }, iframeWindow)).toBeNull()
    }
  })

  it('sanitizeInspectPayload membatasi panjang string dan koordinat', () => {
    const payload = sanitizeInspectPayload({
      id: 'x'.repeat(5000),
      tag: 'T'.repeat(500),
      classes: 'c'.repeat(5000),
      tailwind: 't'.repeat(5000),
      tokens: 'k'.repeat(5000),
      x: Number.POSITIVE_INFINITY,
      y: Number.NaN,
    })
    expect(payload?.id.length).toBe(128)
    expect(payload?.tag.length).toBe(40)
    expect(payload?.classes.length).toBe(300)
    expect(payload?.tailwind.length).toBe(300)
    expect(payload?.tokens.length).toBe(300)
    expect(payload?.x).toBe(0)
    expect(payload?.y).toBe(0)
    expect(sanitizeInspectPayload({ id: '   ' })).toBeNull()
    expect(sanitizeInspectPayload(null)).toBeNull()
  })

  it('sanitizeNavigatePayload menolak skema berbahaya dan karakter kontrol', () => {
    const bad = [
      'javascript:alert(1)',
      'JAVASCRIPT:alert(1)',
      '  javascript:alert(1)',
      'java\nscript:alert(1)',
      'data:text/html,<script>alert(1)</script>',
      'vbscript:msgbox(1)',
      'vbscript\u0000:msgbox(1)',
    ]
    for (const target of bad) {
      expect(sanitizeNavigatePayload({ target })).toBeNull()
    }
    expect(sanitizeNavigatePayload({ target: '#' })).toEqual({ target: '#' })
    expect(sanitizeNavigatePayload({ target: '/produk/1' })).toEqual({ target: '/produk/1' })
    expect(sanitizeNavigatePayload({ target: 42 })).toBeNull()
  })

  it('sanitizeRuntimeErrorPayload tidak menebak node_key dan membatasi panjang', () => {
    const p = sanitizeRuntimeErrorPayload({
      message: 'm'.repeat(5000),
      stack: 's'.repeat(20000),
      level: 'nuclear',
      node_key: 123,
      timestamp: 't'.repeat(200),
    })
    expect(p?.message.length).toBe(2000)
    expect(p?.stack.length).toBe(10000)
    expect(p?.level).toBe('error')
    expect(p?.nodeKey).toBeNull()
    expect(p?.timestamp.length).toBe(64)
    expect(sanitizeRuntimeErrorPayload({ message: '   ' })).toBeNull()
  })
})
