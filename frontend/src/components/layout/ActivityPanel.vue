<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { t } from '../../i18n'
import { useUiStore } from '../../stores/ui'
import EmptyState from '../common/EmptyState.vue'

type PanelTab = 'tasks' | 'approvals'

const ui = useUiStore()
const activeTab = ref<PanelTab>('tasks')
const closeButton = ref<HTMLButtonElement | null>(null)

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    ui.closeActivityPanel()
  }
}

onMounted(async () => {
  document.addEventListener('keydown', onKeydown)
  await nextTick()
  closeButton.value?.focus()
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div class="fixed inset-0 z-30 bg-black/40" aria-hidden="true" @click="ui.closeActivityPanel()"></div>
  <aside
    id="activity-panel"
    role="dialog"
    aria-modal="true"
    :aria-label="t('activity.title')"
    class="fixed inset-y-0 right-0 z-40 flex w-[var(--mf-drawer-width)] max-w-full flex-col border-l border-mf-border bg-mf-surface shadow-xl"
  >
    <header class="flex h-[var(--mf-header-height)] shrink-0 items-center justify-between border-b border-mf-border px-4">
      <h2 class="text-[15px] font-semibold text-mf-text">{{ t('activity.title') }}</h2>
      <button
        ref="closeButton"
        type="button"
        class="inline-flex h-8 w-8 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :aria-label="t('activity.close')"
        :title="t('activity.close')"
        @click="ui.closeActivityPanel()"
      >
        <i class="bx bx-x text-xl" aria-hidden="true"></i>
      </button>
    </header>

    <div
      role="tablist"
      :aria-label="t('activity.tabsLabel')"
      class="flex shrink-0 gap-1 border-b border-mf-border px-3 pt-1"
    >
      <button
        id="activity-tab-tasks"
        type="button"
        role="tab"
        :aria-selected="activeTab === 'tasks' ? 'true' : 'false'"
        aria-controls="activity-panel-tasks"
        class="border-b-2 px-2.5 py-2 text-[13px] transition-colors"
        :class="
          activeTab === 'tasks'
            ? 'border-mf-primary font-medium text-mf-primary'
            : 'border-transparent text-mf-muted hover:text-mf-text'
        "
        @click="activeTab = 'tasks'"
      >
        {{ t('activity.tabTasks') }}
      </button>
      <button
        id="activity-tab-approvals"
        type="button"
        role="tab"
        :aria-selected="activeTab === 'approvals' ? 'true' : 'false'"
        aria-controls="activity-panel-approvals"
        class="border-b-2 px-2.5 py-2 text-[13px] transition-colors"
        :class="
          activeTab === 'approvals'
            ? 'border-mf-primary font-medium text-mf-primary'
            : 'border-transparent text-mf-muted hover:text-mf-text'
        "
        @click="activeTab = 'approvals'"
      >
        {{ t('activity.tabApprovals') }}
      </button>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto p-4">
      <div
        v-if="activeTab === 'tasks'"
        id="activity-panel-tasks"
        role="tabpanel"
        aria-labelledby="activity-tab-tasks"
      >
        <!-- Data task nyata dihubungkan ke stores/tasks mulai sesi_13. -->
        <EmptyState
          icon="bx-task"
          :title="t('activity.tasksEmpty')"
          :description="t('activity.tasksEmptyHint')"
        />
      </div>
      <div
        v-else
        id="activity-panel-approvals"
        role="tabpanel"
        aria-labelledby="activity-tab-approvals"
      >
        <!-- Data approval nyata dihubungkan ke stores/tasks mulai sesi_13. -->
        <EmptyState
          icon="bx-check-shield"
          :title="t('activity.approvalsEmpty')"
          :description="t('activity.approvalsEmptyHint')"
        />
      </div>
    </div>
  </aside>
</template>
