<script setup lang="ts">
import { computed } from 'vue'
import type { debugx } from '../../../wailsjs/go/models'
import { t } from '../../i18n'

const props = defineProps<{
  errors: debugx.DebugLog[]
  selectedId: string | null
  emptyText: string
  loading?: boolean
  errorMessage?: string | null
  actionError?: string | null
  busyId?: string | null
}>()

const emit = defineEmits<{
  (e: 'select', id: string): void
  (e: 'resolve', id: string, status: 'resolved' | 'ignored' | 'open'): void
  (e: 'retry'): void
}>()

const selectedError = computed(
  () => props.errors.find((e) => e.id === props.selectedId) ?? null,
)

function severityClass(severity: string): string {
  if (severity === 'warning') return 'border-mf-inspect/60 bg-mf-inspect/10 text-mf-inspect'
  if (severity === 'info') return 'border-mf-primary/50 bg-mf-primary/10 text-mf-primary'
  return 'border-mf-danger/50 bg-mf-danger/10 text-mf-danger'
}

function statusClass(status: string): string {
  if (status === 'resolved') return 'border-mf-success/50 bg-mf-success/10 text-mf-success'
  if (status === 'ignored') return 'border-mf-border bg-mf-app text-mf-muted'
  return 'border-mf-danger/50 bg-mf-danger/10 text-mf-danger'
}

function severityLabel(severity: string): string {
  if (severity === 'warning') return t('debug.severity.warning')
  if (severity === 'info') return t('debug.severity.info')
  return t('debug.severity.error')
}

function statusLabel(status: string): string {
  if (status === 'resolved') return t('debug.status.resolved')
  if (status === 'ignored') return t('debug.status.ignored')
  return t('debug.status.open')
}

function text(value: string | null | undefined): string {
  const v = (value ?? '').trim()
  return v === '' ? '—' : v
}
</script>

