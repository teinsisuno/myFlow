/** Tipe bersama kanvas UI/UX (sesi 09). */
export type CanvasMode = 'preview' | 'inspect' | 'debug'
export type CanvasBreakpoint = 'desktop' | 'tablet' | 'mobile'

/** Lebar frame kanvas per breakpoint (px). */
export const BREAKPOINT_WIDTHS: Record<CanvasBreakpoint, number> = {
  desktop: 1280,
  tablet: 768,
  mobile: 390,
}
