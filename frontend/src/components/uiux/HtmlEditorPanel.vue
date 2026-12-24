<script setup lang="ts">
import { t } from '../../i18n'

const props = defineProps<{
  modelValue: string
  note: string
  saving: boolean
  dirty: boolean
  statusMessage: string | null
  errorMessage: string | null
  lostKeys: string[]
  assignedKeys: string[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'update:note', value: string): void
  (e: 'apply'): void
  (e: 'allowRemove'): void
}>()

function onHtmlInput(event: Event) {
  emit('update:modelValue', (event.target as HTMLTextAreaElement).value)
}

function onNoteInput(event: Event) {
  emit('update:note', (event.target as HTMLInputElement).value)
}
</script>

<template>
  <section
    data-html-editor
    class="flex min-w-0 flex-col rounded-lg border border-mf-border bg-mf-surface"
  >
    <header class="flex flex-wrap items-center justify-between gap-2 border-b border-mf-border px-3 py-2">
      <div class="flex items-center gap-2">
        <h3 class="text-[13px] font-semibold text-mf-text">{{ t('uiux.editor.title') }}</h3>
        <span
          v-if="dirty"
          data-editor-dirty
          class="rounded-full border border-mf-inspect/50 bg-mf-inspect/10 px-2 py-0.5 text-[10px] font-medium text-mf-inspect"
        >
          {{ t('uiux.editor.unsaved') }}
        </span>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <input
          id="ui-save-note"
          :value="note"
          type="text"
          maxlength="300"
          :aria-label="t('uiux.editor.noteLabel')"
          :placeholder="t('uiux.editor.notePlaceholder')"
          class="w-48 rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 text-[12px] text-mf-text"
          @input="onNoteInput"
        />
        <button
          type="button"
          data-action="apply-html"
          :disabled="saving || props.modelValue.trim() === '' || lostKeys.length > 0"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-2.5 py-1.5 text-[12px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          @click="emit('apply')"
        >
          <i class="bx bx-code-alt" aria-hidden="true"></i>
          {{ saving ? t('uiux.editor.saving') : t('uiux.editor.apply') }}
        </button>
      </div>
    </header>

    <div class="flex min-w-0 flex-col gap-2 p-3">
      <label for="ui-html-editor" class="sr-only">{{ t('uiux.editor.title') }}</label>
      <textarea
        id="ui-html-editor"
        :value="modelValue"
        rows="12"
        spellcheck="false"
        wrap="off"
        class="h-60 w-full resize-y overflow-auto rounded-md border border-mf-border bg-mf-app p-2.5 font-mono text-[12px] leading-5 text-mf-text"
        @input="onHtmlInput"
      ></textarea>

      <p
        v-if="statusMessage"
        role="status"
        data-save-status
        class="rounded-md border border-mf-success/40 bg-mf-success/10 px-3 py-2 text-[12px] text-mf-text"
      >
        {{ statusMessage }}
      </p>

      <div
        v-if="assignedKeys.length > 0"
        data-assigned-keys
        class="rounded-md border border-mf-primary/40 bg-mf-primary/10 px-3 py-2 text-[12px] text-mf-text"
      >
        <p>{{ t('uiux.editor.assignedKeys', { count: assignedKeys.length }) }}</p>
        <ul class="mt-1 flex flex-wrap gap-1.5">
          <li v-for="key in assignedKeys" :key="key">
            <code data-assigned-key class="rounded bg-mf-surface px-1.5 py-0.5 font-mono text-[11px] text-mf-text">{{ key }}</code>
          </li>
        </ul>
      </div>

      <div
        v-if="errorMessage"
        data-save-error
        role="alert"
        class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
      >
        <p class="font-medium">{{ t('uiux.editor.errorTitle') }}</p>
        <p class="mt-0.5 break-words">{{ errorMessage }}</p>
      </div>

      <div
        v-if="lostKeys.length > 0"
        data-lost-keys
        class="flex flex-col gap-2 rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-3 py-2 text-[12px] text-mf-text"
      >
        <p class="font-medium">{{ t('uiux.editor.lostTitle') }}</p>
        <ul class="flex flex-wrap gap-1.5">
          <li v-for="key in lostKeys" :key="key">
            <code data-lost-key class="rounded bg-mf-surface px-1.5 py-0.5 font-mono text-[11px] text-mf-danger">{{ key }}</code>
          </li>
        </ul>
        <p class="text-mf-muted">{{ t('uiux.editor.lostHint') }}</p>
        <button
          type="button"
          data-action="allow-remove-keys"
          :disabled="saving"
          class="inline-flex self-start items-center gap-1.5 rounded-md bg-mf-danger px-2.5 py-1.5 text-[12px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          @click="emit('allowRemove')"
        >
          <i class="bx bx-trash" aria-hidden="true"></i>
          {{ saving ? t('uiux.editor.removing') : t('uiux.editor.removeAndSave') }}
        </button>
      </div>
    </div>
  </section>
</template>
