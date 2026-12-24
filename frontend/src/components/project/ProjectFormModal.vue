<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { projects } from '../../../wailsjs/go/models'
import { toApiError } from '../../lib/api'
import { t } from '../../i18n'
import { useProjectStore } from '../../stores/project'
import ModalDialog from '../common/ModalDialog.vue'

type FolderMode = 'create' | 'connect' | 'later'

const props = defineProps<{
  project?: projects.Project | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved'): void
}>()

const store = useProjectStore()
const isEdit = computed(() => props.project != null)

const name = ref(props.project?.name ?? '')
const description = ref(props.project?.description ?? '')
const templateKey = ref('')
const folderMode = ref<FolderMode>('later')
const folderPath = ref('')
const submitError = ref<string | null>(null)
const submitting = ref(false)

const BUILTIN_TEMPLATE_KEYS: Record<string, string> = {
  blank: 'templates.blank',
  'web-app': 'templates.webApp',
  'admin-dashboard': 'templates.adminDashboard',
  'saas-app': 'templates.saasApp',
  'rest-api': 'templates.restApi',
  'fullstack-app': 'templates.fullstackApp',
}

const selectedTemplate = computed(() =>
  store.templates.find((tpl) => tpl.templateKey === templateKey.value) ?? null,
)

function templateDescription(tpl: projects.Template): string {
  const key = BUILTIN_TEMPLATE_KEYS[tpl.templateKey]
  return key ? t(key) : tpl.description
}

const selectedTemplateDescription = computed(() => {
  const tpl = selectedTemplate.value
  if (!tpl) return ''
  return templateDescription(tpl)
})

const title = computed(() => (isEdit.value ? t('projectForm.editTitle') : t('projectForm.createTitle')))
const submitLabel = computed(() => {
  if (submitting.value) return t('projectForm.submitting')
  return isEdit.value ? t('projectForm.submitEdit') : t('projectForm.submitCreate')
})

async function retryTemplates() {
  await store.loadTemplates(true)
  pickDefaultTemplate()
}

function pickDefaultTemplate() {
  if (templateKey.value) return
  const blank = store.templates.find((tpl) => tpl.templateKey === 'blank')
  templateKey.value = blank?.templateKey ?? store.templates[0]?.templateKey ?? ''
}

onMounted(async () => {
  if (isEdit.value) return
  await store.loadTemplates()
  pickDefaultTemplate()
})

