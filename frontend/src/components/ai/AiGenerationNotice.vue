<script setup lang="ts">
import type { features } from '../../../wailsjs/go/models'
import { t } from '../../i18n'

withDefaults(
  defineProps<{
    loading: boolean
    error: string | null
    result: features.GenerationResult | null
    doneMessage?: string | null
    loadingText?: string
  }>(),
  { doneMessage: null, loadingText: '' },
)
</script>

<template>
  <div class="flex min-w-0 flex-col gap-2">
    <p
      v-if="loading"
      role="status"
      data-ai-loading
      class="flex items-center gap-2 text-[12px] text-mf-muted"
    >
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ loadingText || t('ai.generation.loading') }}
    </p>

    <p
      v-if="error"
      role="alert"
      data-ai-error
      class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
    >
      {{ t('ai.generation.errorPrefix') }} {{ error }}
    </p>

    <template v-if="result && !result.valid">
      <div
        data-ai-invalid-result
        class="flex flex-col gap-1.5 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
      >
        <p class="font-semibold">{{ t('ai.generation.invalidTitle') }}</p>
        <p class="text-mf-text">
          {{ t('ai.generation.invalidBody', { attempts: result.attempts }) }}
        </p>
        <ul v-if="result.errors.length > 0" class="list-disc pl-4 text-[11px] text-mf-danger">
          <li v-for="(err, idx) in result.errors" :key="idx" class="break-words">{{ err }}</li>
        </ul>
        <div class="flex flex-col gap-0.5">
          <span class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
            Raw output
          </span>
          <pre
            data-ai-invalid-raw
            class="max-h-40 overflow-auto whitespace-pre-wrap break-all rounded bg-mf-surface p-2 font-mono text-[11px] text-mf-text"
          >{{ result.raw || '—' }}</pre>
        </div>
      </div>
    </template>

    <p
      v-else-if="result && result.valid && result.proposals.length === 0 && !doneMessage"
      role="status"
      data-ai-no-proposals
      class="rounded-md border border-mf-border bg-mf-app px-3 py-2 text-[12px] text-mf-muted"
    >
      {{ t('ai.generation.noProposals') }}
    </p>

    <p
      v-if="result && result.valid && doneMessage"
      role="status"
      data-ai-result-done
      class="rounded-md border border-mf-success/40 bg-mf-success/10 px-3 py-2 text-[12px] text-mf-text"
    >
      {{ doneMessage }}
    </p>
  </div>
</template>
