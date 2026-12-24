<script setup lang="ts">
import { t } from '../../i18n'
import type { CanvasBreakpoint, CanvasMode } from './types'

const props = defineProps<{
  mode: CanvasMode
  breakpoint: CanvasBreakpoint
  pageVersion: number
  saving: boolean
  disabled: boolean
  historyOpen: boolean
}>()

const emit = defineEmits<{
  (e: 'update:mode', value: CanvasMode): void
  (e: 'update:breakpoint', value: CanvasBreakpoint): void
  (e: 'save'): void
  (e: 'history'): void
}>()

const MODES: Array<{ value: CanvasMode; labelKey: string }> = [
  { value: 'preview', labelKey: 'uiux.mode.preview' },
  { value: 'inspect', labelKey: 'uiux.mode.inspect' },
]

const BREAKPOINTS: Array<{ value: CanvasBreakpoint; labelKey: string; width: number }> = [
  { value: 'desktop', labelKey: 'uiux.breakpoint.desktop', width: 1280 },
  { value: 'tablet', labelKey: 'uiux.breakpoint.tablet', width: 768 },
  { value: 'mobile', labelKey: 'uiux.breakpoint.mobile', width: 390 },
]

function setMode(value: CanvasMode) {
  if (props.mode !== value) emit('update:mode', value)
}

function setBreakpoint(value: CanvasBreakpoint) {
  if (props.breakpoint !== value) emit('update:breakpoint', value)
}
</script>

<template>
  <div
    data-canvas-toolbar
    class="flex flex-wrap items-center justify-between gap-2 border-b border-mf-border px-3 py-2"
  >
    <div class="flex flex-wrap items-center gap-2">
      <div
        role="group"
        :aria-label="t('uiux.mode.label')"
        class="inline-flex overflow-hidden rounded-md border border-mf-border"
      >
        <button
          v-for="m in MODES"
          :key="m.value"
          type="button"
          :data-mode="m.value"
          :aria-pressed="mode === m.value ? 'true' : 'false'"
          class="px-2.5 py-1 text-[11px] font-semibold tracking-wide transition-colors"
          :class="
            mode === m.value
              ? m.value === 'inspect'
                ? 'bg-mf-inspect text-mf-app'
                : 'bg-mf-primary text-white'
              : 'bg-mf-app text-mf-muted hover:text-mf-text'
          "
          @click="setMode(m.value)"
        >
          {{ t(m.labelKey) }}
        </button>
      </div>

      <!-- Penanda mode DEBUG: belum interaktif sampai sesi 10 (bukan tombol palsu). -->
      <span
        data-debug-placeholder
        aria-disabled="true"
        :title="t('uiux.mode.debugHint')"
        class="cursor-not-allowed rounded-md border border-dashed border-mf-border px-2 py-1 text-[10px] font-medium text-mf-muted"
      >
        {{ t('uiux.mode.debugChip') }}
      </span>

      <div
        role="group"
        :aria-label="t('uiux.breakpoint.label')"
        class="inline-flex overflow-hidden rounded-md border border-mf-border"
      >
        <button
          v-for="bp in BREAKPOINTS"
          :key="bp.value"
          type="button"
          :data-breakpoint="bp.value"
          :aria-pressed="breakpoint === bp.value ? 'true' : 'false'"
          :title="`${t(bp.labelKey)} · ${bp.width}px`"
          class="px-2.5 py-1 text-[11px] font-medium transition-colors"
          :class="
            breakpoint === bp.value
              ? 'bg-mf-primary/20 text-mf-text'
              : 'bg-mf-app text-mf-muted hover:text-mf-text'
          "
          @click="setBreakpoint(bp.value)"
        >
          {{ t(bp.labelKey) }}
        </button>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <span
        data-page-version
        class="rounded-full border border-mf-border bg-mf-app px-2 py-0.5 text-[11px] font-medium text-mf-muted"
      >
        {{ t('uiux.toolbar.version', { version: pageVersion }) }}
      </span>
      <button
        type="button"
        data-action="save-version"
        :disabled="saving || disabled"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-2.5 py-1.5 text-[12px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
        @click="emit('save')"
      >
        <i class="bx bx-save" aria-hidden="true"></i>
        {{ saving ? t('uiux.toolbar.saving') : t('uiux.toolbar.save') }}
      </button>
      <button
        type="button"
        data-action="toggle-history"
        :aria-pressed="historyOpen ? 'true' : 'false'"
        class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-2.5 py-1.5 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="emit('history')"
      >
        <i class="bx bx-history" aria-hidden="true"></i>
        {{ t('uiux.toolbar.history') }}
      </button>
    </div>
  </div>
</template>
