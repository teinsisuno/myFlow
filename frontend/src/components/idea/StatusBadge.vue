<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../../i18n'

const props = defineProps<{
  status: string
  source?: string
  priority?: string
}>()

const statusClass = computed(() => {
  switch (props.status) {
    case 'approved':
    case 'complete':
      return 'border-mf-success/40 bg-mf-success/15 text-mf-success'
    case 'rejected':
      return 'border-mf-danger/40 bg-mf-danger/15 text-mf-danger'
    case 'superseded':
      return 'border-mf-border bg-mf-app text-mf-muted'
    default:
      return 'border-mf-inspect/40 bg-mf-inspect/15 text-mf-inspect'
  }
})

const priorityClass = computed(() => {
  switch (props.priority) {
    case 'critical':
      return 'border-mf-danger/40 bg-mf-danger/10 text-mf-danger'
    case 'high':
      return 'border-mf-inspect/40 bg-mf-inspect/10 text-mf-inspect'
    default:
      return 'border-mf-border bg-mf-app text-mf-muted'
  }
})
</script>

<template>
  <span class="inline-flex flex-wrap items-center gap-1.5">
    <span
      data-badge="status"
      class="inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium"
      :class="statusClass"
    >
      {{ t('idea.status.' + status) }}
    </span>
    <span
      v-if="source"
      data-badge="source"
      class="inline-flex items-center rounded-full border border-mf-border bg-mf-app px-2 py-0.5 text-[11px] font-medium text-mf-muted"
    >
      {{ t('idea.source.' + source) }}
    </span>
    <span
      v-if="priority"
      data-badge="priority"
      class="inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium"
      :class="priorityClass"
    >
      {{ t('idea.priority.' + priority) }}
    </span>
  </span>
</template>
