<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { convert } from '../../../wailsjs/go/models'
import { t } from '../../i18n'

type SourceKind = 'clone' | 'copy' | 'existing'

const props = defineProps<{
  submitting: boolean
  error: string | null
  fieldErrors: Record<string, string>
}>()

const emit = defineEmits<{
  submit: [input: convert.StartInput]
  cancel: []
}>()

const sourceKind = ref<SourceKind>('clone')
const gitUrl = ref('')
const gitBranch = ref('')
const sourcePath = ref('')
const targetPath = ref('')
const name = ref('')
const description = ref('')
const nameTouched = ref(false)

const SOURCES: Array<{ key: SourceKind; labelKey: string; hintKey: string; icon: string }> = [
  { key: 'clone', labelKey: 'convert.source.clone', hintKey: 'convert.source.cloneHint', icon: 'bx-git-repo-forked' },
  { key: 'copy', labelKey: 'convert.source.copy', hintKey: 'convert.source.copyHint', icon: 'bx-copy' },
  { key: 'existing', labelKey: 'convert.source.existing', hintKey: 'convert.source.existingHint', icon: 'bx-folder-open' },
]

function basenameFrom(value: string): string {
  const trimmed = value.trim().replace(/[\\/]+$/, '')
  if (!trimmed) return ''
  const segments = trimmed.split(/[\\/]/)
  const last = segments[segments.length - 1] ?? ''
  return last.replace(/\.git$/i, '')
}

watch([sourceKind, gitUrl, sourcePath], () => {
  if (nameTouched.value) return
  const base = sourceKind.value === 'clone' ? basenameFrom(gitUrl.value) : basenameFrom(sourcePath.value)
  if (base) name.value = base
})

function fieldError(field: string): string {
  return props.fieldErrors[field] ?? ''
}

const inputClass =
  'w-full rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 text-[13px] text-mf-text placeholder:text-mf-muted focus:border-mf-primary focus:outline-none'

const activeHint = computed(() => {
  const item = SOURCES.find((s) => s.key === sourceKind.value)
  return item ? t(item.hintKey) : ''
})

function onSubmit(): void {
  const input = {
    sourceKind: sourceKind.value,
    name: name.value,
    description: description.value,
    gitUrl: sourceKind.value === 'clone' ? gitUrl.value : '',
    gitBranch: sourceKind.value === 'clone' ? gitBranch.value : '',
    sourcePath: sourceKind.value === 'clone' ? '' : sourcePath.value,
    targetPath: sourceKind.value === 'existing' ? '' : targetPath.value,
  } as unknown as convert.StartInput
  emit('submit', input)
}
</script>

