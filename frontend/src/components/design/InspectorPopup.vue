<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import type { InspectorData } from '../../lib/canvasBridge'
import { t } from '../../i18n'

const props = defineProps<{
  data: InspectorData
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const POPUP_WIDTH = 300
// Fallback ketika tinggi nyata belum dapat diukur (mis. lingkungan tanpa layout).
const POPUP_FALLBACK_HEIGHT = 320
const MAX_HEIGHT_RATIO = 0.7
const MARGIN = 12
const OFFSET = 12

const popupEl = ref<HTMLElement | null>(null)
const measuredHeight = ref(0)
let resizeObserver: ResizeObserver | null = null

function measure() {
  const el = popupEl.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const height = rect.height > 0 ? rect.height : el.offsetHeight
  if (height > 0) measuredHeight.value = height
}

onMounted(async () => {
  await nextTick()
  measure()
  if (typeof ResizeObserver !== 'undefined' && popupEl.value) {
    resizeObserver = new ResizeObserver(() => measure())
    resizeObserver.observe(popupEl.value)
  }
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
})

const style = computed(() => {
  const vw = typeof window !== 'undefined' ? window.innerWidth : 1024
  const vh = typeof window !== 'undefined' ? window.innerHeight : 768
  // Popup dibatasi max-h-[70vh]; clamp memakai tinggi terukur agar tidak
  // menjorok keluar viewport bawah.
  const maxHeight = vh * MAX_HEIGHT_RATIO
  const rawHeight = measuredHeight.value > 0 ? measuredHeight.value : POPUP_FALLBACK_HEIGHT
  const effectiveHeight = Math.min(rawHeight, maxHeight)
  const maxLeft = Math.max(MARGIN, vw - POPUP_WIDTH - MARGIN)
  const maxTop = Math.max(MARGIN, vh - effectiveHeight - MARGIN)
  const left = Math.min(Math.max(props.data.x + OFFSET, MARGIN), maxLeft)
  const top = Math.min(Math.max(props.data.y + OFFSET, MARGIN), maxTop)
  return { left: `${left}px`, top: `${top}px`, width: `${POPUP_WIDTH}px` }
})

function empty(): string {
  return t('design.inspector.empty')
}

function text(value: string): string {
  return value.trim() === '' ? empty() : value
}

function list(values: string[]): string {
  return values.length === 0 ? empty() : values.join(', ')
}
</script>

<template>
  <div
    ref="popupEl"
    data-inspector
    role="dialog"
    :aria-label="t('design.inspector.title')"
    class="fixed z-50 flex max-h-[70vh] w-[300px] flex-col overflow-hidden rounded-lg border border-mf-inspect/60 bg-mf-surface shadow-2xl"
    :style="style"
  >
    <header class="flex shrink-0 items-center justify-between gap-2 border-b border-mf-border px-3 py-2">
      <h3 class="flex items-center gap-1.5 text-[13px] font-semibold text-mf-text">
        <i class="bx bx-inspect text-mf-inspect" aria-hidden="true"></i>
        {{ t('design.inspector.title') }}
      </h3>
      <button
        type="button"
        data-action="close-inspector"
        class="inline-flex h-7 w-7 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :aria-label="t('design.inspector.close')"
        :title="t('design.inspector.close')"
        @click="emit('close')"
      >
        <i class="bx bx-x text-lg" aria-hidden="true"></i>
      </button>
    </header>

    <dl class="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto p-3">
      <div data-inspector-field="componentId" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.componentId') }}
        </dt>
        <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(data.id) }}</dd>
      </div>
      <div data-inspector-field="tag" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.tag') }}
        </dt>
        <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(data.tag) }}</dd>
      </div>
      <div data-inspector-field="cssClass" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.cssClass') }}
        </dt>
        <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(data.cssClass) }}</dd>
      </div>
      <div data-inspector-field="tailwind" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.tailwind') }}
        </dt>
        <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(data.tailwindClass) }}</dd>
      </div>
      <div data-inspector-field="designToken" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.designToken') }}
        </dt>
        <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(data.designToken) }}</dd>
      </div>
      <div data-inspector-field="dimensions" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.dimensions') }}
        </dt>
        <dd class="break-words text-[12px] text-mf-text">{{ text(data.dimensions) }}</dd>
      </div>
      <div data-inspector-field="states" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.states') }}
        </dt>
        <dd class="break-words text-[12px] text-mf-text">{{ list(data.states) }}</dd>
      </div>
      <div data-inspector-field="events" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.events') }}
        </dt>
        <dd class="break-words text-[12px] text-mf-text">{{ list(data.events) }}</dd>
      </div>
      <div data-inspector-field="accessibility" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.accessibility') }}
        </dt>
        <dd class="break-words text-[12px] text-mf-text">{{ text(data.accessibility) }}</dd>
      </div>
      <div data-inspector-field="description" class="flex flex-col gap-0.5">
        <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
          {{ t('design.inspector.description') }}
        </dt>
        <dd class="break-words text-[12px] text-mf-text">{{ text(data.description) }}</dd>
      </div>
    </dl>
  </div>
</template>
