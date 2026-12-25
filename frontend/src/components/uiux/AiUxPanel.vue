<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { UiUxAiGenerate } from '../../../wailsjs/go/main/App'
import type { features } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import { useAiFeaturesStore } from '../../stores/aiFeatures'
import AiUnavailableNotice from '../ai/AiUnavailableNotice.vue'
import AiGenerationNotice from '../ai/AiGenerationNotice.vue'
import AiProposalPanel from '../ai/AiProposalPanel.vue'

const props = defineProps<{
  projectId: string
  pageId: string | null
  pageName: string
  nodeKeys: string[]
}>()

const emit = defineEmits<{
  (e: 'decided', proposal: features.Proposal, action: 'approved' | 'rejected'): void
}>()

const ai = useAiFeaturesStore()

const newName = ref('')
const newRoute = ref('')
const newDescription = ref('')
const nodeFocus = ref('')
const instruction = ref('')
const uxInstruction = ref('')
const busy = ref<string | null>(null)
const error = ref<string | null>(null)
const result = ref<features.GenerationResult | null>(null)

const doneMessage = computed(() => (result.value?.valid ? t('ai.uiux.aiDone') : null))
const proposals = computed(() =>
  ai.proposals.filter((p) => p.type === 'ui_page_generation' || p.type === 'ux_suggestion'),
)

watch(
  () => props.pageId,
  () => {
    if (nodeFocus.value && !props.nodeKeys.includes(nodeFocus.value)) nodeFocus.value = ''
  },
)

async function run(action: 'generate_page' | 'modify_page' | 'suggest_ux'): Promise<void> {
  const projectId = props.projectId
  if (!projectId || busy.value || !ai.configured) return
  let request: Record<string, unknown>
  if (action === 'generate_page') {
    const description = newDescription.value.trim()
    if (!description) return
    request = {
      action,
      description,
      name: newName.value.trim(),
      route: newRoute.value.trim(),
      instruction: '',
      pageId: '',
      nodeKey: '',
      language: '',
    }
  } else if (action === 'modify_page') {
    const text = instruction.value.trim()
    if (!props.pageId || !text) return
    request = {
      action,
      description: '',
      name: '',
      route: '',
      instruction: text,
      pageId: props.pageId,
      nodeKey: nodeFocus.value,
      language: '',
    }
  } else {
    if (!props.pageId) return
    request = {
      action,
      description: '',
      name: '',
      route: '',
      instruction: uxInstruction.value.trim(),
      pageId: props.pageId,
      nodeKey: '',
      language: '',
    }
  }
  busy.value = action
  error.value = null
  result.value = null
  try {
    const res = await call(UiUxAiGenerate, projectId, request as unknown as features.UiPageAiRequest)
    if (projectId !== props.projectId) return
    result.value = res
    if (res.valid) {
      if (action === 'generate_page') {
        newName.value = ''
        newRoute.value = ''
        newDescription.value = ''
      }
      await ai.refresh(projectId)
    }
  } catch (e) {
    if (projectId === props.projectId) error.value = toApiError(e).message
  } finally {
    busy.value = null
  }
}

function onDecided(proposal: features.Proposal, action: 'approved' | 'rejected'): void {
  emit('decided', proposal, action)
}
</script>

