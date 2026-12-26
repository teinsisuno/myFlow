<script setup lang="ts">
import { computed } from 'vue'
import type { convert } from '../../../wailsjs/go/models'
import { t } from '../../i18n'

const props = defineProps<{
  conversion: convert.Conversion
  busyAction: string | null
  actionError: string | null
}>()

const emit = defineEmits<{
  cancel: []
  retry: [step: string]
  startAnalysis: []
}>()

const STATUS_ICONS: Record<string, string> = {
  pending: 'bx-circle text-mf-muted',
  running: 'bx-loader-alt bx-spin text-mf-primary',
  done: 'bx-check-circle text-mf-success',
  failed: 'bx-x-circle text-mf-danger',
  skipped: 'bx-minus-circle text-mf-muted',
  cancelled: 'bx-block text-mf-muted',
}

const isRunning = computed(
  () => props.conversion.status === 'preparing' || props.conversion.status === 'analyzing',
)

const noAiNotice = computed(() =>
  props.conversion.steps.some(
    (st) => st.status === 'skipped' && st.errorCode === 'MF-AI-CONFIG',
  ),
)

const showStartAnalysis = computed(
  () => noAiNotice.value || props.conversion.status === 'ready' || props.conversion.status === 'cancelled',
)

const stackText = computed(() => {
  const stack = props.conversion.steps.find((st) => st.step === 'stack')
  const summary = stack?.summary as Record<string, unknown> | undefined
  if (!summary) return ''
  const parts: string[] = []
  const langs = summary.languages
  if (Array.isArray(langs)) {
    for (const item of langs) {
      const name = (item as { name?: unknown }).name
      if (typeof name === 'string' && name) parts.push(name)
    }
  }
  const frameworks = summary.frameworks
  if (Array.isArray(frameworks)) {
    for (const fw of frameworks) if (typeof fw === 'string') parts.push(fw)
  }
  return parts.join(', ')
})

function busy(name: string): boolean {
  return props.busyAction === name
}
</script>

<template>
  <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-[15px] font-semibold text-mf-text">{{ t('convert.progressTitle') }}</h2>
      <span
        class="rounded-full border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-muted"
        :data-conversion-status="conversion.status"
        aria-live="polite"
      >
        {{ t('convert.status.' + conversion.status) }}
      </span>
    </div>

    <p v-if="stackText" class="mt-2 text-[12px] text-mf-muted">
      {{ t('convert.result.stack') }}: <span class="text-mf-text">{{ stackText }}</span>
    </p>

    <p
      v-if="noAiNotice"
      class="mt-3 flex items-start gap-2 rounded-md border border-mf-border bg-mf-app px-3 py-2 text-[13px] text-mf-text"
    >
      <i class="bx bx-info-circle mt-0.5 text-base text-mf-muted" aria-hidden="true"></i>
      <span class="flex-1">{{ t('convert.result.noAiNotice') }}</span>
    </p>

    <p
      v-if="actionError"
      role="alert"
      class="mt-3 rounded-md border border-mf-danger/40 bg-mf-app px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ actionError }}
    </p>

    <ol class="mt-3 flex flex-col divide-y divide-mf-border">
      <li
        v-for="st in conversion.steps"
        :key="st.step"
        :data-step="st.step"
        :data-step-status="st.status"
        class="flex flex-col gap-1 py-2"
      >
        <div class="flex items-center gap-2 text-[13px]">
          <i
            class="bx shrink-0 text-base"
            :class="STATUS_ICONS[st.status] ?? 'bx-circle text-mf-muted'"
            aria-hidden="true"
          ></i>
          <span class="min-w-0 flex-1 text-mf-text">{{ t('convert.step.' + st.step) }}</span>
          <span class="text-[11px] text-mf-muted">{{ t('convert.stepStatus.' + st.status) }}</span>
          <button
            v-if="st.status === 'failed'"
            type="button"
            class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
            :disabled="busy('retry:' + st.step)"
            @click="emit('retry', st.step)"
          >
            {{ t('convert.result.retryStep') }}
          </button>
        </div>
        <p v-if="st.status === 'failed' && st.errorMessage" class="pl-6 text-[12px] text-mf-danger">
          {{ st.errorMessage }}
        </p>
      </li>
    </ol>

    <div class="mt-4 flex flex-wrap items-center gap-2">
      <button
        v-if="isRunning"
        type="button"
        class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
        :disabled="busy('cancel')"
        @click="emit('cancel')"
      >
        <i class="bx bx-stop-circle" aria-hidden="true"></i>
        {{ t('convert.result.cancel') }}
      </button>
      <button
        v-if="showStartAnalysis"
        type="button"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
        :disabled="busy('startAnalysis')"
        @click="emit('startAnalysis')"
      >
        <i class="bx bx-play-circle" aria-hidden="true"></i>
        {{ t('convert.result.startAnalysis') }}
      </button>
      <RouterLink
        v-if="noAiNotice"
        :to="{ name: 'settings' }"
        class="text-[12px] font-medium text-mf-primary hover:underline"
      >
        {{ t('convert.result.goSettings') }}
      </RouterLink>
    </div>
  </section>
</template>
