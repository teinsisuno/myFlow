<script setup lang="ts">
import { computed } from 'vue'
import type { design, uiux } from '../../../wailsjs/go/models'
import { t } from '../../i18n'
import type { CanvasMode } from './types'

const props = defineProps<{
  mode: CanvasMode
  node: uiux.Node | null
  nodes: uiux.Node[]
  relations: uiux.NodeRelation[]
  relationsLoading: boolean
  relationsError: string | null
  states: uiux.NodeState[]
  interactions: uiux.Interaction[]
  tokens: design.Token[]
  unknownKey: string | null
}>()

const children = computed(() => {
  const cur = props.node
  if (!cur) return []
  return props.nodes.filter((n) => n.parentId === cur.id).map((n) => n.nodeKey)
})

const nodeStates = computed(() => {
  const cur = props.node
  if (!cur) return []
  return props.states.filter((s) => s.nodeId === cur.id)
})

const nodeInteractions = computed(() => {
  const cur = props.node
  if (!cur) return []
  return props.interactions.filter((i) => i.nodeId === cur.id)
})

const relevantTokens = computed(() => {
  const cur = props.node
  if (!cur) return []
  const haystack = `${cur.classes} ${cur.tailwindClasses} ${cur.specJson}`
  return props.tokens.filter((tok) => haystack.includes(tok.tokenKey))
})

function text(value: string | null | undefined): string {
  const v = (value ?? '').trim()
  return v === '' ? t('uiux.inspector.none') : v
}

function listText(values: string[]): string {
  return values.length === 0 ? t('uiux.inspector.none') : values.join(', ')
}
</script>

<template>
  <div data-node-inspector class="flex min-w-0 flex-col gap-3">
    <p
      v-if="mode !== 'inspect'"
      class="rounded-md border border-mf-border bg-mf-app px-3 py-2 text-[12px] text-mf-muted"
    >
      {{ t('uiux.inspector.previewHint') }}
    </p>
    <template v-else>
      <p
        v-if="unknownKey"
        role="alert"
        data-inspector-unknown
        class="rounded-md border border-mf-inspect/50 bg-mf-inspect/10 px-3 py-2 text-[12px] text-mf-text"
      >
        {{ t('uiux.inspector.unknown', { key: unknownKey }) }}
      </p>
      <p v-if="!node" class="text-[12px] text-mf-muted">{{ t('uiux.inspector.empty') }}</p>
      <template v-else>
        <dl class="flex flex-col gap-2.5">
          <div data-inspector-field="nodeKey" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.nodeKey') }}
            </dt>
            <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(node.nodeKey) }}</dd>
          </div>
          <div data-inspector-field="tag" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.tag') }}
            </dt>
            <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(node.tag) }}</dd>
          </div>
          <div data-inspector-field="label" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.label') }}
            </dt>
            <dd class="break-words text-[12px] text-mf-text">{{ text(node.label) }}</dd>
          </div>
          <div data-inspector-field="parent" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.parent') }}
            </dt>
            <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(node.parentKey) }}</dd>
          </div>
          <div data-inspector-field="children" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.children') }}
            </dt>
            <dd class="break-all font-mono text-[12px] text-mf-text">{{ listText(children) }}</dd>
          </div>
          <div data-inspector-field="relations" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.relations') }}
            </dt>
            <dd class="text-[12px] text-mf-text">
              <span v-if="relationsLoading" role="status" class="text-mf-muted">
                {{ t('uiux.inspector.relationsLoading') }}
              </span>
              <span v-else-if="relationsError" role="alert" class="text-mf-danger">{{ relationsError }}</span>
              <span v-else-if="relations.length === 0" class="text-mf-muted">{{ t('uiux.inspector.relationsEmpty') }}</span>
              <ul v-else class="flex flex-col gap-1">
                <li v-for="rel in relations" :key="rel.id" data-relation class="break-all font-mono text-[11px]">
                  {{ rel.fromNodeKey }} → {{ rel.toNodeKey }} ({{ rel.relation }})
                </li>
              </ul>
            </dd>
          </div>
          <div data-inspector-field="classes" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.classes') }}
            </dt>
            <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(node.classes) }}</dd>
          </div>
          <div data-inspector-field="tailwindClasses" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.tailwind') }}
            </dt>
            <dd class="break-all font-mono text-[12px] text-mf-text">{{ text(node.tailwindClasses) }}</dd>
          </div>
          <div data-inspector-field="tokens" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.tokens') }}
            </dt>
            <dd class="text-[12px] text-mf-text">
              <ul v-if="relevantTokens.length > 0" class="flex flex-col gap-1">
                <li v-for="tok in relevantTokens" :key="tok.id" class="break-all font-mono text-[11px]">
                  {{ tok.tokenKey }}: {{ tok.value }}
                </li>
              </ul>
              <span v-else class="text-mf-muted">{{ t('uiux.inspector.noTokens') }}</span>
            </dd>
          </div>
          <div data-inspector-field="states" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.states') }}
            </dt>
            <dd class="text-[12px] text-mf-text">
              <span v-if="nodeStates.length === 0" class="text-mf-muted">{{ t('uiux.inspector.noStates') }}</span>
              <ul v-else class="flex flex-col gap-1">
                <li v-for="st in nodeStates" :key="st.id" class="break-all">
                  <span class="font-mono text-[11px] text-mf-text">{{ st.state }}</span>
                  <span class="ml-1 font-mono text-[11px] text-mf-muted">{{ st.specJson }}</span>
                </li>
              </ul>
            </dd>
          </div>
          <div data-inspector-field="interactions" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.interactions') }}
            </dt>
            <dd class="text-[12px] text-mf-text">
              <span v-if="nodeInteractions.length === 0" class="text-mf-muted">{{ t('uiux.inspector.noInteractions') }}</span>
              <ul v-else class="flex flex-col gap-1">
                <li v-for="ix in nodeInteractions" :key="ix.id" class="break-all font-mono text-[11px]">
                  {{ ix.event }} → {{ ix.effectType }}{{ ix.target ? ' · ' + ix.target : '' }}
                </li>
              </ul>
            </dd>
          </div>
          <div data-inspector-field="bindings" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.bindings') }}
            </dt>
            <dd class="break-words text-[12px] text-mf-muted">{{ t('uiux.inspector.bindingsEmpty') }}</dd>
          </div>
          <div data-inspector-field="lastVersion" class="flex flex-col gap-0.5">
            <dt class="text-[10px] font-medium uppercase tracking-wide text-mf-muted">
              {{ t('uiux.inspector.lastVersion') }}
            </dt>
            <dd class="break-words font-mono text-[11px] text-mf-text">
              {{
                t('uiux.inspector.lastVersionValue', {
                  version: node.lastChangedVersion || 1,
                  time: node.updatedAt || t('uiux.inspector.none'),
                })
              }}
            </dd>
          </div>
        </dl>
      </template>
    </template>
  </div>
</template>
