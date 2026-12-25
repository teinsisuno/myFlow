import { describe, expect, it } from 'vitest'
import {
  CANVAS_SOURCE,
  isCanvasMessage,
  parseCanvasMessage,
  sanitizeInspectPayload,
  sanitizeNavigatePayload,
  sanitizeRuntimeErrorPayload,
} from './canvasBridge'

const frameWindow = {} as Window
const otherWindow = {} as Window

describe('canvasBridge', () => {
  it('menerima pesan valid dari iframe dengan origin null', () => {
    const data = { source: CANVAS_SOURCE, type: 'inspect', payload: { id: 'ds-1' } }
    const msg = parseCanvasMessage({ source: frameWindow, origin: 'null', data }, frameWindow)
    expect(msg).toEqual(data)
  })

  it('mengabaikan pesan dari sumber selain iframe', () => {
    const data = { source: CANVAS_SOURCE, type: 'ready', payload: {} }
    expect(parseCanvasMessage({ source: otherWindow, origin: 'null', data }, frameWindow)).toBeNull()
    expect(parseCanvasMessage({ source: null, origin: 'null', data }, frameWindow)).toBeNull()
    expect(parseCanvasMessage({ source: frameWindow, origin: 'null', data }, null)).toBeNull()
  })

  it('mengabaikan origin selain "null" dan pesan tidak dikenal', () => {
    const data = { source: CANVAS_SOURCE, type: 'ready', payload: {} }
    expect(parseCanvasMessage({ source: frameWindow, origin: 'https://evil.test', data }, frameWindow)).toBeNull()
    expect(parseCanvasMessage({ source: frameWindow, origin: '', data }, frameWindow)).toBeNull()
    expect(
      parseCanvasMessage({ source: frameWindow, origin: 'null', data: { source: 'lain', type: 'ready' } }, frameWindow),
    ).toBeNull()
    expect(
      parseCanvasMessage({ source: frameWindow, origin: 'null', data: { source: CANVAS_SOURCE, type: 'bogus' } }, frameWindow),
    ).toBeNull()
    expect(parseCanvasMessage({ source: frameWindow, origin: 'null', data: null }, frameWindow)).toBeNull()
  })

  it('isCanvasMessage mengenali tipe yang diizinkan', () => {
    for (const type of ['ready', 'inspect', 'console', 'error', 'navigate', 'resize', 'runtime-error']) {
      expect(isCanvasMessage({ source: CANVAS_SOURCE, type })).toBe(true)
    }
    expect(isCanvasMessage({ source: CANVAS_SOURCE, type: 'cmd' })).toBe(false)
    expect(isCanvasMessage('myflow-canvas')).toBe(false)
  })

  it('sanitizeInspectPayload membersihkan dan membatasi payload', () => {
    const payload = sanitizeInspectPayload({
      id: 'ds-button-primary-001',
      tag: 'BUTTON',
      classes: 'mf-btn',
      tailwind: 'px-4',
      tokens: 'color-primary',
      x: 12.5,
      y: 30,
      extra: 'diabaikan',
    })
    expect(payload).toEqual({
      id: 'ds-button-primary-001',
      tag: 'button',
      classes: 'mf-btn',
      tailwind: 'px-4',
      tokens: 'color-primary',
      x: 12.5,
      y: 30,
    })
    expect(sanitizeInspectPayload(null)).toBeNull()
    expect(sanitizeInspectPayload('teks')).toBeNull()
    expect(sanitizeInspectPayload({ tag: 'button' })).toBeNull()
    expect(sanitizeInspectPayload({ id: '   ' })).toBeNull()

    const weird = sanitizeInspectPayload({ id: 'x'.repeat(500), tag: 123, classes: 9, x: Number.NaN, y: '5' })
    expect(weird).not.toBeNull()
    expect(weird!.id).toHaveLength(128)
    expect(weird!.tag).toBe('')
    expect(weird!.classes).toBe('')
    expect(weird!.x).toBe(0)
    expect(weird!.y).toBe(0)
  })
})

