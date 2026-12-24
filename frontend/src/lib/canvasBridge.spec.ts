import { describe, expect, it } from 'vitest'
import {
  CANVAS_SOURCE,
  isCanvasMessage,
  parseCanvasMessage,
  sanitizeInspectPayload,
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
    for (const type of ['ready', 'inspect', 'console', 'error', 'navigate', 'resize']) {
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
