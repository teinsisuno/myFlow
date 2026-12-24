<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import {
  UiNodeInteractionsCreate,
  UiNodeInteractionsDelete,
  UiNodeInteractionsUpdate,
  UiNodeStatesCreate,
  UiNodeStatesDelete,
  UiNodeStatesUpdate,
} from '../../../wailsjs/go/main/App'
import type { uiux } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'

const props = defineProps<{
  projectId: string
  node: uiux.Node | null
  states: uiux.NodeState[]
  interactions: uiux.Interaction[]
}>()

const emit = defineEmits<{ (e: 'changed'): void }>()

const STATES = ['default', 'hover', 'focus', 'active', 'disabled', 'loading', 'empty', 'success', 'error'] as const
const EVENTS = ['click', 'submit', 'change', 'load'] as const
const EFFECTS = ['navigate', 'api_call', 'show_modal', 'validate'] as const
const MAX_SPEC_LEN = 10000

// --- State UX ---
const stateForm = reactive({ state: 'default', specJson: '{}' })
const stateError = ref<string | null>(null)
const stateBusy = ref(false)
const editingStateId = ref<string | null>(null)
const editStateForm = reactive({ state: 'default', specJson: '{}' })
const deletingStateId = ref<string | null>(null)

// --- Interaksi ---
const interactionForm = reactive({ event: 'click', effectType: 'navigate', target: '', specJson: '{}' })
const interactionError = ref<string | null>(null)
const interactionBusy = ref(false)
const editingInteractionId = ref<string | null>(null)
const editInteractionForm = reactive({ event: 'click', effectType: 'navigate', target: '', specJson: '{}' })
const deletingInteractionId = ref<string | null>(null)

function resetForms() {
  stateForm.state = 'default'
  stateForm.specJson = '{}'
  stateError.value = null
  stateBusy.value = false
  editingStateId.value = null
  deletingStateId.value = null

  interactionForm.event = 'click'
  interactionForm.effectType = 'navigate'
  interactionForm.target = ''
  interactionForm.specJson = '{}'
  interactionError.value = null
  interactionBusy.value = false
  editingInteractionId.value = null
  deletingInteractionId.value = null
}

watch(
  () => props.node?.id ?? '',
  () => resetForms(),
)

async function createState() {
  const node = props.node
  if (!node || stateBusy.value) return
  stateError.value = null
  stateBusy.value = true
  try {
    await call(UiNodeStatesCreate, props.projectId, node.id, {
      state: stateForm.state,
      specJson: stateForm.specJson,
    } as unknown as uiux.StateInput)
    stateForm.state = 'default'
    stateForm.specJson = '{}'
    emit('changed')
  } catch (e) {
    stateError.value = toApiError(e).message
  } finally {
    stateBusy.value = false
  }
}

function startEditState(st: uiux.NodeState) {
  stateError.value = null
  deletingStateId.value = null
  editingStateId.value = st.id
  editStateForm.state = st.state
  editStateForm.specJson = st.specJson || '{}'
}

async function saveEditState() {
  const node = props.node
  const id = editingStateId.value
  if (!node || !id || stateBusy.value) return
  stateError.value = null
  stateBusy.value = true
  try {
    await call(UiNodeStatesUpdate, props.projectId, node.id, id, {
      state: editStateForm.state,
      specJson: editStateForm.specJson,
    } as unknown as uiux.StateInput)
    editingStateId.value = null
    emit('changed')
  } catch (e) {
    stateError.value = toApiError(e).message
  } finally {
    stateBusy.value = false
  }
}

async function deleteState(id: string) {
  const node = props.node
  if (!node || stateBusy.value) return
  stateError.value = null
  stateBusy.value = true
  try {
    await call(UiNodeStatesDelete, props.projectId, node.id, id)
    deletingStateId.value = null
    if (editingStateId.value === id) editingStateId.value = null
    emit('changed')
  } catch (e) {
    stateError.value = toApiError(e).message
  } finally {
    stateBusy.value = false
  }
}

async function createInteraction() {
  const node = props.node
  if (!node || interactionBusy.value) return
  interactionError.value = null
  interactionBusy.value = true
  try {
    await call(UiNodeInteractionsCreate, props.projectId, node.id, {
      event: interactionForm.event,
      effectType: interactionForm.effectType,
      target: interactionForm.target,
      specJson: interactionForm.specJson,
    } as unknown as uiux.InteractionInput)
    interactionForm.event = 'click'
    interactionForm.effectType = 'navigate'
    interactionForm.target = ''
    interactionForm.specJson = '{}'
    emit('changed')
  } catch (e) {
    interactionError.value = toApiError(e).message
  } finally {
    interactionBusy.value = false
  }
}

