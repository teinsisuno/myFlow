<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { t } from '../../i18n'
import { useAuthStore } from '../../stores/auth'
import { useUiStore } from '../../stores/ui'
import { useProjectStore } from '../../stores/project'
import { useLogout } from '../../composables/useLogout'

const route = useRoute()
const auth = useAuthStore()
const ui = useUiStore()
const projectStore = useProjectStore()
const { logout, loggingOut } = useLogout()
const hasProject = computed(() => projectStore.activeProject !== null)

const pageTitle = computed(() => {
  const key = route.meta.titleKey
  return key ? t(key) : ''
})

const activityLabel = computed(() => t('header.activityBadge', { count: ui.activityBadgeCount }))
const themeLabel = computed(() => (ui.theme === 'dark' ? t('header.themeToLight') : t('header.themeToDark')))
const themeIcon = computed(() => (ui.theme === 'dark' ? 'bx-sun' : 'bx-moon'))

const userMenuOpen = ref(false)
const userMenuRoot = ref<HTMLElement | null>(null)

function toggleUserMenu() {
  userMenuOpen.value = !userMenuOpen.value
}

function closeUserMenu() {
  userMenuOpen.value = false
}

function onDocumentClick(event: MouseEvent) {
  if (!userMenuOpen.value) return
  if (userMenuRoot.value && !userMenuRoot.value.contains(event.target as Node)) {
    closeUserMenu()
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && userMenuOpen.value) {
    closeUserMenu()
  }
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  document.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onKeydown)
})

async function onLogout() {
  closeUserMenu()
  await logout()
}
</script>

<template>
  <header
    class="flex h-[var(--mf-header-height)] shrink-0 items-center gap-3 border-b border-mf-border bg-mf-surface px-4"
  >
    <h1 class="min-w-0 truncate text-[15px] font-semibold text-mf-text">{{ pageTitle }}</h1>

    <div class="ml-auto flex items-center gap-1">
      <RouterLink
        v-if="hasProject"
        to="/agent"
        data-action="open-agent-console-header"
        class="inline-flex h-8 w-8 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :class="route.name === 'agent' ? 'bg-mf-app text-mf-text' : ''"
        :aria-label="t('agent.headerButton')"
        :title="t('agent.headerButton')"
      >
        <i class="bx bx-bot text-lg" aria-hidden="true"></i>
      </RouterLink>

      <button
        v-if="hasProject"
        type="button"
        data-action="open-git"
        class="inline-flex h-8 w-8 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :aria-label="t('git.headerGit')"
        :title="t('git.headerGit')"
        @click="ui.gitDialogOpen = true"
      >
        <i class="bx bx-git-branch text-lg" aria-hidden="true"></i>
      </button>

      <button
        v-if="hasProject"
        type="button"
        data-action="open-snapshots"
        class="inline-flex h-8 w-8 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :aria-label="t('versioning.headerButton')"
        :title="t('versioning.headerButton')"
        @click="ui.snapshotsOpen = true"
      >
        <i class="bx bx-history text-lg" aria-hidden="true"></i>
      </button>

      <button
        type="button"
        class="inline-flex h-8 items-center gap-1.5 rounded-md px-2 text-[13px] text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :aria-label="activityLabel"
        :title="t('header.activity')"
        :aria-expanded="ui.activityPanelOpen ? 'true' : 'false'"
        aria-controls="activity-panel"
        @click="ui.toggleActivityPanel()"
      >
        <i class="bx bx-bell text-lg" aria-hidden="true"></i>
        <span
          class="inline-flex min-w-4 items-center justify-center rounded-full bg-mf-primary px-1 text-[10px] font-semibold leading-4 text-white"
        >
          {{ ui.activityBadgeCount }}
        </span>
      </button>

      <RouterLink
        :to="{ name: 'settings' }"
        class="inline-flex h-8 w-8 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :class="route.name === 'settings' ? 'bg-mf-app text-mf-text' : ''"
        :aria-label="t('header.settings')"
        :title="t('header.settings')"
      >
        <i class="bx bx-cog text-lg" aria-hidden="true"></i>
      </RouterLink>

      <button
        type="button"
        class="inline-flex h-8 w-8 items-center justify-center rounded-md text-mf-muted transition-colors hover:bg-mf-app hover:text-mf-text"
        :aria-label="themeLabel"
        :title="themeLabel"
        @click="ui.toggleTheme()"
      >
        <i class="bx text-lg" :class="themeIcon" aria-hidden="true"></i>
      </button>

      <div ref="userMenuRoot" class="relative ml-1">
        <button
          type="button"
          class="inline-flex h-8 items-center gap-1.5 rounded-md px-2 text-[13px] text-mf-text transition-colors hover:bg-mf-app"
          aria-haspopup="menu"
          :aria-expanded="userMenuOpen ? 'true' : 'false'"
          :aria-label="t('header.userMenu')"
          @click="toggleUserMenu"
        >
          <span class="flex h-6 w-6 items-center justify-center rounded-full bg-mf-primary/20 text-mf-primary">
            <i class="bx bx-user text-sm" aria-hidden="true"></i>
          </span>
          <span class="max-w-32 truncate">{{ auth.username }}</span>
          <i class="bx bx-chevron-down text-base text-mf-muted" aria-hidden="true"></i>
        </button>

        <div
          v-if="userMenuOpen"
          role="menu"
          class="absolute right-0 top-full z-30 mt-1 w-56 rounded-md border border-mf-border bg-mf-surface p-1 shadow-lg"
        >
          <p class="px-2 py-1.5 text-[11px] text-mf-muted">
            {{ t('header.signedInAs', { username: auth.username }) }}
          </p>
          <button
            type="button"
            role="menuitem"
            class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px] text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
            :disabled="loggingOut"
            @click="onLogout"
          >
            <i class="bx bx-log-out" aria-hidden="true"></i>
            {{ loggingOut ? t('header.loggingOut') : t('header.logout') }}
          </button>
        </div>
      </div>
    </div>
  </header>
</template>
