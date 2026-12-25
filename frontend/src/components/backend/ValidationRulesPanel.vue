<script setup lang="ts">
import { ref, watch } from 'vue'
import {
  ValidationRulesDelete,
  ValidationRulesList,
  ValidationRulesSave,
} from '../../../wailsjs/go/main/App'
import type { backend } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'

const props = defineProps<{
  projectId: string
  bindingId: string
}>()

const RULES = ['required', 'string', 'numeric', 'integer', 'min', 'max', 'regex', 'enum'] as const

const rules = ref<backend.ValidationRule[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const busy = ref(false)
const savedMessage = ref<string | null>(null)

const form = ref({ field: '', rule: 'required', value: '', message: '' })

let loadSeq = 0

async function loadRules() {
  const seq = ++loadSeq
  const bindingId = props.bindingId
  error.value = null
  savedMessage.value = null
  if (!bindingId) {
    rules.value = []
    loading.value = false
    return
  }
  loading.value = true
  try {
    const list = await call(ValidationRulesList, props.projectId, bindingId, '')
    if (seq !== loadSeq || props.bindingId !== bindingId) return
    rules.value = Array.isArray(list) ? list : []
  } catch (e) {
    if (seq !== loadSeq) return
    error.value = toApiError(e).message
    rules.value = []
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

watch(
  () => props.bindingId,
  () => {
    form.value = { field: '', rule: 'required', value: '', message: '' }
    void loadRules()
  },
  { immediate: true },
)

async function addRule() {
  if (!props.bindingId || busy.value) return
  error.value = null
  savedMessage.value = null
  busy.value = true
  try {
    await call(ValidationRulesSave, props.projectId, {
      id: '',
      bindingId: props.bindingId,
      endpointId: '',
      field: form.value.field,
      rule: form.value.rule,
      value: form.value.value,
      message: form.value.message,
    } as unknown as backend.RuleInput)
    form.value = { field: '', rule: 'required', value: '', message: '' }
    savedMessage.value = t('backend.drawer.ruleSaved')
    await loadRules()
  } catch (e) {
    error.value = toApiError(e).message
  } finally {
    busy.value = false
  }
}

async function deleteRule(rule: backend.ValidationRule) {
  if (busy.value) return
  error.value = null
  busy.value = true
  try {
    await call(ValidationRulesDelete, props.projectId, rule.id)
    await loadRules()
  } catch (e) {
    error.value = toApiError(e).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section data-rules-panel class="flex min-w-0 flex-col gap-2">
    <h4 class="text-[12px] font-semibold text-mf-text">{{ t('backend.drawer.rulesTitle') }}</h4>
    <p v-if="!bindingId" class="text-[11px] text-mf-muted">{{ t('backend.drawer.rulesNeedBinding') }}</p>
    <template v-else>
      <p v-if="loading" role="status" class="flex items-center gap-2 text-[11px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
        {{ t('backend.drawer.rulesLoading') }}
      </p>
      <p v-else-if="rules.length === 0" class="text-[11px] text-mf-muted">{{ t('backend.drawer.rulesEmpty') }}</p>
      <ul v-else class="flex flex-col gap-1.5">
        <li
          v-for="r in rules"
          :key="r.id"
          :data-rule-id="r.id"
          class="flex items-start justify-between gap-2 rounded-md border border-mf-border bg-mf-app px-2 py-1.5"
        >
          <div class="min-w-0 text-[11px]">
            <p class="break-all font-mono text-mf-text">
              {{ r.field }} <span class="text-mf-primary">{{ r.rule }}</span>
              <span v-if="r.value" class="text-mf-muted">= {{ r.value }}</span>
            </p>
            <p v-if="r.message" class="break-words text-[10px] text-mf-muted">{{ r.message }}</p>
          </div>
          <button
            type="button"
            data-action="delete-rule"
            :disabled="busy"
            :aria-label="t('backend.drawer.ruleDelete')"
            class="shrink-0 rounded border border-mf-danger/50 px-1.5 py-0.5 text-[10px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-60"
            @click="deleteRule(r)"
          >
            {{ t('backend.drawer.ruleDelete') }}
          </button>
        </li>
      </ul>

      <div class="flex flex-col gap-1.5 rounded-md border border-mf-border p-2">
        <div class="grid grid-cols-2 gap-1.5">
          <input
            id="rule-field"
            v-model="form.field"
            type="text"
            maxlength="200"
            :placeholder="t('backend.drawer.ruleField')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[11px] text-mf-text"
          />
          <select
            id="rule-kind"
            v-model="form.rule"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[11px] text-mf-text"
          >
            <option v-for="r in RULES" :key="r" :value="r">{{ r }}</option>
          </select>
        </div>
        <div class="grid grid-cols-2 gap-1.5">
          <input
            id="rule-value"
            v-model="form.value"
            type="text"
            maxlength="300"
            :placeholder="t('backend.drawer.ruleValue')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[11px] text-mf-text"
          />
          <input
            id="rule-message"
            v-model="form.message"
            type="text"
            maxlength="500"
            :placeholder="t('backend.drawer.ruleMessage')"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[11px] text-mf-text"
          />
        </div>
        <button
          type="button"
          data-action="add-rule"
          :disabled="busy"
          class="inline-flex items-center justify-center gap-1 rounded-md bg-mf-primary px-2 py-1 text-[11px] font-medium text-white hover:opacity-90 disabled:opacity-60"
          @click="addRule"
        >
          <i class="bx bx-plus" aria-hidden="true"></i>
          {{ t('backend.drawer.ruleAdd') }}
        </button>
      </div>

      <p
        v-if="error"
        role="alert"
        data-rule-error
        class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[11px] text-mf-danger"
      >
        {{ error }}
      </p>
      <p
        v-if="savedMessage"
        role="status"
        data-rule-status
        class="text-[11px] text-mf-success"
      >
        {{ savedMessage }}
      </p>
    </template>
  </section>
</template>
