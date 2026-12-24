<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import type { uiux } from '../../../wailsjs/go/models'
import { t } from '../../i18n'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{
  page: uiux.Page | null
  saving: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (
    e: 'submit',
    payload: {
      name: string
      route: string
      description: string
      layoutJson: string
      responsiveRulesJson: string
    },
  ): void
}>()

const form = reactive({
  name: '',
  route: '',
  description: '',
  layoutJson: '{}',
  responsiveRulesJson: '{}',
})
const localError = ref<string | null>(null)

const title = computed(() =>
  props.page ? t('uiux.pages.form.editTitle') : t('uiux.pages.form.createTitle'),
)

watch(
  () => props.page,
  (p) => {
    form.name = p?.name ?? ''
    form.route = p?.route ?? ''
    form.description = p?.description ?? ''
    form.layoutJson = p?.layoutJson || '{}'
    form.responsiveRulesJson = p?.responsiveRulesJson || '{}'
    localError.value = null
  },
  { immediate: true },
)

function submit() {
  const name = form.name.trim()
  if (!name) {
    localError.value = t('uiux.pages.form.nameRequired')
    return
  }
  localError.value = null
  emit('submit', {
    name,
    route: form.route.trim(),
    description: form.description.trim(),
    layoutJson: form.layoutJson,
    responsiveRulesJson: form.responsiveRulesJson,
  })
}
</script>

<template>
  <ModalDialog :title="title" @close="emit('close')">
    <form novalidate class="flex flex-col gap-3" data-page-form @submit.prevent="submit">
      <div class="flex flex-col gap-1">
        <label for="page-name" class="text-[11px] font-medium text-mf-muted">
          {{ t('uiux.pages.form.nameLabel') }}
        </label>
        <input
          id="page-name"
          v-model="form.name"
          type="text"
          maxlength="120"
          :placeholder="t('uiux.pages.form.namePlaceholder')"
          class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
        />
      </div>

      <div class="flex flex-col gap-1">
        <label for="page-route" class="text-[11px] font-medium text-mf-muted">
          {{ t('uiux.pages.form.routeLabel') }}
        </label>
        <input
          id="page-route"
          v-model="form.route"
          type="text"
          maxlength="200"
          spellcheck="false"
          :placeholder="t('uiux.pages.form.routePlaceholder')"
          class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text"
        />
        <p class="text-[10px] text-mf-muted">{{ t('uiux.pages.form.routeHint') }}</p>
      </div>

      <div class="flex flex-col gap-1">
        <label for="page-description" class="text-[11px] font-medium text-mf-muted">
          {{ t('uiux.pages.form.descriptionLabel') }}
        </label>
        <textarea
          id="page-description"
          v-model="form.description"
          rows="2"
          maxlength="2000"
          class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
        ></textarea>
      </div>

      <details class="rounded-md border border-mf-border p-2.5">
        <summary class="cursor-pointer text-[12px] font-medium text-mf-text">
          {{ t('uiux.pages.form.advanced') }}
        </summary>
        <div class="mt-2 flex flex-col gap-2">
          <div class="flex flex-col gap-1">
            <label for="page-layout-json" class="text-[11px] font-medium text-mf-muted">
              {{ t('uiux.pages.form.layoutLabel') }}
            </label>
            <textarea
              id="page-layout-json"
              v-model="form.layoutJson"
              rows="3"
              spellcheck="false"
              class="resize-y rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 font-mono text-[12px] text-mf-text"
            ></textarea>
          </div>
          <div class="flex flex-col gap-1">
            <label for="page-responsive-json" class="text-[11px] font-medium text-mf-muted">
              {{ t('uiux.pages.form.responsiveLabel') }}
            </label>
            <textarea
              id="page-responsive-json"
              v-model="form.responsiveRulesJson"
              rows="3"
              spellcheck="false"
              class="resize-y rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 font-mono text-[12px] text-mf-text"
            ></textarea>
          </div>
          <p class="text-[10px] text-mf-muted">{{ t('uiux.pages.form.jsonHint') }}</p>
        </div>
      </details>

      <p
        v-if="localError || error"
        role="alert"
        data-page-form-error
        class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ localError || error }}
      </p>

      <div class="flex items-center justify-end gap-2">
        <button
          type="button"
          data-action="cancel-page"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
          @click="emit('close')"
        >
          {{ t('uiux.pages.form.cancel') }}
        </button>
        <button
          type="submit"
          data-action="submit-page"
          :disabled="saving"
          class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
        >
          {{ saving ? t('uiux.pages.form.saving') : page ? t('uiux.pages.form.submitEdit') : t('uiux.pages.form.submitCreate') }}
        </button>
      </div>
    </form>
  </ModalDialog>
</template>
