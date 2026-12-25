<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { DebugAiFix } from '../../../wailsjs/go/main/App'
import type { debugx, features } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import { useAiFeaturesStore } from '../../stores/aiFeatures'
import AiUnavailableNotice from '../ai/AiUnavailableNotice.vue'
import AiGenerationNotice from '../ai/AiGenerationNotice.vue'
import AiProposalPanel from '../ai/AiProposalPanel.vue'

const props = defineProps<{
  projectId: string
  error: debugx.DebugLog | null
}>()

const ai = useAiFeaturesStore()

const busy = ref(false)
const errorMsg = ref<string | null>(null)
const genResult = ref<features.GenerationResult | null>(null)

const fixProposals = computed(() => {
  const current = props.error
  if (!current) return []
  return ai.proposals.filter((p) => p.type === 'error_fix' && p.sourceRef === current.id)
})
const doneMessage = computed(() => (genResult.value?.valid ? t('ai.debug.aiFixDone') : null))

watch(
  () => [props.projectId, props.error?.id ?? ''] as const,
  () => {
    errorMsg.value = null
    genResult.value = null
  },
)

async function runFix(): Promise<void> {
  const projectId = props.projectId
  const current = props.error
  if (!projectId || !current || busy.value || !ai.configured) return
  busy.value = true
  errorMsg.value = null
  genResult.value = null
  try {
    const res = await call(DebugAiFix, projectId, current.id)
    if (projectId !== props.projectId || props.error?.id !== current.id) return
    genResult.value = res.result
    if (res.result?.valid) await ai.refresh(projectId)
  } catch (e) {
    errorMsg.value = toApiError(e).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section data-debug-ai-fix class="flex flex-col gap-2 border-t border-mf-border pt-2.5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h4 class="flex items-center gap-1.5 text-[12px] font-semibold text-mf-text">
        <i class="bx bx-sparkles text-mf-primary" aria-hidden="true"></i>
        {{ t('ai.debug.aiFixTitle') }}
      </h4>
      <button
        v-if="error && ai.configured"
        type="button"
        data-action="ai-fix"
        :disabled="busy"
        class="inline-flex items-center gap-1.5 rounded-md border border-mf-primary/50 bg-mf-primary/10 px-2.5 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-primary/20 disabled:cursor-not-allowed disabled:opacity-60"
        @click="runFix"
      >
        <i class="bx bx-wrench" aria-hidden="true"></i>
        {{ busy ? t('ai.debug.aiFixRunning') : t('ai.debug.aiFixButton') }}
      </button>
    </div>
    <p v-if="!error" data-ai-fix-no-error class="text-[11px] text-mf-muted">
      {{ t('ai.debug.aiFixNoError') }}
    </p>
    <template v-else>
      <AiUnavailableNotice :status="ai.status" compact />
      <AiGenerationNotice
        :loading="busy"
        :error="errorMsg"
        :result="genResult"
        :done-message="doneMessage"
        :loading-text="t('ai.debug.aiFixRunning')"
      />
      <p class="text-[11px] text-mf-muted">{{ t('ai.debug.aiFixManualNote') }}</p>
      <section class="flex flex-col gap-1.5">
        <h5 class="text-[11px] font-semibold text-mf-muted">{{ t('ai.debug.aiFixProposalsTitle') }}</h5>
        <AiProposalPanel
          :project-id="projectId"
          :proposals="fixProposals"
          :loading="ai.proposalsLoading"
          :error="ai.error"
          :empty-text="t('ai.debug.aiFixProposalsEmpty')"
          compact
        />
      </section>
    </template>
  </section>
</template>
