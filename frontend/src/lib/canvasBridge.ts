/**
 * Protokol postMessage kanvas sandbox (PRD §7.3).
 *
 * Iframe dirender dengan `sandbox="allow-scripts"` (tanpa allow-same-origin)
 * sehingga origin-nya "null" dan tidak memiliki akses ke runtime Wails.
 * Pesan dari dalam frame: { source: "myflow-canvas", type, payload }.
 * Parent wajib memverifikasi `event.source === iframe.contentWindow` dan
 * origin "null"; pesan tak dikenal diabaikan.
 */

export const CANVAS_SOURCE = 'myflow-canvas'

export const CANVAS_MESSAGE_TYPES = ['ready', 'inspect', 'console', 'error', 'navigate', 'resize', 'runtime-error'] as const
export type CanvasMessageType = (typeof CANVAS_MESSAGE_TYPES)[number]

export interface CanvasMessage {
  source: typeof CANVAS_SOURCE
  type: CanvasMessageType
  payload?: unknown
}

export interface InspectPayload {
  id: string
  tag: string
  classes: string
  tailwind: string
  tokens: string
  x: number
  y: number
}

/** Data lengkap yang ditampilkan InspectorPopup. */
export interface InspectorData {
  id: string
  tag: string
  cssClass: string
  tailwindClass: string
  designToken: string
  dimensions: string
  states: string[]
  events: string[]
  accessibility: string
  description: string
  x: number
  y: number
}

export function isCanvasMessage(data: unknown): data is CanvasMessage {
  if (!data || typeof data !== 'object') return false
  const msg = data as Record<string, unknown>
  return (
    msg.source === CANVAS_SOURCE &&
    typeof msg.type === 'string' &&
    (CANVAS_MESSAGE_TYPES as readonly string[]).includes(msg.type)
  )
}

/**
 * Memvalidasi pesan message event: sumber harus jendela iframe yang diharapkan
 * dan origin harus "null" (srcdoc sandbox).
 */
export function parseCanvasMessage(
  event: { source: unknown; origin?: string; data: unknown },
  frameWindow: Window | null | undefined,
): CanvasMessage | null {
  if (!frameWindow || event.source !== frameWindow) return null
  if (event.origin !== 'null') return null
  if (!isCanvasMessage(event.data)) return null
  return event.data
}

function asString(value: unknown, max: number): string {
  return typeof value === 'string' ? value.slice(0, max) : ''
}

function asCoord(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : 0
}

export function sanitizeInspectPayload(payload: unknown): InspectPayload | null {
  if (!payload || typeof payload !== 'object') return null
  const p = payload as Record<string, unknown>
  const id = asString(p.id, 128).trim()
  if (!id) return null
  return {
    id,
    tag: asString(p.tag, 40).toLowerCase(),
    classes: asString(p.classes, 300),
    tailwind: asString(p.tailwind, 300),
    tokens: asString(p.tokens, 300),
    x: asCoord(p.x),
    y: asCoord(p.y),
  }
}

/** Payload pesan `navigate` dari kanvas PREVIEW (target internal halaman). */
export interface NavigatePayload {
  target: string
}

const MAX_NAVIGATE_TARGET = 300

/**
 * Memvalidasi payload `navigate`: hanya target string internal yang aman.
 * Skema berbahaya (javascript:/data:/vbscript:) dan karakter kontrol dibuang;
 * shell tetap mencocokkan target hanya ke halaman proyek.
 */
export function sanitizeNavigatePayload(payload: unknown): NavigatePayload | null {
  if (!payload || typeof payload !== 'object') return null
  const raw = (payload as Record<string, unknown>).target
  if (typeof raw !== 'string') return null
  const target = raw
    // eslint-disable-next-line no-control-regex
    .replace(/[\u0000-\u001f\u007f]/g, '')
    .trim()
    .slice(0, MAX_NAVIGATE_TARGET)
  if (!target) return null
  if (/^(javascript|data|vbscript):/i.test(target)) return null
  return { target }
}

/** Payload error/console dari runtime DEBUG di dalam iframe (sesi 10). */
export interface RuntimeErrorPayload {
  message: string
  stack: string
  level: 'error' | 'warning' | 'info'
  nodeKey: string | null
  timestamp: string
}

/**
 * Memvalidasi & membersihkan payload `runtime-error`/`console` dari runtime
 * DEBUG. `node_key` kosong/bukan string menjadi `null` (tidak ditebak).
 */
export function sanitizeRuntimeErrorPayload(payload: unknown): RuntimeErrorPayload | null {
  if (!payload || typeof payload !== 'object') return null
  const p = payload as Record<string, unknown>
  const message = asString(p.message, 2000).trim()
  if (!message) return null
  const rawLevel = asString(p.level, 16).toLowerCase()
  const level: RuntimeErrorPayload['level'] =
    rawLevel === 'warning' || rawLevel === 'warn' ? 'warning' : rawLevel === 'info' ? 'info' : 'error'
  const rawNode = p.node_key
  const nodeKey = typeof rawNode === 'string' && rawNode.trim() !== '' ? rawNode.trim().slice(0, 128) : null
  return {
    message,
    stack: asString(p.stack, 10000),
    level,
    nodeKey,
    timestamp: asString(p.timestamp, 64),
  }
}