async function submit() {
  if (submitting.value) return
  submitError.value = null

  const trimmedName = name.value.trim()
  if (!trimmedName) {
    submitError.value = t('projectForm.nameRequired')
    return
  }

  submitting.value = true
  try {
    if (props.project) {
      await store.update(props.project.id, {
        name: trimmedName,
        description: description.value.trim(),
      } as unknown as projects.ProjectUpdateInput)
    } else {
      const mode = folderMode.value
      const path = folderPath.value.trim()
      if (mode !== 'later' && !path) {
        submitError.value = t('projectForm.folderRequired')
        submitting.value = false
        return
      }
      await store.create({
        name: trimmedName,
        description: description.value.trim(),
        templateKey: templateKey.value || 'blank',
        folderMode: mode === 'later' ? 'none' : mode,
        folderPath: mode === 'later' ? '' : path,
      } as unknown as projects.ProjectInput)
    }
    emit('saved')
    emit('close')
  } catch (e) {
    submitError.value = toApiError(e).message
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <ModalDialog :title="title" @close="emit('close')">
    <form novalidate class="flex flex-col gap-4" @submit.prevent="submit">
      <div class="flex flex-col gap-1">
        <label for="project-name" class="text-[11px] font-medium text-mf-muted">{{ t('projectForm.name') }}</label>
        <input
          id="project-name"
          v-model="name"
          type="text"
          maxlength="120"
          :placeholder="t('projectForm.namePlaceholder')"
          class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
        />
      </div>

      <div class="flex flex-col gap-1">
        <label for="project-description" class="text-[11px] font-medium text-mf-muted">
          {{ t('projectForm.description') }}
        </label>
        <textarea
          id="project-description"
          v-model="description"
          rows="3"
          maxlength="2000"
          :placeholder="t('projectForm.descriptionPlaceholder')"
          class="resize-y rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
        ></textarea>
      </div>

      <template v-if="!isEdit">
        <div class="flex flex-col gap-1">
          <label for="project-template" class="text-[11px] font-medium text-mf-muted">
            {{ t('projectForm.template') }}
          </label>
          <p v-if="store.templatesLoading" role="status" class="text-[13px] text-mf-muted">
            {{ t('projectForm.templateLoading') }}
          </p>
          <div v-else-if="store.templatesError" class="flex flex-wrap items-center gap-2">
            <p role="alert" class="text-[13px] text-mf-danger">
              {{ t('projectForm.templateError') }} {{ store.templatesError }}
            </p>
            <button
              type="button"
              class="rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-app"
              @click="retryTemplates"
            >
              {{ t('projectForm.templateRetry') }}
            </button>
          </div>
          <template v-else>
            <select
              id="project-template"
              v-model="templateKey"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
            >
              <option v-for="tpl in store.templates" :key="tpl.id" :value="tpl.templateKey">
                {{ tpl.name }}
              </option>
            </select>
            <p v-if="selectedTemplateDescription" class="text-[11px] text-mf-muted">
              {{ selectedTemplateDescription }}
            </p>
          </template>
        </div>

        <fieldset class="rounded-lg border border-mf-border p-3">
          <legend class="px-1 text-[11px] font-medium text-mf-muted">{{ t('projectForm.folderTitle') }}</legend>
          <div class="flex flex-col gap-2">
            <label class="flex cursor-pointer items-center gap-2 text-[13px] text-mf-text">
              <input v-model="folderMode" type="radio" name="folder-mode" value="create" class="h-4 w-4 accent-[var(--mf-primary)]" />
              {{ t('projectForm.folderCreate') }}
            </label>
            <label class="flex cursor-pointer items-center gap-2 text-[13px] text-mf-text">
              <input v-model="folderMode" type="radio" name="folder-mode" value="connect" class="h-4 w-4 accent-[var(--mf-primary)]" />
              {{ t('projectForm.folderConnect') }}
            </label>
            <label class="flex cursor-pointer items-center gap-2 text-[13px] text-mf-text">
              <input v-model="folderMode" type="radio" name="folder-mode" value="later" class="h-4 w-4 accent-[var(--mf-primary)]" />
              {{ t('projectForm.folderLater') }}
            </label>
          </div>

          <div v-if="folderMode !== 'later'" class="mt-3 flex flex-col gap-1">
            <label for="project-folder-path" class="text-[11px] font-medium text-mf-muted">
              {{ folderMode === 'create' ? t('projectForm.folderPathCreate') : t('projectForm.folderPathConnect') }}
            </label>
            <input
              id="project-folder-path"
              v-model="folderPath"
              type="text"
              spellcheck="false"
              :placeholder="t('projectForm.folderPathPlaceholder')"
              class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text"
            />
            <p class="text-[11px] text-mf-muted">
              {{ folderMode === 'create' ? t('projectForm.folderCreateHint') : t('projectForm.folderConnectHint') }}
            </p>
          </div>
          <p v-else class="mt-3 text-[11px] text-mf-muted">{{ t('projectForm.folderLaterHint') }}</p>
        </fieldset>
      </template>

      <p
        v-if="submitError"
        role="alert"
        class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ submitError }}
      </p>

      <div class="flex items-center justify-end gap-2">
        <button
          type="button"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
          :disabled="submitting"
          @click="emit('close')"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="submit"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          :disabled="submitting"
        >
          <i class="bx bx-save" aria-hidden="true"></i>
          {{ submitLabel }}
        </button>
      </div>
    </form>
  </ModalDialog>
</template>
