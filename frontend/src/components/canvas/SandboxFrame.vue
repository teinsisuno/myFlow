<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { parseCanvasMessage, sanitizeInspectPayload, type InspectPayload } from '../../lib/canvasBridge'

defineProps<{
  srcdoc: string
  title: string
}>()

const emit = defineEmits<{
  (e: 'ready', payload: unknown): void
  (e: 'inspect', payload: InspectPayload): void
  (e: 'console', payload: unknown): void
  (e: 'error', payload: unknown): void
}>()

const frame = ref<HTMLIFrameElement | null>(null)

function onMessage(event: MessageEvent) {
  // Verifikasi event.source === iframe.contentWindow dan origin "null" (srcdoc).
  const msg = parseCanvasMessage(event, frame.value?.contentWindow)
  if (!msg) return
  switch (msg.type) {
    case 'ready':
      emit('ready', msg.payload)
      break
    case 'inspect': {
      const payload = sanitizeInspectPayload(msg.payload)
      if (payload) emit('inspect', payload)
      break
    }
    case 'console':
      emit('console', msg.payload)
      break
    case 'error':
      emit('error', msg.payload)
      break
    default:
      // navigate/resize belum dipakai di Design System sesi_08.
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
