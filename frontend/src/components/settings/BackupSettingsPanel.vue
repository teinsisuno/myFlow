<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { t } from '../../i18n'
import { formatBytes } from '../../lib/format'
import { useBackupStore } from '../../stores/backup'
import { useAuthStore } from '../../stores/auth'
import { useProjectStore } from '../../stores/project'
import { useTasksStore } from '../../stores/tasks'
import { useAgentStore } from '../../stores/agent'
import type { backup } from '../../../wailsjs/go/models'
import ModalDialog from '../common/ModalDialog.vue'

const store = useBackupStore()
const auth = useAuthStore()
const projectStore = useProjectStore()
const tasksStore = useTasksStore()
const agentStore = useAgentStore()
const router = useRouter()

const autoEnabled = ref(true)
const intervalHours = ref('24')
const retention = ref('7')
const createdFile = ref<string | null>(null)

const confirmDelete = ref<backup.Item | null>(null)
const confirmRestoreOpen = ref(false)
const confirmInput = ref('')
const resultOpen = ref(false)

watch(
  () => store.settings,
  (st) => {
    if (!st) return
    autoEnabled.value = st.autoEnabled
    intervalHours.value = String(st.intervalHours)
    retention.value = String(st.retention)
  },
  { immediate: true },
)

const confirmMatches = computed(() => {
  const count = store.validation?.projectCount
  return count !== undefined && confirmInput.value.trim() === String(count)
})

onMounted(() => {
  void store.load(true)
})

function joinPath(folder: string, file: string): string {
  return `${folder.replace(/[\\/]+$/, '')}/${file}`
}

function kindLabel(kind: string): string {
  switch (kind) {
    case 'manual':
      return t('settings.backup.kindManual')
    case 'auto':
      return t('settings.backup.kindAuto')
    case 'pre_restore':
      return t('settings.backup.kindPreRestore')
    default:
      return t('settings.backup.kindUnknown')
  }
}

function formatDate(iso: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString()
}

async function createBackup() {
  createdFile.value = null
  const item = await store.create()
  if (item) {
    createdFile.value = item.file
  }
}

async function saveSettings() {
  store.settingsSaved = false
  const interval = Number.parseInt(intervalHours.value, 10)
  const keep = Number.parseInt(retention.value, 10)
  await store.saveSettings({
    autoEnabled: autoEnabled.value,
    intervalHours: Number.isFinite(interval) ? interval : 0,
    retention: Number.isFinite(keep) ? keep : 0,
  })
}

async function pickFile() {
  await store.pickAndValidate()
}

async function validateItem(item: backup.Item) {
  if (!store.settings?.folder) return
  await store.validate(joinPath(store.settings.folder, item.file))
}

function openRestoreConfirm() {
  confirmInput.value = ''
  confirmRestoreOpen.value = true
}

async function submitRestore() {
  if (!store.validation || !confirmMatches.value) return
  const ok = await store.restore(store.validation.path, confirmInput.value.trim())
  if (ok) {
    confirmRestoreOpen.value = false
    resultOpen.value = true
  }
}

function closeResult() {
  resultOpen.value = false
  store.clearValidation()
}

async function askDelete(item: backup.Item) {
  confirmDelete.value = item
}

async function submitDelete() {
  if (!confirmDelete.value) return
  const ok = await store.remove(confirmDelete.value.file, true)
  if (ok) confirmDelete.value = null
}

async function relogin() {
  resultOpen.value = false
  store.reset()
  projectStore.reset()
  tasksStore.reset()
  agentStore.reset()
  await auth.refresh()
  await router.replace({ name: 'login' })
}
</script>

