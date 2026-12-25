<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  parseCanvasMessage,
  sanitizeInspectPayload,
  sanitizeNavigatePayload,
  sanitizeRuntimeErrorPayload,
  type InspectPayload,
  type NavigatePayload,
  type RuntimeErrorPayload,
} from '../../lib/canvasBridge'
import { postCanvasHighlight } from '../../lib/canvasRuntime'

const props = defineProps<{
  srcdoc: string
  title: string
  /** node_key yang disorot pada mode DEBUG (opsional; diabaikan oleh bridge non-DEBUG). */
  highlightKeys?: string[]
}>()

const emit = defineEmits<{
  (e: 'ready', payload: unknown): void
  (e: 'inspect', payload: InspectPayload): void
  (e: 'navigate', payload: NavigatePayload): void
  (e: 'runtime-error', payload: RuntimeErrorPayload): void
  (e: 'console', payload: unknown): void
  (e: 'error', payload: unknown): void
}>()

const frame = ref<HTMLIFrameElement | null>(null)

function isDebugConsolePayload(payload: unknown): boolean {
  if (!payload || typeof payload !== 'object') return false
  const p = payload as Record<string, unknown>
  return 'node_key' in p || 'timestamp' in p
}

function sendHighlight() {
  if (props.highlightKeys === undefined) return
  postCanvasHighlight(frame.value?.contentWindow, props.highlightKeys)
}

watch(
  () => props.highlightKeys,
  () => sendHighlight(),
  { deep: true },
)

function onMessage(event: MessageEvent) {
  // Verifikasi event.source === iframe.contentWindow dan origin "null" (srcdoc).
  const msg = parseCanvasMessage(event, frame.value?.contentWindow)
  if (!msg) return
  switch (msg.type) {
    case 'ready':
      emit('ready', msg.payload)
      // Frame (baru) memuat runtime → kirim ulang highlight aktif.
      sendHighlight()
      break
    case 'inspect': {
      const payload = sanitizeInspectPayload(msg.payload)
      if (payload) emit('inspect', payload)
      break
    }
    case 'runtime-error': {
      const payload = sanitizeRuntimeErrorPayload(msg.payload)
      if (payload) emit('runtime-error', payload)
      break
    }
    case 'console': {
      emit('console', msg.payload)
      // Runtime DEBUG mengirim console dengan node_key/timestamp → perlakukan
      // juga sebagai kejadian runtime-error agar overlay DEBUG menangkapnya.
      if (isDebugConsolePayload(msg.payload)) {
        const payload = sanitizeRuntimeErrorPayload(msg.payload)
        if (payload) emit('runtime-error', payload)
      }
      break
    }
    case 'error':
      emit('error', msg.payload)
      break
    case 'navigate': {
      const payload = sanitizeNavigatePayload(msg.payload)
      if (payload) emit('navigate', payload)
      break
    }
    default:
      // resize belum dipakai.
      break
  }
}

onMounted(() => window.addEventListener('message', onMessage))
onBeforeUnmount(() => window.removeEventListener('message', onMessage))
</script>

<template>
  <iframe
    ref="frame"
    data-sandbox-frame
    class="h-full w-full border-0"
    sandbox="allow-scripts"
    :srcdoc="srcdoc"
    :title="title"
  ></iframe>
</template>
