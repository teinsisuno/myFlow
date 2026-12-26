<script setup lang="ts">
import { RouterLink, useRoute } from 'vue-router'
import { t } from '../../i18n'
import { useAuthStore } from '../../stores/auth'
import { useLogout } from '../../composables/useLogout'

interface NavItem {
  number: string
  name: string
  labelKey: string
  icon: string
}

// Nomor dan urutan mengikuti PRD §4.1 (01 Dashboard … 06 Backend Wiring).
const navItems: NavItem[] = [
  { number: '01', name: 'dashboard', labelKey: 'nav.dashboard', icon: 'bx-home-alt-2' },
  { number: '02', name: 'idea', labelKey: 'nav.idea', icon: 'bx-bulb' },
  { number: '03', name: 'architecture', labelKey: 'nav.architecture', icon: 'bx-chat' },
  { number: '04', name: 'design-system', labelKey: 'nav.designSystem', icon: 'bx-palette' },
  { number: '05', name: 'ui-ux', labelKey: 'nav.uiUx', icon: 'bx-layout' },
  { number: '06', name: 'backend-wiring', labelKey: 'nav.backendWiring', icon: 'bx-plug' },
]

const route = useRoute()
const auth = useAuthStore()
const { logout, loggingOut } = useLogout()
</script>

<template>
  <aside
    class="flex h-full w-[var(--mf-sidebar-width)] shrink-0 flex-col border-r border-mf-border bg-mf-surface"
  >
    <div class="flex h-[var(--mf-header-height)] shrink-0 items-center gap-2 border-b border-mf-border px-4">
      <span class="flex h-7 w-7 items-center justify-center rounded-md bg-mf-primary text-white">
        <i class="bx bx-git-branch text-lg" aria-hidden="true"></i>
      </span>
      <span class="text-[15px] font-semibold tracking-tight text-mf-text">{{ t('appName') }}</span>
    </div>

    <!-- Slot Project Switcher: diisi komponen nyata mulai sesi_05. -->
    <div class="shrink-0 border-b border-mf-border p-3">
      <p class="mb-1.5 text-[11px] font-medium uppercase tracking-wide text-mf-muted">
        {{ t('sidebar.projectLabel') }}
      </p>
      <slot name="project-switcher">
        <div class="rounded-md border border-dashed border-mf-border bg-mf-app px-2.5 py-2">
          <p class="flex items-center gap-1.5 text-[13px] font-medium text-mf-text">
            <i class="bx bx-folder-open text-mf-muted" aria-hidden="true"></i>
            {{ t('sidebar.noProject') }}
          </p>
          <p class="mt-0.5 text-[11px] text-mf-muted">{{ t('sidebar.noProjectHint') }}</p>
        </div>
      </slot>
    </div>

    <nav class="min-h-0 flex-1 overflow-y-auto p-2" :aria-label="t('nav.label')">
      <ul class="flex flex-col gap-0.5">
        <li v-for="item in navItems" :key="item.name">
          <RouterLink
            :to="{ name: item.name }"
            class="group flex items-center gap-2.5 rounded-md px-2.5 py-2 text-[13px] transition-colors"
            :class="
              route.name === item.name
                ? 'bg-mf-primary/15 font-medium text-mf-primary'
                : 'text-mf-muted hover:bg-mf-app hover:text-mf-text'
            "
          >
            <span class="w-5 shrink-0 font-mono text-[11px] text-mf-muted group-hover:text-current" aria-hidden="true">
              {{ item.number }}
            </span>
            <i class="bx shrink-0 text-base" :class="item.icon" aria-hidden="true"></i>
            <span class="truncate">{{ t(item.labelKey) }}</span>
          </RouterLink>
        </li>
      </ul>
      <RouterLink
        :to="{ name: 'convert' }"
        class="mt-2 flex items-center gap-2.5 rounded-md px-2.5 py-2 text-[13px] transition-colors"
        :class="
          route.name === 'convert'
            ? 'bg-mf-primary/15 font-medium text-mf-primary'
            : 'text-mf-muted hover:bg-mf-app hover:text-mf-text'
        "
      >
        <i class="bx bx-import shrink-0 text-base" aria-hidden="true"></i>
        <span class="truncate">{{ t('nav.convert') }}</span>
      </RouterLink>
    </nav>

    <footer class="shrink-0 border-t border-mf-border p-3">
      <div class="mb-2 flex items-center gap-2" role="group" :aria-label="t('sidebar.accountLabel')">
        <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-mf-app text-mf-muted">
          <i class="bx bx-user" aria-hidden="true"></i>
        </span>
        <span class="truncate text-[13px] font-medium text-mf-text">{{ auth.username }}</span>
      </div>
      <button
        type="button"
        class="inline-flex w-full items-center justify-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:cursor-not-allowed disabled:opacity-60"
        :disabled="loggingOut"
        @click="logout"
      >
        <i class="bx bx-log-out" aria-hidden="true"></i>
        {{ loggingOut ? t('sidebar.loggingOut') : t('sidebar.logout') }}
      </button>
    </footer>
  </aside>
</template>
