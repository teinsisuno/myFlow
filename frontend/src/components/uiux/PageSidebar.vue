<script setup lang="ts">
import type { uiux } from '../../../wailsjs/go/models'
import { t } from '../../i18n'

defineProps<{
  pages: uiux.Page[]
  activePageId: string | null
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'select', pageId: string): void
  (e: 'create'): void
  (e: 'edit', page: uiux.Page): void
  (e: 'delete', page: uiux.Page): void
  (e: 'retry'): void
}>()
</script>

<template>
  <aside data-page-sidebar class="flex min-w-0 flex-col gap-3 rounded-lg border border-mf-border bg-mf-surface p-3">
    <header class="flex items-center justify-between gap-2">
      <h3 class="text-[13px] font-semibold text-mf-text">{{ t('uiux.pages.title') }}</h3>
      <button
        type="button"
        data-action="new-page"
        class="inline-flex shrink-0 items-center gap-1 rounded-md bg-mf-primary px-2 py-1 text-[12px] font-medium text-white transition-opacity hover:opacity-90"
        @click="emit('create')"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('uiux.pages.new') }}
      </button>
    </header>

    <p v-if="loading" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
      {{ t('uiux.pages.loading') }}
    </p>
    <div v-else-if="error" class="flex flex-col gap-2">
      <p role="alert" class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-2 text-[12px] text-mf-danger">
        {{ error }}
      </p>
      <button
        type="button"
        data-action="retry-pages"
        class="self-start rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text transition-colors hover:bg-mf-app"
        @click="emit('retry')"
      >
        {{ t('common.retry') }}
      </button>
    </div>
    <p v-else-if="pages.length === 0" class="text-[12px] text-mf-muted">{{ t('uiux.pages.empty') }}</p>
    <ul v-else class="flex min-h-0 flex-col gap-1.5 overflow-y-auto">
      <li
        v-for="p in pages"
        :key="p.id"
        :data-page-id="p.id"
        class="rounded-md border p-2 transition-colors"
        :class="p.id === activePageId ? 'border-mf-primary bg-mf-primary/10' : 'border-mf-border bg-mf-app'"
      >
        <button
          type="button"
          data-action="select-page"
          :aria-label="t('uiux.pages.selectAria', { name: p.name })"
          :aria-current="p.id === activePageId ? 'true' : undefined"
          class="flex w-full min-w-0 flex-col items-start gap-0.5 text-left"
          @click="emit('select', p.id)"
        >
          <span class="flex w-full items-center justify-between gap-2">
            <span class="min-w-0 truncate text-[13px] font-medium text-mf-text">{{ p.name }}</span>
            <span class="shrink-0 rounded-full border border-mf-border bg-mf-surface px-1.5 text-[10px] font-medium text-mf-muted">
              {{ t('uiux.pages.version', { version: p.version }) }}
            </span>
          </span>
          <span class="max-w-full truncate font-mono text-[11px] text-mf-muted">
            {{ p.route || t('uiux.pages.noRoute') }}
          </span>
        </button>
        <div class="mt-1.5 flex items-center gap-1.5">
          <button
            type="button"
            data-action="edit-page"
            :aria-label="t('uiux.pages.editAria', { name: p.name })"
            :title="t('uiux.pages.editAria', { name: p.name })"
            class="inline-flex h-6 w-6 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-surface hover:text-mf-text"
            @click="emit('edit', p)"
          >
            <i class="bx bx-edit" aria-hidden="true"></i>
          </button>
          <button
            type="button"
            data-action="delete-page"
            :aria-label="t('uiux.pages.deleteAria', { name: p.name })"
            :title="t('uiux.pages.deleteAria', { name: p.name })"
            class="inline-flex h-6 w-6 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-surface hover:text-mf-danger"
            @click="emit('delete', p)"
          >
            <i class="bx bx-trash" aria-hidden="true"></i>
          </button>
        </div>
      </li>
    </ul>
  </aside>
</template>
