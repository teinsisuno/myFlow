<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { t } from '../../i18n'
import { useTasksStore } from '../../stores/tasks'
import { useProjectStore } from '../../stores/project'

const store = useTasksStore()
const projectStore = useProjectStore()

const activeProjectId = computed(() => projectStore.activeProject?.id ?? null)
const newEntry = ref('')
const addError = ref<string | null>(null)

const levelOptions = [
  { value: 1, labelKey: 'settings.agent.level1' },
  { value: 2, labelKey: 'settings.agent.level2' },
  { value: 3, labelKey: 'settings.agent.level3' },
] as const

const policyValue = computed(() => store.policy?.maxAutoLevel ?? 2)

watch(
  activeProjectId,
  (id) => {
    void store.loadPolicy(id)
    void store.loadAllowlist(id)
  },
  { immediate: true },
)

watch(activeProjectId, () => {
  newEntry.value = ''
  addError.value = null
})

async function onLevelChange(event: Event) {
  const id = activeProjectId.value
  if (!id) return
  const level = Number((event.target as HTMLSelectElement).value)
  if (!Number.isFinite(level)) return
  const ok = await store.savePolicy(id, level)
  if (!ok) {
    // Kembalikan pilihan ke policy terakhir yang tersimpan.
    ;(event.target as HTMLSelectElement).value = String(policyValue.value)
  }
}

async function addEntry() {
  const id = activeProjectId.value
  if (!id || store.allowlistSaving || !store.allowlistLoaded || store.agentProjectId !== id) return
  const value = newEntry.value.trim()
  if (!value) {
    addError.value = t('settings.agent.allowlistPlaceholder')
    return
  }
  addError.value = null
  const ok = await store.saveAllowlist(id, [...store.allowlist, value])
  if (ok) {
    newEntry.value = ''
  } else {
    addError.value = store.allowlistError
  }
}

async function removeEntry(entry: string) {
  const id = activeProjectId.value
  if (!id || store.allowlistSaving || !store.allowlistLoaded || store.agentProjectId !== id) return
  addError.value = null
  const ok = await store.saveAllowlist(
    id,
    store.allowlist.filter((item) => item !== entry),
  )
  if (!ok) addError.value = store.allowlistError
}
</script>

<template>
  <div role="tabpanel" :aria-label="t('settings.agent.title')" class="flex max-w-3xl flex-col gap-5">
    <div>
      <h3 class="text-[15px] font-semibold text-mf-text">{{ t('settings.agent.title') }}</h3>
      <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.agent.description') }}</p>
    </div>

    <p v-if="!activeProjectId" class="text-[13px] text-mf-muted">{{ t('settings.agent.noProject') }}</p>

    <template v-else>
      <!-- Max auto level -->
      <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.agent.maxLevelTitle') }}</h4>
        <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.agent.maxLevelDesc') }}</p>

        <p v-if="store.policyLoading" role="status" class="mt-3 flex items-center gap-2 text-[13px] text-mf-muted">
          <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
          {{ t('common.loading') }}
        </p>
        <div v-else class="mt-3 flex flex-col gap-2">
          <label for="agent-max-auto-level" class="text-[11px] font-medium text-mf-muted">
            {{ t('settings.agent.maxLevelLabel') }}
          </label>
          <select
            id="agent-max-auto-level"
            :value="policyValue"
            class="max-w-sm rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text disabled:opacity-60"
            :disabled="store.policySaving || !store.policyLoaded"
            @change="onLevelChange"
          >
            <option v-for="opt in levelOptions" :key="opt.value" :value="opt.value">
              {{ t(opt.labelKey) }}
            </option>
          </select>
          <p v-if="store.policySaving" role="status" class="flex items-center gap-2 text-[12px] text-mf-muted">
            <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
            {{ t('settings.agent.saving') }}
          </p>
          <p v-else-if="store.policySaved" role="status" class="flex items-center gap-1 text-[12px] text-mf-success">
            <i class="bx bx-check-circle" aria-hidden="true"></i>
            {{ t('settings.agent.saved') }}
          </p>
          <p v-if="store.policyError" role="alert" class="text-[12px] text-mf-danger">
            {{ store.policyError }}
          </p>
        </div>
        <p class="mt-3 rounded-md border border-mf-danger/30 bg-mf-danger/5 px-3 py-2 text-[12px] text-mf-text">
          {{ t('settings.agent.l4Note') }}
        </p>
      </section>

      <!-- Terminal allowlist -->
      <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.agent.allowlistTitle') }}</h4>
        <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.agent.allowlistDesc') }}</p>

        <p v-if="store.allowlistLoading" role="status" class="mt-3 flex items-center gap-2 text-[13px] text-mf-muted">
          <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
          {{ t('common.loading') }}
        </p>
        <div v-else class="mt-3 flex flex-col gap-3">
          <p v-if="store.allowlistError && store.allowlist.length === 0" role="alert" class="text-[13px] text-mf-danger">
            {{ t('settings.agent.loadError') }} {{ store.allowlistError }}
          </p>
          <p v-else-if="store.allowlist.length === 0" class="text-[13px] text-mf-muted">
            {{ t('settings.agent.allowlistEmpty') }}
          </p>
          <ul v-else class="flex flex-col gap-1.5">
            <li
              v-for="entry in store.allowlist"
              :key="entry"
              :data-allowlist-entry="entry"
              class="flex items-center justify-between gap-2 rounded-md border border-mf-border bg-mf-app/50 px-3 py-1.5"
            >
              <span class="min-w-0 break-all font-mono text-[12px] text-mf-text">{{ entry }}</span>
              <button
                type="button"
                data-action="agent-allowlist-remove"
                class="shrink-0 rounded-md border border-mf-danger/40 px-2 py-0.5 text-[11px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
                :disabled="store.allowlistSaving || !store.allowlistLoaded || store.agentProjectId !== activeProjectId"
                :aria-label="t('settings.agent.allowlistRemoveAria', { entry })"
                @click="removeEntry(entry)"
              >
                {{ t('settings.agent.allowlistRemove') }}
              </button>
            </li>
          </ul>

          <form class="flex flex-wrap items-start gap-2" @submit.prevent="addEntry">
            <div class="flex min-w-0 flex-1 flex-col gap-1">
              <label for="agent-allowlist-input" class="sr-only">
                {{ t('settings.agent.allowlistTitle') }}
              </label>
              <input
                id="agent-allowlist-input"
                v-model="newEntry"
                type="text"
                maxlength="200"
                autocomplete="off"
                :placeholder="t('settings.agent.allowlistPlaceholder')"
                class="w-full rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text disabled:opacity-60"
                :disabled="!store.allowlistLoaded || store.agentProjectId !== activeProjectId"
              />
            </div>
            <button
              type="submit"
              data-action="agent-allowlist-add"
              class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
              :disabled="store.allowlistSaving || !store.allowlistLoaded || store.agentProjectId !== activeProjectId"
            >
              <i v-if="store.allowlistSaving" class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
              {{ store.allowlistSaving ? t('settings.agent.allowlistSaving') : t('settings.agent.allowlistAdd') }}
            </button>
          </form>
          <p v-if="addError" role="alert" class="text-[12px] text-mf-danger">{{ addError }}</p>
        </div>
      </section>
    </template>
  </div>
</template>