<template>
  <div data-canvas-debug-panel class="flex min-w-0 flex-col gap-2">
    <div
      v-if="errorMessage"
      role="alert"
      data-debug-panel-error
      class="flex flex-wrap items-center justify-between gap-2 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
    >
      <span class="break-words">{{ errorMessage }}</span>
      <button
        type="button"
        data-action="retry-debug"
        class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-app"
        @click="emit('retry')"
      >
        {{ t('debug.actions.retry') }}
      </button>
    </div>
    <p
      v-if="actionError"
      role="alert"
      data-debug-action-error
      class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
    >
      {{ actionError }}
    </p>

    <p
      v-if="loading && errors.length === 0"
      role="status"
      data-debug-loading
      class="flex items-center gap-2 text-[12px] text-mf-muted"
    >
      <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
      {{ t('debug.loading') }}
    </p>
    <p
      v-else-if="errors.length === 0"
      data-debug-empty
      class="rounded-md border border-dashed border-mf-border px-3 py-3 text-center text-[12px] text-mf-muted"
    >
      {{ emptyText }}
    </p>

    <template v-else>
      <ul data-debug-list class="flex max-h-64 flex-col gap-1.5 overflow-y-auto">
        <li
          v-for="err in errors"
          :key="err.id"
          :data-debug-error-id="err.id"
          :data-debug-error-status="err.resolutionStatus"
          :data-debug-severity="err.severity"
          class="rounded-md border p-2 transition-colors"
          :class="
            err.id === selectedId ? 'border-mf-danger/60 bg-mf-danger/5' : 'border-mf-border bg-mf-app'
          "
        >
          <div class="flex items-start gap-2">
            <button
              type="button"
              data-action="select-error"
              :aria-label="t('debug.actions.select', { message: err.message.slice(0, 80) })"
              :aria-pressed="err.id === selectedId ? 'true' : 'false'"
              class="flex min-w-0 flex-1 flex-col gap-1 text-left"
              @click="emit('select', err.id)"
            >
              <span class="flex flex-wrap items-center gap-1.5">
                <span
                  class="rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
                  :class="severityClass(err.severity)"
                >
                  {{ severityLabel(err.severity) }}
                </span>
                <span
                  data-debug-status
                  class="rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
                  :class="statusClass(err.resolutionStatus)"
                >
                  {{ statusLabel(err.resolutionStatus) }}
                </span>
                <span
                  data-debug-occurrence
                  class="rounded-full border border-mf-border bg-mf-surface px-1.5 py-0.5 font-mono text-[10px] text-mf-muted"
                >
                  {{ t('debug.fields.occurrenceCount', { count: err.occurrences }) }}
                </span>
              </span>
              <span class="break-words text-[12px] font-medium text-mf-text">{{ err.message }}</span>
              <span class="flex flex-wrap items-center gap-1.5 text-[11px] text-mf-muted">
                <span>{{ t('debug.fields.node') }}:</span>
                <code data-debug-node class="font-mono text-[11px] text-mf-text">{{ text(err.nodeKey) }}</code>
              </span>
            </button>
          </div>
          <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
            <template v-if="err.resolutionStatus === 'open'">
              <button
                type="button"
                data-action="resolve-error"
                :disabled="busyId === err.id"
                class="rounded-md border border-mf-success/50 px-2 py-0.5 text-[11px] font-medium text-mf-success transition-colors hover:bg-mf-success/10 disabled:opacity-60"
                @click="emit('resolve', err.id, 'resolved')"
              >
                {{ busyId === err.id ? t('debug.actions.resolving') : t('debug.actions.resolve') }}
              </button>
              <button
                type="button"
                data-action="ignore-error"
                :disabled="busyId === err.id"
                class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-muted transition-colors hover:bg-mf-surface disabled:opacity-60"
                @click="emit('resolve', err.id, 'ignored')"
              >
                {{ t('debug.actions.ignore') }}
              </button>
            </template>
            <button
              v-else
              type="button"
              data-action="reopen-error"
              :disabled="busyId === err.id"
              class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-surface disabled:opacity-60"
              @click="emit('resolve', err.id, 'open')"
            >
              {{ busyId === err.id ? t('debug.actions.resolving') : t('debug.actions.reopen') }}
            </button>
          </div>
        </li>
      </ul>

      <div
        v-if="selectedError"
        data-debug-detail
        class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app p-2.5"
      >
        <p class="break-words text-[13px] font-semibold text-mf-text">{{ selectedError.message }}</p>
        <dl class="grid grid-cols-1 gap-1 text-[11px] sm:grid-cols-2">
          <div class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.node') }}:</dt>
            <dd data-debug-detail-field="nodeKey" class="break-all font-mono text-mf-text">
              {{ text(selectedError.nodeKey) }}
            </dd>
          </div>
          <div class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.severity') }}:</dt>
            <dd data-debug-detail-field="severity" class="text-mf-text">{{ severityLabel(selectedError.severity) }}</dd>
          </div>
          <div class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.source') }}:</dt>
            <dd data-debug-detail-field="source" class="font-mono text-mf-text">{{ selectedError.source }}</dd>
          </div>
          <div class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.status') }}:</dt>
            <dd data-debug-detail-field="status" class="text-mf-text">{{ statusLabel(selectedError.resolutionStatus) }}</dd>
          </div>
          <div class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.occurrences') }}:</dt>
            <dd data-debug-detail-field="occurrences" class="font-mono text-mf-text">{{ selectedError.occurrences }}</dd>
          </div>
          <div class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.pageId') }}:</dt>
            <dd data-debug-detail-field="pageId" class="break-all font-mono text-mf-text">
              {{ text(selectedError.pageId) }}
            </dd>
          </div>
          <div class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.createdAt') }}:</dt>
            <dd data-debug-detail-field="createdAt" class="break-all font-mono text-mf-text">
              {{ text(selectedError.createdAt) }}
            </dd>
          </div>
          <div class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.updatedAt') }}:</dt>
            <dd data-debug-detail-field="updatedAt" class="break-all font-mono text-mf-text">
              {{ text(selectedError.updatedAt) }}
            </dd>
          </div>
          <div v-if="selectedError.resolvedAt" class="flex gap-1.5">
            <dt class="shrink-0 text-mf-muted">{{ t('debug.fields.resolvedAt') }}:</dt>
            <dd data-debug-detail-field="resolvedAt" class="break-all font-mono text-mf-text">
              {{ selectedError.resolvedAt }}
            </dd>
          </div>
        </dl>

        <div class="flex flex-col gap-0.5">
          <span class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
            {{ t('debug.fields.stack') }}
          </span>
          <pre
            data-debug-stack
            class="max-h-40 overflow-auto whitespace-pre-wrap break-all rounded bg-mf-surface p-2 font-mono text-[11px] text-mf-text"
          >{{ text(selectedError.stackTrace) }}</pre>
        </div>
        <div class="flex flex-col gap-0.5">
          <span class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
            {{ t('debug.fields.meta') }}
          </span>
          <pre
            data-debug-meta
            class="max-h-28 overflow-auto whitespace-pre-wrap break-all rounded bg-mf-surface p-2 font-mono text-[11px] text-mf-muted"
          >{{ selectedError.metaJson || '{}' }}</pre>
        </div>

        <p
          data-fix-placeholder
          class="flex items-center gap-1.5 rounded-md border border-dashed border-mf-border px-2.5 py-1.5 text-[11px] text-mf-muted"
        >
          <i class="bx bx-bulb" aria-hidden="true"></i>
          {{ t('debug.fixPlaceholder') }}
        </p>
      </div>
    </template>
  </div>
</template>
