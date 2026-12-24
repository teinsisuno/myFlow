<script setup lang="ts">
defineProps<{
  title: string
  description: string
}>()
</script>

<template>
  <header class="mb-6">
    <h2 class="text-xl font-semibold text-mf-text">{{ title }}</h2>
    <p class="mt-1 max-w-2xl text-[13px] text-mf-muted">{{ description }}</p>
  </header>
</template>