<template>
  <div data-ux-ai-panel class="flex min-w-0 flex-col gap-3">
    <h3 class="text-[13px] font-semibold text-mf-text">{{ t('ai.uiux.aiTitle') }}</h3>
    <AiUnavailableNotice :status="ai.status" />

    <template v-if="ai.status && ai.configured">
      <section data-ai-new-page class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2.5">
        <h4 class="text-[12px] font-semibold text-mf-text">{{ t('ai.uiux.aiNewPageSection') }}</h4>
        <label for="ux-ai-new-name" class="text-[11px] font-medium text-mf-muted">
          {{ t('ai.uiux.aiNameLabel') }}
        </label>
        <input
          id="ux-ai-new-name"
          v-model="newName"
          type="text"
          maxlength="120"
          :placeholder="t('ai.uiux.aiNamePlaceholder')"
          class="rounded-md border border-mf-border bg-mf-surface px-2 py-1.5 text-[12px] text-mf-text"
        />
        <label for="ux-ai-new-route" class="text-[11px] font-medium text-mf-muted">
          {{ t('ai.uiux.aiRouteLabel') }}
        </label>
        <input
          id="ux-ai-new-route"
          v-model="newRoute"
          type="text"
          maxlength="200"
          :placeholder="t('ai.uiux.aiRoutePlaceholder')"
          class="rounded-md border border-mf-border bg-mf-surface px-2 py-1.5 font-mono text-[12px] text-mf-text"
        />
        <label for="ux-ai-new-description" class="text-[11px] font-medium text-mf-muted">
          {{ t('ai.uiux.aiDescriptionLabel') }}
        </label>
        <textarea
          id="ux-ai-new-description"
          v-model="newDescription"
          rows="2"
          :placeholder="t('ai.uiux.aiDescriptionPlaceholder')"
          class="rounded-md border border-mf-border bg-mf-surface px-2 py-1.5 text-[12px] text-mf-text"
        ></textarea>
        <div>
          <button
            type="button"
            data-action="ux-ai-generate-page"
            :disabled="busy !== null || newDescription.trim() === ''"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-2.5 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
            @click="run('generate_page')"
          >
            <i class="bx bx-sparkles" aria-hidden="true"></i>
            {{ busy === 'generate_page' ? t('ai.uiux.aiRunning') : t('ai.uiux.aiGeneratePage') }}
          </button>
        </div>
      </section>

      <section data-ai-modify-page class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2.5">
        <h4 class="text-[12px] font-semibold text-mf-text">{{ t('ai.uiux.aiModifySection') }}</h4>
        <p v-if="!pageId" data-ai-no-page class="text-[11px] text-mf-muted">{{ t('ai.uiux.aiNoPage') }}</p>
        <template v-else>
          <p class="truncate text-[11px] text-mf-muted">{{ pageName }}</p>
          <label for="ux-ai-node-focus" class="text-[11px] font-medium text-mf-muted">
            {{ t('ai.uiux.aiNodeLabel') }}
          </label>
          <select
            id="ux-ai-node-focus"
            v-model="nodeFocus"
            class="rounded-md border border-mf-border bg-mf-surface px-2 py-1.5 font-mono text-[11px] text-mf-text"
          >
            <option value="">{{ t('ai.uiux.aiNodeNone') }}</option>
            <option v-for="k in nodeKeys" :key="k" :value="k">{{ k }}</option>
          </select>
          <label for="ux-ai-instruction" class="text-[11px] font-medium text-mf-muted">
            {{ t('ai.uiux.aiInstructionLabel') }}
          </label>
          <textarea
            id="ux-ai-instruction"
            v-model="instruction"
            rows="2"
            :placeholder="t('ai.uiux.aiInstructionPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-surface px-2 py-1.5 text-[12px] text-mf-text"
          ></textarea>
          <div>
            <button
              type="button"
              data-action="ux-ai-modify-page"
              :disabled="busy !== null || instruction.trim() === ''"
              class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-2.5 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
              @click="run('modify_page')"
            >
              <i class="bx bx-sparkles" aria-hidden="true"></i>
              {{ busy === 'modify_page' ? t('ai.uiux.aiRunning') : t('ai.uiux.aiModifyPage') }}
            </button>
          </div>
        </template>
      </section>

      <section data-ai-suggest-ux class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2.5">
        <h4 class="text-[12px] font-semibold text-mf-text">{{ t('ai.uiux.aiUxSection') }}</h4>
        <p v-if="!pageId" class="text-[11px] text-mf-muted">{{ t('ai.uiux.aiNoPage') }}</p>
        <template v-else>
          <label for="ux-ai-ux-instruction" class="text-[11px] font-medium text-mf-muted">
            {{ t('ai.uiux.aiUxInstructionLabel') }}
          </label>
          <textarea
            id="ux-ai-ux-instruction"
            v-model="uxInstruction"
            rows="2"
            :placeholder="t('ai.uiux.aiUxInstructionPlaceholder')"
            class="rounded-md border border-mf-border bg-mf-surface px-2 py-1.5 text-[12px] text-mf-text"
          ></textarea>
          <div>
            <button
              type="button"
              data-action="ux-ai-suggest-ux"
              :disabled="busy !== null"
              class="inline-flex items-center gap-1.5 rounded-md border border-mf-primary/50 bg-mf-primary/10 px-2.5 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-primary/20 disabled:cursor-not-allowed disabled:opacity-60"
              @click="run('suggest_ux')"
            >
              <i class="bx bx-git-branch" aria-hidden="true"></i>
              {{ busy === 'suggest_ux' ? t('ai.uiux.aiRunning') : t('ai.uiux.aiSuggestUx') }}
            </button>
          </div>
        </template>
      </section>
    </template>

    <AiGenerationNotice
      :loading="busy !== null"
      :error="error"
      :result="result"
      :done-message="doneMessage"
      :loading-text="t('ai.uiux.aiRunning')"
    />

    <section class="flex flex-col gap-2 border-t border-mf-border pt-3">
      <h4 class="text-[12px] font-semibold text-mf-text">{{ t('ai.uiux.aiProposalsTitle') }}</h4>
      <AiProposalPanel
        :project-id="projectId"
        :proposals="proposals"
        :loading="ai.proposalsLoading"
        :error="ai.error"
        :empty-text="t('ai.uiux.aiProposalsEmpty')"
        @decided="onDecided"
      />
    </section>
  </div>
</template>