function startEditInteraction(ix: uiux.Interaction) {
  interactionError.value = null
  deletingInteractionId.value = null
  editingInteractionId.value = ix.id
  editInteractionForm.event = ix.event
  editInteractionForm.effectType = ix.effectType
  editInteractionForm.target = ix.target
  editInteractionForm.specJson = ix.specJson || '{}'
}

async function saveEditInteraction() {
  const node = props.node
  const id = editingInteractionId.value
  if (!node || !id || interactionBusy.value) return
  interactionError.value = null
  interactionBusy.value = true
  try {
    await call(UiNodeInteractionsUpdate, props.projectId, node.id, id, {
      event: editInteractionForm.event,
      effectType: editInteractionForm.effectType,
      target: editInteractionForm.target,
      specJson: editInteractionForm.specJson,
    } as unknown as uiux.InteractionInput)
    editingInteractionId.value = null
    emit('changed')
  } catch (e) {
    interactionError.value = toApiError(e).message
  } finally {
    interactionBusy.value = false
  }
}

async function deleteInteraction(id: string) {
  const node = props.node
  if (!node || interactionBusy.value) return
  interactionError.value = null
  interactionBusy.value = true
  try {
    await call(UiNodeInteractionsDelete, props.projectId, node.id, id)
    deletingInteractionId.value = null
    if (editingInteractionId.value === id) editingInteractionId.value = null
    emit('changed')
  } catch (e) {
    interactionError.value = toApiError(e).message
  } finally {
    interactionBusy.value = false
  }
}
</script>