<template>
  <form
    class="max-w-2xl rounded-lg border border-mf-border bg-mf-surface p-5"
    novalidate
    @submit.prevent="onSubmit"
  >
    <p class="text-[13px] text-mf-muted">{{ t('convert.subtitle') }}</p>

    <fieldset class="mt-4">
      <legend class="mb-2 text-[11px] font-medium uppercase tracking-wide text-mf-muted">
        {{ t('convert.source.label') }}
      </legend>
      <div class="grid grid-cols-1 gap-2 sm:grid-cols-3" role="radiogroup" :aria-label="t('convert.source.label')">
        <button
          v-for="src in SOURCES"
          :key="src.key"
          type="button"
          role="radio"
          :aria-checked="sourceKind === src.key"
          :data-source="src.key"
          class="flex items-center gap-2 rounded-md border px-3 py-2 text-left text-[13px] transition-colors"
          :class="
            sourceKind === src.key
              ? 'border-mf-primary bg-mf-primary/10 font-medium text-mf-text'
              : 'border-mf-border text-mf-muted hover:bg-mf-app hover:text-mf-text'
          "
          @click="sourceKind = src.key"
        >
          <i class="bx text-base" :class="src.icon" aria-hidden="true"></i>
          <span>{{ t(src.labelKey) }}</span>
        </button>
      </div>
      <p class="mt-1.5 text-[12px] text-mf-muted">{{ activeHint }}</p>
    </fieldset>

    <p
      v-if="error"
      role="alert"
      class="mt-4 rounded-md border border-mf-danger/40 bg-mf-app px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ error }}
    </p>

    <div class="mt-4 flex flex-col gap-3">
      <template v-if="sourceKind === 'clone'">
        <div>
          <label for="convert-gitUrl" class="mb-1 block text-[12px] font-medium text-mf-text">
            {{ t('convert.field.gitUrl') }} <span class="text-mf-danger">*</span>
          </label>
          <input
            id="convert-gitUrl"
            v-model="gitUrl"
            type="text"
            autocomplete="off"
            class="font-mono"
            :class="inputClass"
            placeholder="https://github.com/user/repo.git"
          />
          <p v-if="fieldError('gitUrl')" role="alert" class="mt-1 text-[12px] text-mf-danger">
            {{ fieldError('gitUrl') }}
          </p>
        </div>
        <div>
          <label for="convert-gitBranch" class="mb-1 block text-[12px] font-medium text-mf-text">
            {{ t('convert.field.gitBranch') }}
          </label>
          <input id="convert-gitBranch" v-model="gitBranch" type="text" autocomplete="off" :class="inputClass" />
          <p v-if="fieldError('gitBranch')" role="alert" class="mt-1 text-[12px] text-mf-danger">
            {{ fieldError('gitBranch') }}
          </p>
        </div>
      </template>

      <div v-if="sourceKind === 'copy' || sourceKind === 'existing'">
        <label for="convert-sourcePath" class="mb-1 block text-[12px] font-medium text-mf-text">
          {{ t('convert.field.sourcePath') }} <span class="text-mf-danger">*</span>
        </label>
        <input
          id="convert-sourcePath"
          v-model="sourcePath"
          type="text"
          autocomplete="off"
          class="font-mono"
          :class="inputClass"
          placeholder="D:\\Projects\\proyek-lama"
        />
        <p v-if="fieldError('sourcePath')" role="alert" class="mt-1 text-[12px] text-mf-danger">
          {{ fieldError('sourcePath') }}
        </p>
      </div>

      <div v-if="sourceKind === 'clone' || sourceKind === 'copy'">
        <label for="convert-targetPath" class="mb-1 block text-[12px] font-medium text-mf-text">
          {{ t('convert.field.targetPath') }} <span class="text-mf-danger">*</span>
        </label>
        <input
          id="convert-targetPath"
          v-model="targetPath"
          type="text"
          autocomplete="off"
          class="font-mono"
          :class="inputClass"
          placeholder="D:\\Projects\\proyek-baru"
        />
        <p v-if="fieldError('targetPath')" role="alert" class="mt-1 text-[12px] text-mf-danger">
          {{ fieldError('targetPath') }}
        </p>
      </div>

      <div>
        <label for="convert-name" class="mb-1 block text-[12px] font-medium text-mf-text">
          {{ t('convert.field.name') }} <span class="text-mf-danger">*</span>
        </label>
        <input
          id="convert-name"
          v-model="name"
          type="text"
          autocomplete="off"
          :class="inputClass"
          @input="nameTouched = true"
        />
        <p v-if="fieldError('name')" role="alert" class="mt-1 text-[12px] text-mf-danger">
          {{ fieldError('name') }}
        </p>
      </div>

      <div>
        <label for="convert-description" class="mb-1 block text-[12px] font-medium text-mf-text">
          {{ t('convert.field.description') }}
        </label>
        <input id="convert-description" v-model="description" type="text" autocomplete="off" :class="inputClass" />
      </div>
    </div>

    <p class="mt-4 flex items-start gap-1.5 text-[12px] text-mf-muted">
      <i class="bx bx-info-circle mt-0.5 text-sm" aria-hidden="true"></i>
      <span>{{ t('convert.consentNotice') }}</span>
    </p>

    <div class="mt-5 flex items-center justify-end gap-2">
      <button
        type="button"
        class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
        :disabled="submitting"
        @click="emit('cancel')"
      >
        {{ t('convert.cancel') }}
      </button>
      <button
        type="submit"
        class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
        :disabled="submitting"
      >
        <i v-if="submitting" class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
        {{ submitting ? t('convert.submitting') : t('convert.submit') }}
      </button>
    </div>
  </form>
</template>
