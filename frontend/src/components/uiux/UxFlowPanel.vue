<script setup lang="ts">
import { ref, watch } from 'vue'
import { UiPagesUpdate } from '../../../wailsjs/go/main/App'
import type { uiux } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'

interface FlowRow {
  from_node: string
  event: string
  to_page: string
}

const props = defineProps<{
  projectId: string
  page: uiux.Page
  pages: uiux.Page[]
  nodeKeys: string[]
}>()

const emit = defineEmits<{
  (e: 'saved', page: uiux.Page): void
}>()

const rows = ref<FlowRow[]>([])
const saving = ref(false)
const error = ref<string | null>(null)
const status = ref<string | null>(null)

function resetFromPage() {
  rows.value = (props.page.uxFlow ?? []).map((tr) => ({
    from_node: tr.from_node ?? '',
    event: tr.event ?? '',
    to_page: tr.to_page ?? '',
  }))
  error.value = null
  status.value = null
}

watch(
  () => props.page.id,
  () => resetFromPage(),
  { immediate: true },
)

function addRow() {
  rows.value.push({ from_node: '', event: 'click', to_page: '' })
}

function removeRow(index: number) {
  rows.value.splice(index, 1)
  status.value = null
}

async function save() {
  if (saving.value) return
  saving.value = true
  error.value = null
  status.value = null
  const projectId = props.projectId
  const pageId = props.page.id
  const samePage = () => props.projectId === projectId && props.page.id === pageId
  try {
    const payload = {
      name: props.page.name,
      route: props.page.route,
      description: props.page.description,
      layoutJson: props.page.layoutJson,
      responsiveRulesJson: props.page.responsiveRulesJson,
      uxFlow: rows.value.map((r) => ({
        from_node: r.from_node.trim(),
        event: r.event.trim(),
        to_page: r.to_page.trim(),
      })),
    }
    const updated = await call(UiPagesUpdate, projectId, pageId, payload as unknown as uiux.PageInput)
    // Bila halaman aktif sudah berganti saat respons tiba, jangan menimpa baris
    // halaman baru; cukup teruskan hasil agar daftar halaman proyek diperbarui.
    if (samePage()) {
      rows.value = (updated.uxFlow ?? []).map((tr) => ({
        from_node: tr.from_node ?? '',
        event: tr.event ?? '',
        to_page: tr.to_page ?? '',
      }))
      status.value = t('uiux.flow.saved')
    }
    emit('saved', updated)
  } catch (e) {
    if (samePage()) error.value = toApiError(e).message
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div data-ux-flow class="flex min-w-0 flex-col gap-3">
    <p class="text-[11px] text-mf-muted">{{ t('uiux.flow.hint') }}</p>
    <p v-if="rows.length === 0" class="text-[12px] text-mf-muted">{{ t('uiux.flow.empty') }}</p>
    <ul v-else class="flex flex-col gap-2">
      <li
        v-for="(row, idx) in rows"
        :key="idx"
        :data-transition="idx"
        class="flex flex-col gap-1.5 rounded-md border border-mf-border bg-mf-app p-2"
      >
        <label :for="'flow-from-' + idx" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.flow.fromNode') }}</label>
        <input
          :id="'flow-from-' + idx"
          v-model="row.from_node"
          type="text"
          list="uiux-node-keys"
          maxlength="64"
          spellcheck="false"
          class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[12px] text-mf-text"
        />
        <label :for="'flow-event-' + idx" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.flow.event') }}</label>
        <input
          :id="'flow-event-' + idx"
          v-model="row.event"
          type="text"
          list="uiux-flow-events"
          maxlength="40"
          class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[12px] text-mf-text"
        />
        <label :for="'flow-to-' + idx" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.flow.toPage') }}</label>
        <input
          :id="'flow-to-' + idx"
          v-model="row.to_page"
          type="text"
          list="uiux-flow-pages"
          maxlength="200"
          spellcheck="false"
          class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[12px] text-mf-text"
        />
        <button
          type="button"
          data-action="remove-transition"
          :aria-label="t('uiux.flow.remove')"
          class="inline-flex self-end items-center gap-1 rounded-md border border-mf-danger/50 px-2 py-0.5 text-[11px] font-medium text-mf-danger hover:bg-mf-danger/10"
          @click="removeRow(idx)"
        >
          <i class="bx bx-trash" aria-hidden="true"></i>
          {{ t('uiux.flow.remove') }}
        </button>
      </li>
    </ul>

    <p v-if="pages.length === 0" class="text-[11px] text-mf-muted">{{ t('uiux.flow.noPages') }}</p>
    <p v-if="error" role="alert" data-flow-error class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[12px] text-mf-danger">
      {{ error }}
    </p>
    <p v-if="status" role="status" data-flow-status class="rounded-md border border-mf-success/40 bg-mf-success/10 px-2.5 py-1.5 text-[12px] text-mf-text">
      {{ status }}
    </p>

    <div class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        data-action="add-transition"
        class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text hover:bg-mf-app"
        @click="addRow"
      >
        <i class="bx bx-plus" aria-hidden="true"></i>
        {{ t('uiux.flow.add') }}
      </button>
      <button
        type="button"
        data-action="save-flow"
        :disabled="saving"
        class="inline-flex items-center gap-1 rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60"
        @click="save"
      >
        <i class="bx bx-save" aria-hidden="true"></i>
        {{ saving ? t('uiux.flow.saving') : t('uiux.flow.save') }}
      </button>
    </div>

    <datalist id="uiux-node-keys">
      <option v-for="key in nodeKeys" :key="key" :value="key"></option>
    </datalist>
    <datalist id="uiux-flow-events">
      <option value="click"></option>
      <option value="submit"></option>
      <option value="change"></option>
      <option value="load"></option>
    </datalist>
    <datalist id="uiux-flow-pages">
      <option v-for="p in pages" :key="p.id" :value="p.route || p.id">{{ p.name }}</option>
    </datalist>
  </div>
</template>
