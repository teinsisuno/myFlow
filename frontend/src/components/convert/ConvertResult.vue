<script setup lang="ts">
import { computed, reactive } from 'vue'
import type { convert } from '../../../wailsjs/go/models'
import { t } from '../../i18n'
import PointerList from './PointerList.vue'

const props = defineProps<{
  conversion: convert.Conversion
  pointers: Record<string, convert.Pointer[]>
  pointersLoading: Record<string, boolean>
  busyAction: string | null
}>()

const emit = defineEmits<{
  rerun: []
  toggle: [module: string]
}>()

const expanded = reactive<Record<string, boolean>>({})

interface ModuleCard {
  module: string
  routeName: string
  summary: string
  warnings: string[]
  skippedFinal: boolean
  pointerCount: number
}

function num(summary: Record<string, unknown> | undefined, key: string): number {
  const v = summary?.[key]
  return typeof v === 'number' ? v : 0
}

function stepSummary(step: string): Record<string, unknown> | undefined {
  const st = props.conversion.steps.find((s) => s.step === step)
  return st?.summary as Record<string, unknown> | undefined
}

const modules = computed<ModuleCard[]>(() => {
  const pointerCounts = (props.conversion.pointerCounts ?? {}) as Record<string, number>
  const ptrCount = (module: string): number => {
    const loaded = props.pointers[module]
    if (loaded) return loaded.length
    return pointerCounts[module] ?? 0
  }

  const ideaSum = stepSummary('idea')
  const ideaWarnings = (ideaSum?.warnings as string[] | undefined) ?? []
  const archSteps = ['arch_decisions', 'arch_structure', 'arch_db']
  const archItems = archSteps.reduce((acc, step) => acc + num(stepSummary(step), 'items'), 0)
  const archSkippedFinal = archSteps.some((step) => stepSummary(step)?.skippedFinal === true)

  const designSum = stepSummary('design')
  const uiuxSum = stepSummary('uiux')
  const backendSum = stepSummary('backend')

  return [
    {
      module: 'idea',
      routeName: 'idea',
      summary: t('convert.result.ideaFilled', { filled: num(ideaSum, 'filled') }),
      warnings: ideaWarnings,
      skippedFinal: false,
      pointerCount: ptrCount('idea'),
    },
    {
      module: 'architecture',
      routeName: 'architecture',
      summary: t('convert.result.archItems', { items: archItems }),
      warnings: [],
      skippedFinal: archSkippedFinal,
      pointerCount: ptrCount('architecture'),
    },
    {
      module: 'design',
      routeName: 'design-system',
      summary: t('convert.result.counts', {
        created: num(designSum, 'created'),
        updated: num(designSum, 'updated'),
        skipped: num(designSum, 'skipped'),
      }),
      warnings: (designSum?.warnings as string[] | undefined) ?? [],
      skippedFinal: false,
      pointerCount: ptrCount('design'),
    },
    {
      module: 'uiux',
      routeName: 'ui-ux',
      summary: t('convert.result.counts', {
        created: num(uiuxSum, 'created'),
        updated: num(uiuxSum, 'updated'),
        skipped: num(uiuxSum, 'skipped'),
      }),
      warnings: (uiuxSum?.warnings as string[] | undefined) ?? [],
      skippedFinal: false,
      pointerCount: ptrCount('uiux'),
    },
    {
      module: 'backend',
      routeName: 'backend-wiring',
      summary: t('convert.result.counts', {
        created: num(backendSum, 'created'),
        updated: num(backendSum, 'updated'),
        skipped: num(backendSum, 'skipped'),
      }),
      warnings: (backendSum?.warnings as string[] | undefined) ?? [],
      skippedFinal: false,
      pointerCount: ptrCount('backend'),
    },
  ]
})

function isExpanded(module: string): boolean {
  return Boolean(expanded[module])
}

function toggle(module: string): void {
  const next = !expanded[module]
  expanded[module] = next
  if (next && props.pointers[module] === undefined) {
    emit('toggle', module)
  }
}
</script>

<template>
  <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-[15px] font-semibold text-mf-text">{{ t('convert.result.title') }}</h2>
      <button
        type="button"
        class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
        :disabled="busyAction === 'startAnalysis'"
        @click="emit('rerun')"
      >
        <i class="bx bx-refresh" aria-hidden="true"></i>
        {{ t('convert.result.rerun') }}
      </button>
    </div>

    <div class="mt-3 grid grid-cols-1 gap-3">
      <article
        v-for="card in modules"
        :key="card.module"
        :data-module="card.module"
        class="rounded-md border border-mf-border bg-mf-app p-3"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-[13px] font-semibold text-mf-text">
            {{ t('convert.result.modules.' + card.module) }}
          </h3>
          <RouterLink
            :to="{ name: card.routeName }"
            class="inline-flex items-center gap-1 text-[12px] font-medium text-mf-primary hover:underline"
          >
            {{ t('convert.result.open.' + card.module) }}
            <i class="bx bx-right-arrow-alt" aria-hidden="true"></i>
          </RouterLink>
        </div>
        <p class="mt-1 text-[12px] text-mf-muted">{{ card.summary }}</p>
        <p v-if="card.skippedFinal" class="mt-1 text-[12px] text-mf-muted">
          {{ t('convert.result.skippedFinal') }}
        </p>

        <div v-if="card.warnings.length > 0" class="mt-2">
          <p class="text-[11px] font-medium uppercase tracking-wide text-mf-muted">
            {{ t('convert.result.warnings') }}
          </p>
          <ul class="mt-1 list-disc pl-5 text-[12px] text-mf-muted">
            <li v-for="(w, i) in card.warnings" :key="i">{{ w }}</li>
          </ul>
        </div>

        <button
          type="button"
          class="mt-2 inline-flex items-center gap-1.5 text-[12px] font-medium text-mf-muted transition-colors hover:text-mf-text"
          :aria-expanded="isExpanded(card.module)"
          @click="toggle(card.module)"
        >
          <i class="bx text-sm" :class="isExpanded(card.module) ? 'bx-chevron-down' : 'bx-chevron-right'" aria-hidden="true"></i>
          {{ t('convert.result.pointers', { count: card.pointerCount }) }}
        </button>
        <div v-if="isExpanded(card.module)">
          <p v-if="pointersLoading[card.module]" class="mt-2 text-[12px] text-mf-muted">
            {{ t('convert.result.loadingPointers') }}
          </p>
          <p
            v-else-if="(pointers[card.module] ?? []).length === 0"
            class="mt-2 text-[12px] text-mf-muted"
          >
            {{ t('convert.result.noPointers') }}
          </p>
          <PointerList v-else :pointers="pointers[card.module] ?? []" />
        </div>
      </article>
    </div>
  </section>
</template>