describe('sanitizeNavigatePayload', () => {
  it('menerima target navigasi internal yang aman', () => {
    expect(sanitizeNavigatePayload({ target: ' /produk ' })).toEqual({ target: '/produk' })
    expect(sanitizeNavigatePayload({ target: '#/keranjang' })).toEqual({ target: '#/keranjang' })
    expect(sanitizeNavigatePayload({ target: 'halaman-2', extra: 'diabaikan' })).toEqual({ target: 'halaman-2' })
  })

  it('menolak payload bukan objek, target kosong, skema berbahaya, dan membatasi panjang', () => {
    expect(sanitizeNavigatePayload(null)).toBeNull()
    expect(sanitizeNavigatePayload('produk')).toBeNull()
    expect(sanitizeNavigatePayload({})).toBeNull()
    expect(sanitizeNavigatePayload({ target: 123 })).toBeNull()
    expect(sanitizeNavigatePayload({ target: '   ' })).toBeNull()
    expect(sanitizeNavigatePayload({ target: 'javascript:alert(1)' })).toBeNull()
    expect(sanitizeNavigatePayload({ target: 'DATA:text/html,x' })).toBeNull()
    expect(sanitizeNavigatePayload({ target: 'vbscript:msgbox' })).toBeNull()
    const long = sanitizeNavigatePayload({ target: '/produk' + 'x'.repeat(400) })
    expect(long).not.toBeNull()
    expect(long!.target).toHaveLength(300)
    expect(sanitizeNavigatePayload({ target: '/pro\u0000duk' })).toEqual({ target: '/produk' })
  })
})

describe('sanitizeRuntimeErrorPayload', () => {
  it('menormalkan payload error runtime dan mempertahankan node_key yang valid', () => {
    const payload = sanitizeRuntimeErrorPayload({
      message: '  TypeError: boom  ',
      stack: 'at onclick (about:srcdoc:3:1)',
      level: 'error',
      node_key: ' produk-btn-01 ',
      timestamp: '2026-01-02T03:04:05Z',
      extra: 'dibuang',
    })
    expect(payload).toEqual({
      message: 'TypeError: boom',
      stack: 'at onclick (about:srcdoc:3:1)',
      level: 'error',
      nodeKey: 'produk-btn-01',
      timestamp: '2026-01-02T03:04:05Z',
    })
  })

  it('memetakan level warning/warn/info dan node_key kosong menjadi null', () => {
    expect(sanitizeRuntimeErrorPayload({ message: 'peringatan', level: 'warn' })?.level).toBe('warning')
    expect(sanitizeRuntimeErrorPayload({ message: 'peringatan', level: 'WARNING' })?.level).toBe('warning')
    expect(sanitizeRuntimeErrorPayload({ message: 'info', level: 'info' })?.level).toBe('info')
    expect(sanitizeRuntimeErrorPayload({ message: 'lain', level: 'fatal' })?.level).toBe('error')
    expect(sanitizeRuntimeErrorPayload({ message: 'x', node_key: '' })?.nodeKey).toBeNull()
    expect(sanitizeRuntimeErrorPayload({ message: 'x', node_key: 123 })?.nodeKey).toBeNull()
    expect(sanitizeRuntimeErrorPayload({ message: 'x', node_key: '   ' })?.nodeKey).toBeNull()
  })

  it('menolak payload invalid dan membatasi panjang isian', () => {
    expect(sanitizeRuntimeErrorPayload(null)).toBeNull()
    expect(sanitizeRuntimeErrorPayload('teks')).toBeNull()
    expect(sanitizeRuntimeErrorPayload({ message: '   ' })).toBeNull()
    expect(sanitizeRuntimeErrorPayload({ message: 42 })).toBeNull()
    const big = sanitizeRuntimeErrorPayload({
      message: 'm'.repeat(3000),
      stack: 's'.repeat(20000),
      node_key: 'k'.repeat(300),
      timestamp: 't'.repeat(200),
    })
    expect(big).not.toBeNull()
    expect(big!.message).toHaveLength(2000)
    expect(big!.stack).toHaveLength(10000)
    expect(big!.nodeKey).toHaveLength(128)
    expect(big!.timestamp).toHaveLength(64)
  })
})
