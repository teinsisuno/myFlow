<script setup lang="ts">
import { ref, watch } from 'vue'
import { UiPageVersionsRestore } from '../../../wailsjs/go/main/App'
import type { uiux } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{
  projectId: string
  pageId: string
  versions: uiux.Version[]
  loading: boolean
  error: string | null
}>()

const emit = defineEmits<{
  (e: 'restored', pageId: string, version: number, result: uiux.SaveResult): void
  (e: 'retry'): void
}>()

const expandedVersion = ref<number | null>(null)
const restoreTarget = ref<uiux.Version | null>(null)
const restoreNote = ref('')
const restoring = ref(false)
const restoreError = ref<string | null>(null)
let restoreSeq = 0

watch(
  () => props.pageId,
  () => {
    restoreSeq++
    expandedVersion.value = null
    restoreTarget.value = null
    restoreError.value = null
    restoring.value = false
  },
)

function toggleView(version: number) {
  expandedVersion.value = expandedVersion.value === version ? null : version
}

function openRestore(v: uiux.Version) {
  if (restoring.value) return
  restoreError.value = null
  restoreNote.value = ''
  restoreTarget.value = v
}

function closeRestore() {
  // Dialog tidak boleh ditutup selama permintaan pemulihan masih berjalan.
  if (restoring.value) return
  restoreTarget.value = null
  restoreError.value = null
}

async function confirmRestore() {
  const target = restoreTarget.value
  if (!target || restoring.value) return
  const projectId = props.projectId
  const pageId = props.pageId
  const seq = ++restoreSeq
  const samePage = () => seq === restoreSeq && props.projectId === projectId && props.pageId === pageId
  restoring.value = true
  restoreError.value = null
  try {
    const result = await call(UiPageVersionsRestore, projectId, pageId, target.version, restoreNote.value.trim())
    if (samePage()) {
      restoreTarget.value = null
      restoring.value = false
    }
    emit('restored', pageId, target.version, result)
  } catch (e) {
    if (samePage()) {
      restoreError.value = toApiError(e).message
      restoring.value = false
    }
  }
}
</script>

<template>
  <div data-version-history class="flex min-w-0 flex-col gap-2">
    <p v-if="loading" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
      {{ t('uiux.versions.loading') }}
    </p>
    <div v-else-if="error" class="flex flex-col gap-2">
      <p role="alert" class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[12px] text-mf-danger">{{ error }}</p>
      <button type="button" data-action="retry-versions" class="self-start rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text hover:bg-mf-app" @click="emit('retry')">
        {{ t('common.retry') }}
      </button>
    </div>
    <p v-else-if="versions.length === 0" class="text-[12px] text-mf-muted">{{ t('uiux.versions.empty') }}</p>
    <ul v-else class="flex flex-col gap-2">
      <li
        v-for="(v, idx) in versions"
        :key="v.id"
        :data-version="v.version"
        class="rounded-md border border-mf-border bg-mf-app p-2.5"
      >
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="min-w-0">
            <p class="flex items-center gap-1.5 text-[12px] font-semibold text-mf-text">
              {{ t('uiux.versions.version', { version: v.version }) }}
              <span
                v-if="idx === 0"
                data-version-current
                class="rounded-full border border-mf-primary/50 bg-mf-primary/10 px-1.5 text-[10px] font-medium text-mf-primary"
              >
                {{ t('uiux.versions.current') }}
              </span>
            </p>
            <p class="break-words text-[11px] text-mf-muted">
              {{ v.note || t('uiux.inspector.none') }} · {{ t('uiux.versions.authoredBy', { author: v.author }) }} ·
              {{ v.createdAt }} · {{ t('uiux.versions.nodeCount', { count: v.nodes.length }) }}
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              data-action="view-version"
              class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-surface"
              @click="toggleView(v.version)"
            >
              {{ expandedVersion === v.version ? t('uiux.versions.hide') : t('uiux.versions.view') }}
            </button>
            <button
              type="button"
              data-action="restore-version"
              class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-surface"
              @click="openRestore(v)"
            >
              {{ t('uiux.versions.restore') }}
            </button>
          </div>
        </div>
        <pre
          v-if="expandedVersion === v.version"
          data-version-html
          class="mt-2 max-h-40 overflow-auto rounded bg-mf-surface p-2 font-mono text-[11px] text-mf-text"
        >{{ v.html }}</pre>
      </li>
    </ul>

    <ModalDialog
      v-if="restoreTarget"
      :title="t('uiux.versions.restoreTitle', { version: restoreTarget.version })"
      @close="closeRestore"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">
          {{ t('uiux.versions.restoreConfirm', { version: restoreTarget.version }) }}
        </p>
        <div class="flex flex-col gap-1">
          <label for="restore-note" class="text-[11px] font-medium text-mf-muted">
            {{ t('uiux.versions.restoreNoteLabel') }}
          </label>
          <input
            id="restore-note"
            v-model="restoreNote"
            type="text"
            maxlength="300"
            :placeholder="t('uiux.versions.restoreNotePlaceholder')"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <p
          v-if="restoreError"
          role="alert"
          data-restore-error
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ t('uiux.versions.restoreError') }} {{ restoreError }}
        </p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="cancel-restore"
            :disabled="restoring"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-60"
            @click="closeRestore"
          >
            {{ t('uiux.versions.cancel') }}
          </button>
          <button
            type="button"
            data-action="confirm-restore"
            :disabled="restoring"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="confirmRestore"
          >
            {{ restoring ? t('uiux.versions.restoring') : t('uiux.versions.restoreSubmit') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </div>
</template>
