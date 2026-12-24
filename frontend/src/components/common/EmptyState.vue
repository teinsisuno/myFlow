<script setup lang="ts">
defineProps<{
  icon: string
  title: string
  description: string
}>()
</script>

<template>
  <div
    class="flex flex-col items-center justify-center rounded-lg border border-dashed border-mf-border bg-mf-app/40 px-5 py-8 text-center"
  >
    <span class="mb-2 flex h-10 w-10 items-center justify-center rounded-full bg-mf-app text-mf-muted">
      <i class="bx text-xl" :class="icon" aria-hidden="true"></i>
    </span>
    <p class="text-[15px] font-semibold text-mf-text">{{ title }}</p>
    <p class="mt-1 max-w-sm text-[13px] text-mf-muted">{{ description }}</p>
    <slot />
  </div>
</template>
