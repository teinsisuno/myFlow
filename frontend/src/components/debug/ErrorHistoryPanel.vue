<script setup lang="ts">
import { ref, watch } from 'vue'
import type { debugx } from '../../../wailsjs/go/models'
import { t } from '../../i18n'
import CanvasDebugPanel from './CanvasDebugPanel.vue'

const props = defineProps<{
  projectId: string
  errors: debugx.DebugLog[]
  loading: boolean
  error: string | null
  actionError?: string | null
  statusFilter: string
  severityFilter: string
  busyId?: string | null
}>()

const emit = defineEmits<{
  (e: 'update:status-filter', value: string): void
  (e: 'update:severity-filter', value: string): void
  (e: 'resolve', id: string, status: 'resolved' | 'ignored' | 'open'): void
  (e: 'retry'): void
}>()

const selectedId = ref<string | null>(null)

watch(
  () => props.errors,
  (list) => {
    if (selectedId.value && !list.some((e) => e.id === selectedId.value)) {
      selectedId.value = null
    }
  },
)

function onStatus(event: Event) {
  emit('update:status-filter', (event.target as HTMLSelectElement).value)
}

function onSeverity(event: Event) {
  emit('update:severity-filter', (event.target as HTMLSelectElement).value)
}

function onResolve(id: string, status: 'resolved' | 'ignored' | 'open') {
  emit('resolve', id, status)
}
</script>

<template>
  <div data-error-history class="flex min-w-0 flex-col gap-2.5">
    <div class="flex flex-wrap items-end gap-2">
      <div class="flex flex-col gap-1">
        <label for="debug-filter-status" class="text-[10px] font-medium text-mf-muted">
          {{ t('debug.history.statusFilter') }}
        </label>
        <select
          id="debug-filter-status"
          :value="statusFilter"
          class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[12px] text-mf-text"
          @change="onStatus"
        >
          <option value="">{{ t('debug.history.all') }}</option>
          <option value="open">{{ t('debug.status.open') }}</option>
          <option value="resolved">{{ t('debug.status.resolved') }}</option>
          <option value="ignored">{{ t('debug.status.ignored') }}</option>
        </select>
      </div>
      <div class="flex flex-col gap-1">
        <label for="debug-filter-severity" class="text-[10px] font-medium text-mf-muted">
          {{ t('debug.history.severityFilter') }}
        </label>
        <select
          id="debug-filter-severity"
          :value="severityFilter"
          class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[12px] text-mf-text"
          @change="onSeverity"
        >
          <option value="">{{ t('debug.history.all') }}</option>
          <option value="error">{{ t('debug.severity.error') }}</option>
          <option value="warning">{{ t('debug.severity.warning') }}</option>
          <option value="info">{{ t('debug.severity.info') }}</option>
        </select>
      </div>
    </div>

    <CanvasDebugPanel
      :project-id="projectId"
      :errors="errors"
      :selected-id="selectedId"
      :empty-text="t('debug.emptyHistory')"
      :loading="loading"
      :error-message="error"
      :action-error="actionError"
      :busy-id="busyId"
      @select="selectedId = $event"
      @resolve="onResolve"
      @retry="emit('retry')"
    />
  </div>
</template>
