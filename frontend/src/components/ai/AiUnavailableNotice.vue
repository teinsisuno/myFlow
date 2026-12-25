<script setup lang="ts">
import { computed } from 'vue'
import type { features } from '../../../wailsjs/go/models'
import { t } from '../../i18n'

const props = defineProps<{
  status: features.Status | null
  compact?: boolean
}>()

const messageKey = computed(() => {
  switch (props.status?.reason) {
    case 'no_model':
      return 'ai.unavailable.noModel'
    case 'no_default_model':
      return 'ai.unavailable.noDefaultModel'
    default:
      return 'ai.unavailable.noProvider'
  }
})
</script>

<template>
  <div
    v-if="status && !status.configured"
    data-ai-unavailable
    role="status"
    class="flex flex-wrap items-start gap-2 rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-3 py-2 text-[12px] text-mf-text"
  >
    <i class="bx bx-info-circle mt-0.5 shrink-0 text-mf-inspect" aria-hidden="true"></i>
    <div class="min-w-0 flex-1">
      <p class="font-medium">{{ t(messageKey) }}</p>
      <p v-if="!compact" class="mt-0.5 text-[11px] text-mf-muted">{{ t('ai.unavailable.hint') }}</p>
    </div>
    <RouterLink
      to="/settings?tab=ai"
      data-ai-settings-link
      class="shrink-0 rounded-md border border-mf-border bg-mf-surface px-2 py-0.5 text-[11px] font-medium text-mf-primary underline-offset-2 hover:underline"
    >
      {{ t('ai.unavailable.openSettings') }}
    </RouterLink>
  </div>
</template>
