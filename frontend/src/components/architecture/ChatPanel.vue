<script setup lang="ts">
import { computed, ref } from 'vue'
import { ArchitectureMessageAppend } from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { renderMarkdown } from '../../lib/markdown'
import { t } from '../../i18n'

const props = defineProps<{
  projectId: string
  messages: architecture.Message[]
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'retry'): void
}>()

const draft = ref('')
const sending = ref(false)
const sendError = ref<string | null>(null)

const canSend = computed(() => !sending.value && draft.value.trim() !== '')

function roleLabel(role: string): string {
  switch (role) {
    case 'assistant':
      return t('architecture.assistant')
    case 'system':
      return t('architecture.system')
    default:
      return t('architecture.you')
  }
}

function formatTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  try {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'short' }).format(date)
  } catch {
    return iso
  }
}

async function send() {
  if (!canSend.value) return
  const content = draft.value.trim()
  sendError.value = null
  sending.value = true
  try {
    await call(ArchitectureMessageAppend, props.projectId, 'user', content, {})
    draft.value = ''
    emit('changed')
  } catch (e) {
    sendError.value = toApiError(e).message
  } finally {
    sending.value = false
  }
}
</script>

<template>
  <section class="flex min-h-0 min-w-0 flex-col rounded-lg border border-mf-border bg-mf-surface">
    <header class="shrink-0 border-b border-mf-border px-4 py-3">
      <h3 class="text-[15px] font-semibold text-mf-text">{{ t('architecture.chatTitle') }}</h3>
      <p class="mt-0.5 text-[11px] text-mf-muted">{{ t('architecture.chatSubtitle') }}</p>
    </header>

    <div class="flex min-h-[300px] max-h-[58vh] flex-1 flex-col gap-3 overflow-y-auto p-4" data-chat-messages>
      <div v-if="loading && messages.length === 0" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
        {{ t('architecture.loading') }}
      </div>

      <div v-else-if="error" class="max-w-xl rounded-lg border border-mf-danger/40 bg-mf-app p-4">
        <p class="text-[13px] font-medium text-mf-danger">{{ t('architecture.loadError') }}</p>
        <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ error }}</p>
        <button
          type="button"
          class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-surface"
          @click="emit('retry')"
        >
          <i class="bx bx-refresh" aria-hidden="true"></i>
          {{ t('common.retry') }}
        </button>
      </div>

      <div v-else-if="messages.length === 0" class="flex flex-1 flex-col items-center justify-center px-4 py-8 text-center">
        <span class="mb-2 flex h-10 w-10 items-center justify-center rounded-full bg-mf-app text-mf-muted">
          <i class="bx bx-chat text-xl" aria-hidden="true"></i>
        </span>
        <p class="text-[15px] font-semibold text-mf-text">{{ t('architecture.messagesEmpty') }}</p>
        <p class="mt-1 max-w-sm text-[13px] text-mf-muted">{{ t('architecture.messagesEmptyHint') }}</p>
      </div>

      <template v-else>
        <article
          v-for="msg in messages"
          :key="msg.id"
          :data-message-id="msg.id"
          :data-role="msg.role"
          class="rounded-lg border px-3 py-2"
          :class="
            msg.role === 'user'
              ? 'border-mf-primary/30 bg-mf-primary/10'
              : 'border-mf-border bg-mf-app'
          "
        >
          <div class="mb-1 flex items-center justify-between gap-2 text-[11px] text-mf-muted">
            <span class="font-medium">{{ roleLabel(msg.role) }}</span>
            <time :datetime="msg.createdAt">{{ formatTime(msg.createdAt) }}</time>
          </div>
          <div class="markdown-body break-words text-[13px] text-mf-text" v-html="renderMarkdown(msg.content)"></div>
        </article>
      </template>
    </div>

    <div class="shrink-0 border-t border-mf-border p-3">
      <div
        role="group"
        :aria-label="t('architecture.selectorLabel')"
        class="mb-2 flex flex-wrap items-center gap-2"
      >
        <label class="flex items-center gap-1 text-[11px] text-mf-muted">
          {{ t('architecture.provider') }}
          <select
            id="arch-provider"
            disabled
            :title="t('architecture.selectorDisabledReason')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[11px] text-mf-muted disabled:opacity-70"
          >
            <option>{{ t('architecture.notConfigured') }}</option>
          </select>
        </label>
        <label class="flex items-center gap-1 text-[11px] text-mf-muted">
          {{ t('architecture.model') }}
          <select
            id="arch-model"
            disabled
            :title="t('architecture.selectorDisabledReason')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[11px] text-mf-muted disabled:opacity-70"
          >
            <option>{{ t('architecture.notConfigured') }}</option>
          </select>
        </label>
        <label class="flex items-center gap-1 text-[11px] text-mf-muted">
          {{ t('architecture.agent') }}
          <select
            id="arch-agent"
            disabled
            :title="t('architecture.selectorDisabledReason')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[11px] text-mf-muted disabled:opacity-70"
          >
            <option>{{ t('architecture.notConfigured') }}</option>
          </select>
        </label>
      </div>
      <p class="mb-2 flex items-start gap-1.5 text-[11px] text-mf-muted">
        <i class="bx bx-bulb mt-0.5 shrink-0" aria-hidden="true"></i>
        <span>{{ t('architecture.aiNote') }}</span>
      </p>

      <form class="flex items-end gap-2" @submit.prevent="send">
        <label for="arch-chat-input" class="sr-only">{{ t('architecture.inputLabel') }}</label>
        <textarea
          id="arch-chat-input"
          v-model="draft"
          rows="2"
          maxlength="20000"
          :placeholder="t('architecture.inputPlaceholder')"
          class="min-h-[52px] flex-1 resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text placeholder:text-mf-muted"
        ></textarea>
        <button
          type="submit"
          data-action="send"
          :disabled="!canSend"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
        >
          <i class="bx bx-send" aria-hidden="true"></i>
          {{ sending ? t('architecture.sending') : t('architecture.send') }}
        </button>
      </form>
      <p
        v-if="sendError"
        role="alert"
        class="mt-2 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ sendError }}
      </p>
    </div>
  </section>
</template>

<style scoped>
.markdown-body :deep(p) {
  margin: 0 0 0.5rem;
}
.markdown-body :deep(p:last-child) {
  margin-bottom: 0;
}
.markdown-body :deep(pre) {
  margin: 0.5rem 0;
  padding: 0.5rem 0.75rem;
  overflow-x: auto;
  border: 1px solid var(--mf-border);
  border-radius: 0.375rem;
  background: var(--mf-bg-surface);
  font-family: var(--mf-font-mono);
  font-size: 12px;
}
.markdown-body :deep(code) {
  font-family: var(--mf-font-mono);
  font-size: 12px;
}
.markdown-body :deep(:not(pre) > code) {
  padding: 0.1rem 0.3rem;
  border-radius: 0.25rem;
  background: var(--mf-bg-surface);
}
.markdown-body :deep(a) {
  color: var(--mf-primary);
  text-decoration: underline;
}
.markdown-body :deep(ul) {
  margin: 0.25rem 0 0.5rem;
  padding-left: 1.25rem;
  list-style: disc;
}
.markdown-body :deep(ol) {
  margin: 0.25rem 0 0.5rem;
  padding-left: 1.25rem;
  list-style: decimal;
}
.markdown-body :deep(blockquote) {
  margin: 0.5rem 0;
  padding-left: 0.75rem;
  border-left: 2px solid var(--mf-border);
  color: var(--mf-text-muted);
}
</style>