<template>
  <div data-node-defs class="flex min-w-0 flex-col gap-4">
    <p v-if="!node" class="text-[12px] text-mf-muted">{{ t('uiux.defs.selectNode') }}</p>
    <template v-else>
      <div class="min-w-0">
        <p class="break-all font-mono text-[12px] text-mf-text">{{ node.nodeKey }}</p>
        <p class="text-[11px] text-mf-muted">{{ node.tag }} · {{ node.label || t('uiux.inspector.none') }}</p>
      </div>

      <!-- State UX -->
      <section data-states-section class="flex flex-col gap-2 border-t border-mf-border pt-3">
        <h4 class="text-[12px] font-semibold text-mf-text">{{ t('uiux.defs.statesTitle') }}</h4>
        <p v-if="states.length === 0" class="text-[12px] text-mf-muted">{{ t('uiux.defs.statesEmpty') }}</p>
        <ul v-else class="flex flex-col gap-1.5">
          <li
            v-for="st in states"
            :key="st.id"
            :data-state-id="st.id"
            class="rounded-md border border-mf-border bg-mf-app p-2"
          >
            <div class="flex flex-wrap items-center justify-between gap-1.5">
              <span class="font-mono text-[12px] font-semibold text-mf-text">{{ st.state }}</span>
              <div class="flex items-center gap-1">
                <button
                  type="button"
                  data-action="edit-state"
                  class="rounded border border-mf-border px-1.5 py-0.5 text-[10px] font-medium text-mf-text hover:bg-mf-surface"
                  @click="startEditState(st)"
                >
                  {{ t('uiux.defs.edit') }}
                </button>
                <button
                  type="button"
                  data-action="delete-state"
                  class="rounded border border-mf-danger/50 px-1.5 py-0.5 text-[10px] font-medium text-mf-danger hover:bg-mf-danger/10"
                  @click="deletingStateId = st.id"
                >
                  {{ t('uiux.defs.delete') }}
                </button>
              </div>
            </div>
            <code class="mt-1 block break-all font-mono text-[11px] text-mf-muted">{{ st.specJson }}</code>

            <div v-if="editingStateId === st.id" class="mt-2 flex flex-col gap-1.5 border-t border-mf-border pt-2">
              <label :for="'edit-state-name-' + st.id" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.stateLabel') }}</label>
              <select :id="'edit-state-name-' + st.id" v-model="editStateForm.state" data-edit-state-name class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 text-[12px] text-mf-text">
                <option v-for="s in STATES" :key="s" :value="s">{{ s }}</option>
              </select>
              <label :for="'edit-state-spec-' + st.id" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.specLabel') }}</label>
              <textarea :id="'edit-state-spec-' + st.id" v-model="editStateForm.specJson" data-edit-state-spec rows="2" spellcheck="false" :maxlength="MAX_SPEC_LEN" class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text"></textarea>
              <p class="text-[10px] text-mf-muted">{{ t('uiux.defs.specHint') }}</p>
              <div class="flex items-center gap-1.5">
                <button type="button" data-action="save-state" :disabled="stateBusy" class="rounded-md bg-mf-primary px-2 py-1 text-[11px] font-medium text-white disabled:opacity-60" @click="saveEditState">
                  {{ stateBusy ? t('uiux.defs.saving') : t('uiux.defs.saveState') }}
                </button>
                <button type="button" data-action="cancel-edit-state" class="rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-surface" @click="editingStateId = null">
                  {{ t('uiux.defs.cancel') }}
                </button>
              </div>
            </div>

            <div v-if="deletingStateId === st.id" class="mt-2 flex flex-wrap items-center gap-1.5">
              <span class="text-[11px] text-mf-danger">{{ t('uiux.defs.confirmDelete') }}</span>
              <button type="button" data-action="confirm-delete-state" :disabled="stateBusy" class="rounded-md bg-mf-danger px-2 py-0.5 text-[11px] font-medium text-white disabled:opacity-60" @click="deleteState(st.id)">
                {{ t('uiux.defs.delete') }}
              </button>
              <button type="button" data-action="cancel-delete-state" class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-surface" @click="deletingStateId = null">
                {{ t('uiux.defs.cancel') }}
              </button>
            </div>
          </li>
        </ul>

        <p v-if="stateError" role="alert" data-state-error class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[12px] text-mf-danger">
          {{ stateError }}
        </p>

        <div class="flex flex-col gap-1.5 rounded-md border border-mf-border p-2">
          <label for="state-name" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.stateLabel') }}</label>
          <select id="state-name" v-model="stateForm.state" class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[12px] text-mf-text">
            <option v-for="s in STATES" :key="s" :value="s">{{ s }}</option>
          </select>
          <label for="state-spec" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.specLabel') }}</label>
          <textarea id="state-spec" v-model="stateForm.specJson" rows="2" spellcheck="false" :maxlength="MAX_SPEC_LEN" class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[11px] text-mf-text"></textarea>
          <p class="text-[10px] text-mf-muted">{{ t('uiux.defs.specHint') }}</p>
          <button type="button" data-action="add-state" :disabled="stateBusy" class="inline-flex items-center justify-center gap-1 rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60" @click="createState">
            <i class="bx bx-plus" aria-hidden="true"></i>
            {{ stateBusy ? t('uiux.defs.saving') : t('uiux.defs.addState') }}
          </button>
        </div>
      </section>

      <!-- Interaksi -->
      <section data-interactions-section class="flex flex-col gap-2 border-t border-mf-border pt-3">
        <h4 class="text-[12px] font-semibold text-mf-text">{{ t('uiux.defs.interactionsTitle') }}</h4>
        <p v-if="interactions.length === 0" class="text-[12px] text-mf-muted">{{ t('uiux.defs.interactionsEmpty') }}</p>
        <ul v-else class="flex flex-col gap-1.5">
          <li
            v-for="ix in interactions"
            :key="ix.id"
            :data-interaction-id="ix.id"
            class="rounded-md border border-mf-border bg-mf-app p-2"
          >
            <div class="flex flex-wrap items-center justify-between gap-1.5">
              <span class="break-all font-mono text-[12px] font-semibold text-mf-text">
                {{ ix.event }} → {{ ix.effectType }}{{ ix.target ? ' · ' + ix.target : '' }}
              </span>
              <div class="flex items-center gap-1">
                <button type="button" data-action="edit-interaction" class="rounded border border-mf-border px-1.5 py-0.5 text-[10px] font-medium text-mf-text hover:bg-mf-surface" @click="startEditInteraction(ix)">
                  {{ t('uiux.defs.edit') }}
                </button>
                <button type="button" data-action="delete-interaction" class="rounded border border-mf-danger/50 px-1.5 py-0.5 text-[10px] font-medium text-mf-danger hover:bg-mf-danger/10" @click="deletingInteractionId = ix.id">
                  {{ t('uiux.defs.delete') }}
                </button>
              </div>
            </div>
            <code class="mt-1 block break-all font-mono text-[11px] text-mf-muted">{{ ix.specJson }}</code>

            <div v-if="editingInteractionId === ix.id" class="mt-2 flex flex-col gap-1.5 border-t border-mf-border pt-2">
              <label :for="'edit-interaction-event-' + ix.id" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.eventLabel') }}</label>
              <input :id="'edit-interaction-event-' + ix.id" v-model="editInteractionForm.event" data-edit-interaction-event type="text" list="uiux-events" class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[12px] text-mf-text" />
              <label :for="'edit-interaction-effect-' + ix.id" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.effectLabel') }}</label>
              <input :id="'edit-interaction-effect-' + ix.id" v-model="editInteractionForm.effectType" data-edit-interaction-effect type="text" list="uiux-effects" class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[12px] text-mf-text" />
              <label :for="'edit-interaction-target-' + ix.id" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.targetLabel') }}</label>
              <input :id="'edit-interaction-target-' + ix.id" v-model="editInteractionForm.target" data-edit-interaction-target type="text" maxlength="300" class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[12px] text-mf-text" />
              <label :for="'edit-interaction-spec-' + ix.id" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.specLabel') }}</label>
              <textarea :id="'edit-interaction-spec-' + ix.id" v-model="editInteractionForm.specJson" data-edit-interaction-spec rows="2" spellcheck="false" :maxlength="MAX_SPEC_LEN" class="rounded-md border border-mf-border bg-mf-surface px-2 py-1 font-mono text-[11px] text-mf-text"></textarea>
              <div class="flex items-center gap-1.5">
                <button type="button" data-action="save-interaction" :disabled="interactionBusy" class="rounded-md bg-mf-primary px-2 py-1 text-[11px] font-medium text-white disabled:opacity-60" @click="saveEditInteraction">
                  {{ interactionBusy ? t('uiux.defs.saving') : t('uiux.defs.saveInteraction') }}
                </button>
                <button type="button" data-action="cancel-edit-interaction" class="rounded-md border border-mf-border px-2 py-1 text-[11px] font-medium text-mf-text hover:bg-mf-surface" @click="editingInteractionId = null">
                  {{ t('uiux.defs.cancel') }}
                </button>
              </div>
            </div>

            <div v-if="deletingInteractionId === ix.id" class="mt-2 flex flex-wrap items-center gap-1.5">
              <span class="text-[11px] text-mf-danger">{{ t('uiux.defs.confirmDelete') }}</span>
              <button type="button" data-action="confirm-delete-interaction" :disabled="interactionBusy" class="rounded-md bg-mf-danger px-2 py-0.5 text-[11px] font-medium text-white disabled:opacity-60" @click="deleteInteraction(ix.id)">
                {{ t('uiux.defs.delete') }}
              </button>
              <button type="button" data-action="cancel-delete-interaction" class="rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-surface" @click="deletingInteractionId = null">
                {{ t('uiux.defs.cancel') }}
              </button>
            </div>
          </li>
        </ul>

        <p v-if="interactionError" role="alert" data-interaction-error class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-2.5 py-1.5 text-[12px] text-mf-danger">
          {{ interactionError }}
        </p>

        <div class="flex flex-col gap-1.5 rounded-md border border-mf-border p-2">
          <label for="interaction-event" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.eventLabel') }}</label>
          <input id="interaction-event" v-model="interactionForm.event" type="text" list="uiux-events" maxlength="40" :placeholder="t('uiux.defs.eventHint')" class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[12px] text-mf-text" />
          <label for="interaction-effect" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.effectLabel') }}</label>
          <input id="interaction-effect" v-model="interactionForm.effectType" type="text" list="uiux-effects" maxlength="40" :placeholder="t('uiux.defs.effectHint')" class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[12px] text-mf-text" />
          <label for="interaction-target" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.targetLabel') }}</label>
          <input id="interaction-target" v-model="interactionForm.target" type="text" maxlength="300" class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[12px] text-mf-text" />
          <label for="interaction-spec" class="text-[10px] font-medium text-mf-muted">{{ t('uiux.defs.specLabel') }}</label>
          <textarea id="interaction-spec" v-model="interactionForm.specJson" rows="2" spellcheck="false" :maxlength="MAX_SPEC_LEN" class="rounded-md border border-mf-border bg-mf-app px-2 py-1 font-mono text-[11px] text-mf-text"></textarea>
          <button type="button" data-action="add-interaction" :disabled="interactionBusy" class="inline-flex items-center justify-center gap-1 rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90 disabled:opacity-60" @click="createInteraction">
            <i class="bx bx-plus" aria-hidden="true"></i>
            {{ interactionBusy ? t('uiux.defs.saving') : t('uiux.defs.addInteraction') }}
          </button>
        </div>

        <datalist id="uiux-events">
          <option v-for="ev in EVENTS" :key="ev" :value="ev"></option>
        </datalist>
        <datalist id="uiux-effects">
          <option v-for="ef in EFFECTS" :key="ef" :value="ef"></option>
        </datalist>
      </section>
    </template>
  </div>
</template>