<template>
  <div
    role="tabpanel"
    :aria-label="t('settings.tabs.backup')"
    class="flex max-w-5xl flex-col gap-5"
  >
    <div>
      <h3 class="text-[15px] font-semibold text-mf-text">{{ t('settings.backup.title') }}</h3>
      <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.backup.description') }}</p>
    </div>

    <p
      v-if="store.actionError"
      role="alert"
      data-backup-action-error
      class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
    >
      {{ store.actionError }}
    </p>

    <p v-if="store.loading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
      <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
      {{ t('settings.backup.loading') }}
    </p>
    <div
      v-else-if="store.error"
      role="alert"
      class="rounded-lg border border-mf-danger/40 bg-mf-surface p-4 text-[13px]"
    >
      <p class="font-medium text-mf-danger">{{ t('settings.backup.loadError') }}</p>
      <p class="mt-1 break-words text-mf-text">{{ store.error }}</p>
      <button
        type="button"
        class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
        @click="store.load(true)"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else>
      <!-- Folder & backup sekarang -->
      <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <dl class="grid grid-cols-1 gap-x-6 gap-y-2 text-[13px] sm:grid-cols-[160px_1fr]">
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.folderLabel') }}</dt>
          <dd class="break-all font-mono text-[12px] text-mf-text" data-backup-folder>
            {{ store.settings?.folder || '—' }}
          </dd>
        </dl>
        <div class="mt-3 flex flex-wrap items-center gap-3">
          <button
            type="button"
            data-action="backup-create"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
            :disabled="store.creating"
            @click="createBackup"
          >
            <i class="bx bx-plus-circle" aria-hidden="true"></i>
            {{ store.creating ? t('settings.backup.creating') : t('settings.backup.createNow') }}
          </button>
          <p
            v-if="createdFile"
            role="status"
            data-backup-created
            class="text-[13px] text-mf-success"
          >
            {{ t('settings.backup.createSuccess', { file: createdFile }) }}
          </p>
        </div>
      </section>

      <!-- Pengaturan auto backup -->
      <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.backup.settingsTitle') }}</h4>
        <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.backup.settingsDesc') }}</p>
        <p class="mt-2 text-[12px] text-mf-muted">
          {{
            store.settings?.lastAutoAt
              ? t('settings.backup.lastAuto', { time: formatDate(store.settings.lastAutoAt) })
              : t('settings.backup.lastAutoNever')
          }}
        </p>
        <div class="mt-3 flex flex-col gap-3">
          <label class="flex cursor-pointer items-center gap-2 text-[13px] text-mf-text">
            <input
              v-model="autoEnabled"
              type="checkbox"
              data-backup-auto-toggle
              class="h-4 w-4 accent-[var(--mf-primary)]"
            />
            {{ t('settings.backup.autoEnabled') }}
          </label>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label class="flex flex-col gap-1 text-[13px] text-mf-text">
              <span class="text-[12px] font-medium text-mf-muted">{{ t('settings.backup.intervalLabel') }}</span>
              <input
                v-model="intervalHours"
                type="number"
                min="1"
                max="720"
                data-backup-interval
                class="w-32 rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 font-mono text-[13px] text-mf-text"
              />
              <span class="text-[11px] text-mf-muted">{{ t('settings.backup.intervalHint') }}</span>
            </label>
            <label class="flex flex-col gap-1 text-[13px] text-mf-text">
              <span class="text-[12px] font-medium text-mf-muted">{{ t('settings.backup.retentionLabel') }}</span>
              <input
                v-model="retention"
                type="number"
                min="1"
                max="100"
                data-backup-retention
                class="w-32 rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 font-mono text-[13px] text-mf-text"
              />
              <span class="text-[11px] text-mf-muted">{{ t('settings.backup.retentionHint') }}</span>
            </label>
          </div>
          <div class="flex flex-wrap items-center gap-3">
            <button
              type="button"
              data-action="backup-settings-save"
              class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-50"
              :disabled="store.savingSettings"
              @click="saveSettings"
            >
              {{ store.savingSettings ? t('settings.backup.savingSettings') : t('settings.backup.saveSettings') }}
            </button>
            <span v-if="store.settingsSaved" role="status" data-backup-settings-saved class="text-[13px] text-mf-success">
              {{ t('settings.backup.settingsSaved') }}
            </span>
            <span v-if="store.settingsError" role="alert" data-backup-settings-error class="text-[13px] text-mf-danger">
              {{ store.settingsError }}
            </span>
          </div>
        </div>
      </section>

      <!-- Daftar backup -->
      <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.backup.listTitle') }}</h4>
        <p class="mt-0.5 text-[13px] text-mf-muted">
          {{ t('settings.backup.listDesc', { retention: store.settings?.retention ?? 7 }) }}
        </p>

        <div
          v-if="store.backups.length === 0"
          class="mt-4 rounded-md border border-dashed border-mf-border px-4 py-6 text-center"
          data-backup-empty
        >
          <p class="text-[13px] font-medium text-mf-text">{{ t('settings.backup.emptyTitle') }}</p>
          <p class="mt-1 text-[12px] text-mf-muted">{{ t('settings.backup.emptyDesc') }}</p>
        </div>

        <ul v-else class="mt-3 flex flex-col gap-2">
          <li
            v-for="item in store.backups"
            :key="item.file"
            data-backup-item
            :data-backup-file="item.file"
            :data-backup-kind="item.kind"
            class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app/40 px-3 py-2.5 sm:flex-row sm:items-center sm:justify-between"
          >
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <span
                  class="rounded px-1.5 py-0.5 text-[11px] font-medium"
                  :class="{
                    'bg-mf-primary/15 text-mf-primary': item.kind === 'manual',
                    'bg-mf-success/15 text-mf-success': item.kind === 'auto',
                    'bg-mf-inspect/15 text-mf-inspect': item.kind === 'pre_restore',
                  }"
                >
                  {{ kindLabel(item.kind) }}
                </span>
                <span class="truncate font-mono text-[12.5px] text-mf-text">{{ item.file }}</span>
              </div>
              <p class="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[11.5px] text-mf-muted">
                <span>{{ t('settings.backup.createdAtLabel') }}: {{ formatDate(item.createdAt) }}</span>
                <span>{{ t('settings.backup.sizeLabel') }}: {{ formatBytes(item.sizeBytes) }}</span>
                <span>{{ t('settings.backup.projectsLabel', { count: item.projectCount }) }}</span>
                <span>{{ t('settings.backup.schemaLabel', { version: item.schemaVersion || '—' }) }}</span>
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button
                type="button"
                data-action="backup-item-restore"
                class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2.5 py-1 text-[12.5px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-50"
                :disabled="store.validating || store.restoring"
                @click="validateItem(item)"
              >
                <i class="bx bx-undo" aria-hidden="true"></i>
                {{ t('settings.backup.restore') }}
              </button>
              <button
                type="button"
                data-action="backup-item-delete"
                class="inline-flex items-center gap-1 rounded-md border border-mf-danger/40 px-2.5 py-1 text-[12.5px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-50"
                :disabled="store.deletingFile === item.file"
                @click="askDelete(item)"
              >
                <i class="bx bx-trash" aria-hidden="true"></i>
                {{ t('settings.backup.delete') }}
              </button>
            </div>
          </li>
        </ul>
      </section>

      <!-- Restore dari file lain -->
      <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.backup.restoreSectionTitle') }}</h4>
        <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.backup.restoreSectionDesc') }}</p>
        <div class="mt-3">
          <button
            type="button"
            data-action="backup-pick-file"
            class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-50"
            :disabled="store.validating"
            @click="pickFile"
          >
            <i class="bx bx-folder-open" aria-hidden="true"></i>
            {{ store.validating ? t('settings.backup.validating') : t('settings.backup.pickFile') }}
          </button>
        </div>
        <p
          v-if="store.validateError"
          role="alert"
          data-backup-validate-error
          class="mt-3 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ store.validateError }}
        </p>
      </section>

      <!-- Hasil validasi -->
      <section
        v-if="store.validation"
        data-restore-validation
        class="rounded-lg border border-mf-success/40 bg-mf-surface p-4"
      >
        <div class="flex flex-wrap items-center gap-2">
          <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.backup.validationTitle') }}</h4>
          <span class="rounded bg-mf-success/15 px-1.5 py-0.5 text-[11px] font-medium text-mf-success">
            {{ t('settings.backup.validBadge') }}
          </span>
          <span class="text-[12px] text-mf-muted">{{ t('settings.backup.validationIntegrity') }}</span>
        </div>
        <dl class="mt-3 grid grid-cols-1 gap-x-6 gap-y-2 text-[13px] sm:grid-cols-[170px_1fr]">
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.validationFile') }}</dt>
          <dd class="break-all font-mono text-[12px] text-mf-text">{{ store.validation.file }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.validationSource') }}</dt>
          <dd class="text-mf-text">
            {{
              store.validation.manifestMatched
                ? t('settings.backup.validationSourceManifest')
                : t('settings.backup.validationSourceExternal')
            }}
          </dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.validationKind') }}</dt>
          <dd class="text-mf-text">{{ store.validation.kind ? kindLabel(store.validation.kind) : '—' }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.validationCreated') }}</dt>
          <dd class="text-mf-text">{{ formatDate(store.validation.createdAt) }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.validationSize') }}</dt>
          <dd class="text-mf-text">{{ formatBytes(store.validation.sizeBytes) }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.validationSchema') }}</dt>
          <dd class="font-mono text-[12px] text-mf-text">
            v{{ store.validation.schemaVersion }} / v{{ store.validation.latestSchemaVersion }}
          </dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.validationProjects') }}</dt>
          <dd class="text-mf-text" data-restore-project-count>{{ store.validation.projectCount }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.backup.validationChecksum') }}</dt>
          <dd class="break-all font-mono text-[11.5px] text-mf-text">{{ store.validation.sha256 }}</dd>
        </dl>
        <div class="mt-4">
          <button
            type="button"
            data-action="backup-restore-open"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90"
            @click="openRestoreConfirm"
          >
            <i class="bx bx-undo" aria-hidden="true"></i>
            {{ t('settings.backup.restoreAction') }}
          </button>
        </div>
      </section>
    </template>

    <!-- Modal konfirmasi restore -->
    <ModalDialog
      v-if="confirmRestoreOpen && store.validation"
      :title="t('settings.backup.restoreTitle')"
      @close="confirmRestoreOpen = false"
    >
      <div class="flex flex-col gap-3 text-[13px] text-mf-text">
        <p class="rounded-md border border-mf-inspect/40 bg-mf-inspect/10 px-3 py-2 text-[12.5px]">
          {{ t('settings.backup.restoreWarning') }}
        </p>
        <p class="font-mono text-[12px] text-mf-muted">{{ store.validation.path }}</p>
        <p>
          {{ t('settings.backup.projectsLabel', { count: store.validation.projectCount }) }} ·
          {{ t('settings.backup.schemaLabel', { version: store.validation.schemaVersion }) }}
        </p>
        <label class="flex flex-col gap-1">
          <span class="text-[12px] font-medium text-mf-muted">
            {{ t('settings.backup.restoreConfirmLabel', { count: store.validation.projectCount }) }}
          </span>
          <input
            v-model="confirmInput"
            type="text"
            inputmode="numeric"
            data-restore-confirm-input
            :placeholder="t('settings.backup.restoreConfirmPlaceholder')"
            class="w-40 rounded-md border border-mf-border bg-mf-app px-2.5 py-1.5 font-mono text-[13px] text-mf-text"
          />
          <span
            v-if="confirmInput.trim() !== '' && !confirmMatches"
            data-restore-confirm-mismatch
            class="text-[12px] text-mf-danger"
          >
            {{ t('settings.backup.restoreConfirmMismatch') }}
          </span>
        </label>
        <p
          v-if="store.restoreError"
          role="alert"
          data-restore-error
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ store.restoreError }}
        </p>
      </div>
      <template #footer>
        <button
          type="button"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
          :disabled="store.restoring"
          @click="confirmRestoreOpen = false"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          data-action="restore-confirm-submit"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-50"
          :disabled="!confirmMatches || store.restoring"
          @click="submitRestore"
        >
          {{ store.restoring ? t('settings.backup.restoring') : t('settings.backup.restoreConfirmButton') }}
        </button>
      </template>
    </ModalDialog>

    <!-- Modal hasil restore -->
    <ModalDialog
      v-if="resultOpen && store.restoreResult"
      :title="t('settings.backup.restoreSuccessTitle')"
      @close="closeResult"
    >
      <div class="flex flex-col gap-3 text-[13px] text-mf-text">
        <p class="text-mf-success">
          {{ t('settings.backup.restoreSuccessDesc', { file: store.restoreResult.restoredFrom }) }}
        </p>
        <p>{{ t('settings.backup.restoredProjects', { count: store.restoreResult.projectCount }) }}</p>
        <p class="break-all font-mono text-[12px] text-mf-muted" data-restore-pre-backup>
          {{ t('settings.backup.preRestoreCreated', { file: store.restoreResult.preRestoreBackup.file }) }}
        </p>
        <div
          v-if="store.restoreResult.providersKeyInvalid && store.restoreResult.providersKeyInvalid.length > 0"
          data-restore-invalid-keys
          class="rounded-md border border-mf-inspect/40 bg-mf-inspect/10 px-3 py-2 text-[12.5px]"
        >
          <p class="font-medium">{{ t('settings.backup.invalidKeysTitle') }}</p>
          <p class="mt-1">
            {{ t('settings.backup.invalidKeysDesc', { names: store.restoreResult.providersKeyInvalid.join(', ') }) }}
          </p>
        </div>
        <p class="rounded-md border border-mf-border bg-mf-app/60 px-3 py-2 text-[12.5px]">
          {{ t('settings.backup.reloginDesc') }}
        </p>
      </div>
      <template #footer>
        <button
          type="button"
          data-action="restore-relogin"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90"
          @click="relogin"
        >
          {{ t('settings.backup.reloginButton') }}
        </button>
      </template>
    </ModalDialog>

    <!-- Modal konfirmasi hapus -->
    <ModalDialog
      v-if="confirmDelete"
      :title="t('settings.backup.deleteTitle')"
      @close="confirmDelete = null"
    >
      <p class="text-[13px] text-mf-text">
        {{ t('settings.backup.deleteConfirm', { file: confirmDelete.file }) }}
      </p>
      <p
        v-if="store.actionError"
        role="alert"
        class="mt-3 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ store.actionError }}
      </p>
      <template #footer>
        <button
          type="button"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
          @click="confirmDelete = null"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          data-action="confirm-dialog-submit"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-danger px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 disabled:opacity-50"
          :disabled="store.deletingFile === confirmDelete.file"
          @click="submitDelete"
        >
          {{ t('settings.backup.deleteConfirmButton') }}
        </button>
      </template>
    </ModalDialog>
  </div>
</template>
