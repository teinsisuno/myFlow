<script setup lang="ts">
import type { convert } from '../../../wailsjs/go/models'

defineProps<{
  pointers: convert.Pointer[]
}>()
</script>

<template>
  <ul class="mt-2 flex flex-col gap-1.5">
    <li
      v-for="p in pointers"
      :key="p.id"
      class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 text-[12px] text-mf-muted"
    >
      <code class="font-mono text-mf-text">
        {{ p.relPath }}<span v-if="p.lineStart">:{{ p.lineStart }}</span>
      </code>
      <span v-if="p.symbol" class="font-mono">{{ p.symbol }}</span>
      <span v-if="p.note">{{ p.note }}</span>
    </li>
  </ul>
</template>
