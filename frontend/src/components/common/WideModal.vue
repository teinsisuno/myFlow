<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { t } from '../../i18n'

defineProps<{
  title: string
}>()

const emit = defineEmits<{ (e: 'close'): void }>()

const closeButton = ref<HTMLButtonElement | null>(null)

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') emit('close')
}

onMounted(async () => {
  document.addEventListener('keydown', onKeydown)
  await nextTick()
  closeButton.value?.focus()
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div class="fixed inset-0 z-40 bg-black/50" aria-hidden="true" @click="emit('close')"></div>
  <div
    role="dialog"
    aria-modal="true"
    :aria-label="title"
    class="fixed left-1/2 top-1/2 z-50 flex max-h-[88vh] w-[min(920px,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col rounded-lg border border-mf-border bg-mf-surface shadow-2xl"
  >
    <header class="flex shrink-0 items-center justify-between gap-3 border-b border-mf-border px-4 py-3">
      <h2 class="min-w-0 truncate text-[15px] font-semibold text-mf-text">{{ title }}</h2>
      <button
        ref="closeButton"
        type="button"
        class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :aria-label="t('common.close')"
        :title="t('common.close')"
        @click="emit('close')"
      >
        <i class="bx bx-x text-xl" aria-hidden="true"></i>
      </button>
    </header>
    <div class="min-h-0 flex-1 overflow-y-auto p-4">
      <slot />
    </div>
    <footer
      v-if="$slots.footer"
      class="flex shrink-0 items-center justify-end gap-2 border-t border-mf-border px-4 py-3"
    >
      <slot name="footer" />
    </footer>
  </div>
</template>
