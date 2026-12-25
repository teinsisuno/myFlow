<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { versioning } from '../../../wailsjs/go/models'
import { t } from '../../i18n'
import { useUiStore } from '../../stores/ui'
import { useVersioningStore } from '../../stores/versioning'
import ModalDialog from '../common/ModalDialog.vue'

const props = defineProps<{ projectId: string }>()

const emit = defineEmits<{
  (e: 'changed'): void
  (e: 'close'): void
}>()

const store = useVersioningStore()
const ui = useUiStore()

const note = ref('')
const createdNotice = ref<string | null>(null)
const fromId = ref('')
const toId = ref('')
const restoreTarget = ref<versioning.Snapshot | null>(null)

watch(
  () => props.projectId,
  (pid) => {
    note.value = ''
    createdNotice.value = null
    fromId.value = ''
    toId.value = ''
    restoreTarget.value = null
    void store.load(pid, true)
  },
  { immediate: true },
)

watch(
  () => store.snapshots,
  (list) => {
    const ids = list.map((s) => s.id)
    if (!ids.includes(fromId.value)) fromId.value = list[1]?.id ?? list[0]?.id ?? ''
    if (!ids.includes(toId.value) || toId.value === fromId.value) {
      toId.value = list.find((s) => s.id !== fromId.value)?.id ?? ''
    }
  },
  { immediate: true },
)

const canCompare = computed(
  () => fromId.value !== '' && toId.value !== '' && fromId.value !== toId.value && !store.diffLoading,
)

function formatTime(iso: string): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  try {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date)
  } catch {
    return iso
  }
}

function shortHash(hash: string): string {
  if (hash.startsWith('sha256:')) return hash.slice(0, 19) + '…'
  return hash.length > 16 ? hash.slice(0, 16) + '…' : hash
}

function snapshotNote(snap: versioning.Snapshot): string {
  return snap.note.trim() !== '' ? snap.note : t('versioning.noNote')
}

function countLabel(snap: versioning.Snapshot): string {
  const c = snap.counts ?? {}
  return t('versioning.counts', {
    requirements: c.requirements ?? 0,
    design_tokens: c.design_tokens ?? 0,
    ui_pages: c.ui_pages ?? 0,
  })
}

function changeLabel(type: string): string {
  if (type === 'added') return t('versioning.changeAdded')
  if (type === 'removed') return t('versioning.changeRemoved')
  return t('versioning.changeChanged')
}

async function onCreate() {
  if (store.busy) return
  createdNotice.value = null
  const created = await store.create(note.value.trim())
  if (created) {
    note.value = ''
    createdNotice.value = t('versioning.created', { hash: shortHash(created.hash) })
    emit('changed')
  }
}

async function onCompare() {
  if (!canCompare.value) return
  await store.compare(fromId.value, toId.value)
}

function askRestore(snap: versioning.Snapshot) {
  restoreTarget.value = snap
}

function closeRestore() {
  if (store.busy === 'restore') return
  restoreTarget.value = null
}

function confirmRestore() {
  const target = restoreTarget.value
  if (!target || store.busy) return
  restoreTarget.value = null
  // Restore adalah protected action (approval): jalankan di store lalu tutup
  // dialog dan buka Activity Panel agar pengguna dapat menyetujui/menolak.
  void store.restore(target.id)
  ui.openActivityPanel()
  emit('close')
}
</script>

<template>
  <div data-snapshots-panel class="flex min-w-0 flex-col gap-4">
    <!-- Buat snapshot -->
    <section data-snapshot-create class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app p-3">
      <h3 class="text-[13px] font-semibold text-mf-text">{{ t('versioning.createTitle') }}</h3>
      <p class="text-[11px] text-mf-muted">{{ t('versioning.createHint') }}</p>
      <label for="snapshot-note" class="text-[11px] font-medium text-mf-muted">
        {{ t('versioning.noteLabel') }}
      </label>
      <div class="flex flex-wrap items-end gap-2">
        <input
          id="snapshot-note"
          v-model="note"
          type="text"
          maxlength="500"
          :placeholder="t('versioning.notePlaceholder')"
          class="min-w-[220px] flex-1 rounded-md border border-mf-border bg-mf-surface px-2.5 py-1.5 text-[12px] text-mf-text"
          @keydown.enter.prevent="onCreate"
        />
        <button
          type="button"
          data-action="snapshot-create"
          :disabled="store.busy !== null"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          @click="onCreate"
        >
          <i class="bx bx-camera" aria-hidden="true"></i>
          {{ store.busy === 'create' ? t('versioning.creating') : t('versioning.createButton') }}
        </button>
      </div>
      <p
        v-if="createdNotice"
        role="status"
        data-snapshot-notice
        class="rounded-md border border-mf-success/40 bg-mf-success/10 px-2.5 py-1.5 text-[11px] text-mf-text"
      >
        {{ createdNotice }}
      </p>
    </section>

    <p
      v-if="store.actionError"
      role="alert"
      data-snapshot-action-error
      class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
    >
      {{ store.actionError }}
    </p>
    <p
      v-if="store.waitingApproval"
      role="status"
      data-snapshot-approval-waiting
      class="flex items-center gap-2 rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-3 py-2 text-[12px] text-mf-text"
    >
      <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
      {{ t('versioning.restoreWaiting') }}
    </p>
    <p
      v-if="store.lastRestore"
      role="status"
      data-snapshot-restore-done
      class="rounded-md border border-mf-success/40 bg-mf-success/10 px-3 py-2 text-[12px] text-mf-text"
    >
      {{ t('versioning.restoreDone', { hash: shortHash(store.lastRestore.preRestoreSnapshot.hash) }) }}
    </p>

    <!-- Daftar snapshot -->
    <section data-snapshot-list class="flex flex-col gap-2 rounded-md border border-mf-border p-3">
      <div class="flex items-center justify-between gap-2">
        <h3 class="text-[13px] font-semibold text-mf-text">{{ t('versioning.listTitle') }}</h3>
        <span class="font-mono text-[11px] text-mf-muted">{{ store.snapshots.length }}</span>
      </div>
      <p v-if="store.loading && !store.loaded" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
        {{ t('versioning.loading') }}
      </p>
      <div
        v-else-if="store.error"
        role="alert"
        data-snapshot-error
        class="flex flex-wrap items-center justify-between gap-2 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
      >
        <span class="break-words">{{ t('versioning.loadError') }} {{ store.error }}</span>
        <button
          type="button"
          data-action="snapshot-retry"
          class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-app"
          @click="store.refresh()"
        >
          {{ t('common.retry') }}
        </button>
      </div>
      <p v-else-if="store.snapshots.length === 0" data-snapshot-empty class="text-[12px] text-mf-muted">
        {{ t('versioning.empty') }}
      </p>
      <ul v-else class="flex flex-col divide-y divide-mf-border">
        <li
          v-for="snap in store.snapshots"
          :key="snap.id"
          data-snapshot-id
          :data-snapshot-hash="snap.hash"
          class="flex flex-wrap items-start justify-between gap-2 py-2"
        >
          <div class="min-w-0 flex-1">
            <p class="break-words text-[12px] font-medium text-mf-text">{{ snapshotNote(snap) }}</p>
            <p class="font-mono text-[10px] text-mf-muted">
              {{ shortHash(snap.hash) }} · {{ formatTime(snap.createdAt) }} ·
              {{ t('versioning.author', { author: snap.author }) }}
            </p>
            <p class="text-[11px] text-mf-muted">{{ countLabel(snap) }}</p>
          </div>
          <button
            type="button"
            data-action="snapshot-restore"
            :disabled="store.busy !== null"
            class="shrink-0 rounded-md border border-mf-inspect/60 px-2 py-0.5 text-[11px] font-medium text-mf-inspect hover:bg-mf-inspect/10 disabled:opacity-60"
            @click="askRestore(snap)"
          >
            {{ t('versioning.restore') }}
          </button>
        </li>
      </ul>
    </section>

    <!-- Diff antar snapshot -->
    <section data-snapshot-diff-section class="flex flex-col gap-2 rounded-md border border-mf-border p-3">
      <h3 class="text-[13px] font-semibold text-mf-text">{{ t('versioning.diffTitle') }}</h3>
      <div class="flex flex-wrap items-end gap-2">
        <div class="flex min-w-[170px] flex-1 flex-col gap-1">
          <label for="snapshot-diff-from" class="text-[11px] font-medium text-mf-muted">
            {{ t('versioning.fromLabel') }}
          </label>
          <select
            id="snapshot-diff-from"
            v-model="fromId"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
          >
            <option value="">—</option>
            <option v-for="s in store.snapshots" :key="s.id" :value="s.id">
              {{ snapshotNote(s) }} · {{ shortHash(s.hash) }}
            </option>
          </select>
        </div>
        <div class="flex min-w-[170px] flex-1 flex-col gap-1">
          <label for="snapshot-diff-to" class="text-[11px] font-medium text-mf-muted">
            {{ t('versioning.toLabel') }}
          </label>
          <select
            id="snapshot-diff-to"
            v-model="toId"
            class="rounded-md border border-mf-border bg-mf-app px-2 py-1.5 text-[12px] text-mf-text"
          >
            <option value="">—</option>
            <option v-for="s in store.snapshots" :key="s.id" :value="s.id">
              {{ snapshotNote(s) }} · {{ shortHash(s.hash) }}
            </option>
          </select>
        </div>
        <button
          type="button"
          data-action="snapshot-diff"
          :disabled="!canCompare"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
          @click="onCompare"
        >
          {{ store.diffLoading ? t('versioning.diffLoading') : t('versioning.diffButton') }}
        </button>
      </div>
      <p v-if="!canCompare && !store.diffLoading" class="text-[11px] text-mf-muted">
        {{ t('versioning.diffSamePrompt') }}
      </p>
      <p v-if="store.diffError" role="alert" data-snapshot-diff-error class="text-[12px] text-mf-danger">
        {{ store.diffError }}
      </p>
      <div
        v-if="store.diff"
        data-snapshot-diff
        class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app p-2.5"
      >
        <p data-snapshot-diff-summary class="text-[12px] font-medium text-mf-text">
          {{
            t('versioning.diffSummary', {
              added: store.diff.added,
              removed: store.diff.removed,
              changed: store.diff.changed,
            })
          }}
        </p>
        <p v-if="store.diff.changes.length === 0" class="text-[12px] text-mf-muted">
          {{ t('versioning.diffEmpty') }}
        </p>
        <ul v-else class="flex max-h-56 flex-col gap-1 overflow-y-auto">
          <li
            v-for="(ch, idx) in store.diff.changes"
            :key="ch.entityType + ':' + ch.entityId + ':' + idx"
            data-snapshot-change
            :data-change-type="ch.changeType"
            :data-entity-type="ch.entityType"
            class="flex flex-wrap items-center gap-2 rounded border border-mf-border bg-mf-surface px-2 py-1 text-[11px]"
          >
            <span
              class="shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-medium"
              :class="
                ch.changeType === 'added'
                  ? 'border-mf-success/50 bg-mf-success/10 text-mf-success'
                  : ch.changeType === 'removed'
                    ? 'border-mf-danger/50 bg-mf-danger/10 text-mf-danger'
                    : 'border-mf-inspect/50 bg-mf-inspect/10 text-mf-inspect'
              "
            >
              {{ changeLabel(ch.changeType) }}
            </span>
            <span class="font-mono text-[10px] text-mf-muted">{{ ch.entityType }}</span>
            <span class="min-w-0 flex-1 break-words text-mf-text">{{ ch.summary }}</span>
          </li>
        </ul>
      </div>
    </section>

    <ModalDialog
      v-if="restoreTarget"
      :title="t('versioning.restoreTitle')"
      @close="closeRestore"
    >
      <div class="flex flex-col gap-3">
        <p class="text-[13px] text-mf-text">
          {{
            t('versioning.restoreBody', {
              note: snapshotNote(restoreTarget),
              time: formatTime(restoreTarget.createdAt),
            })
          }}
        </p>
        <p class="font-mono text-[11px] text-mf-muted">{{ shortHash(restoreTarget.hash) }}</p>
        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            data-action="snapshot-restore-cancel"
            :disabled="store.busy === 'restore'"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[12px] font-medium text-mf-text hover:bg-mf-app disabled:opacity-60"
            @click="closeRestore"
          >
            {{ t('versioning.cancel') }}
          </button>
          <button
            type="button"
            data-action="snapshot-restore-confirm"
            :disabled="store.busy === 'restore'"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
            @click="confirmRestore"
          >
            {{ t('versioning.restoreConfirm') }}
          </button>
        </div>
      </div>
    </ModalDialog>
  </div>
</template>
