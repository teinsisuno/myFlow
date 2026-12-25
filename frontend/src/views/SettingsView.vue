<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { GetAppInfo } from '../../wailsjs/go/main/App'
import type { appmeta } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import { t } from '../i18n'
import { SETTINGS_TABS, parseSettingsTab, useUiStore, type SettingsTab } from '../stores/ui'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
import AiSettingsPanel from '../components/settings/AiSettingsPanel.vue'
import AgentSettingsPanel from '../components/settings/AgentSettingsPanel.vue'
import McpSettingsPanel from '../components/settings/McpSettingsPanel.vue'
import BackupSettingsPanel from '../components/settings/BackupSettingsPanel.vue'
import ImportExportPanel from '../components/settings/ImportExportPanel.vue'

const TAB_LABEL_KEYS: Record<SettingsTab, string> = {
  umum: 'settings.tabs.umum',
  ai: 'settings.tabs.ai',
  agent: 'settings.tabs.agent',
  mcp: 'settings.tabs.mcp',
  backup: 'settings.tabs.backup',
  io: 'settings.tabs.io',
  tentang: 'settings.tabs.tentang',
}

const route = useRoute()
const ui = useUiStore()

// Query `?tab=` adalah sumber kebenaran; disinkronkan ke ui store.
const activeTab = computed<SettingsTab>(() => parseSettingsTab(route.query.tab))

watch(
  activeTab,
  (tab) => {
    ui.settingsTab = tab
  },
  { immediate: true },
)

const info = ref<appmeta.AppInfo | null>(null)
const infoLoading = ref(false)
const infoError = ref<string | null>(null)

async function loadInfo() {
  if (infoLoading.value) return
  infoLoading.value = true
  infoError.value = null
  try {
    info.value = await call(GetAppInfo)
  } catch (e) {
    info.value = null
    infoError.value = toApiError(e).message
  } finally {
    infoLoading.value = false
  }
}

onMounted(() => {
  void loadInfo()
})
</script>

<template>
  <section class="p-6">
    <PageHeader :title="t('pages.settings.title')" :description="t('pages.settings.description')" />

    <div
      role="tablist"
      :aria-label="t('settings.tabsLabel')"
      class="mb-5 flex flex-wrap gap-1 border-b border-mf-border"
    >
      <RouterLink
        v-for="tab in SETTINGS_TABS"
        :key="tab"
        :to="{ name: 'settings', query: { ...route.query, tab } }"
        role="tab"
        :aria-selected="activeTab === tab ? 'true' : 'false'"
        class="-mb-px rounded-t-md border-b-2 px-3 py-2 text-[13px] transition-colors"
        :class="
          activeTab === tab
            ? 'border-mf-primary font-medium text-mf-primary'
            : 'border-transparent text-mf-muted hover:bg-mf-app hover:text-mf-text'
        "
      >
        {{ t(TAB_LABEL_KEYS[tab]) }}
      </RouterLink>
    </div>

    <!-- Umum: preferensi yang benar-benar berfungsi (bahasa & tema). -->
    <div
      v-if="activeTab === 'umum'"
      role="tabpanel"
      :aria-label="t(TAB_LABEL_KEYS.umum)"
      class="flex max-w-xl flex-col gap-5"
    >
      <p
        v-if="ui.prefsError"
        role="alert"
        class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ ui.prefsError }}
      </p>

      <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <h3 id="settings-language-title" class="text-[15px] font-semibold text-mf-text">
          {{ t('settings.general.languageTitle') }}
        </h3>
        <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.general.languageDesc') }}</p>
        <div role="radiogroup" aria-labelledby="settings-language-title" class="mt-3 flex flex-col gap-2">
          <label class="flex cursor-pointer items-center gap-2 text-[13px] text-mf-text">
            <input
              type="radio"
              name="ui-locale"
              value="id"
              class="h-4 w-4 accent-[var(--mf-primary)]"
              :checked="ui.locale === 'id'"
              @change="ui.setLocale('id')"
            />
            {{ t('settings.general.langId') }}
          </label>
          <label class="flex cursor-pointer items-center gap-2 text-[13px] text-mf-text">
            <input
              type="radio"
              name="ui-locale"
              value="en"
              class="h-4 w-4 accent-[var(--mf-primary)]"
              :checked="ui.locale === 'en'"
              @change="ui.setLocale('en')"
            />
            {{ t('settings.general.langEn') }}
          </label>
        </div>
      </section>

      <section class="rounded-lg border border-mf-border bg-mf-surface p-4">
        <h3 id="settings-theme-title" class="text-[15px] font-semibold text-mf-text">
          {{ t('settings.general.themeTitle') }}
        </h3>
        <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.general.themeDesc') }}</p>
        <div role="radiogroup" aria-labelledby="settings-theme-title" class="mt-3 flex flex-col gap-2">
          <label class="flex cursor-pointer items-center gap-2 text-[13px] text-mf-text">
            <input
              type="radio"
              name="ui-theme"
              value="dark"
              class="h-4 w-4 accent-[var(--mf-primary)]"
              :checked="ui.theme === 'dark'"
              @change="ui.setTheme('dark')"
            />
            {{ t('settings.general.themeDark') }}
          </label>
          <label class="flex cursor-pointer items-center gap-2 text-[13px] text-mf-text">
            <input
              type="radio"
              name="ui-theme"
              value="light"
              class="h-4 w-4 accent-[var(--mf-primary)]"
              :checked="ui.theme === 'light'"
              @change="ui.setTheme('light')"
            />
            {{ t('settings.general.themeLight') }}
          </label>
        </div>
      </section>
    </div>

    <!-- AI Providers: konfigurasi provider/model/API key terenkripsi (sesi 12). -->
    <AiSettingsPanel v-else-if="activeTab === 'ai'" />

    <!-- Agent & Permission: max auto level & allowlist terminal (sesi 13) + OpenCode (sesi 17). -->
    <AgentSettingsPanel v-else-if="activeTab === 'agent'" />

    <!-- MCP & Local API: server opt-in 127.0.0.1, token sekali tampil, revoke (sesi 17). -->
    <McpSettingsPanel v-else-if="activeTab === 'mcp'" />

    <!-- Backup & Restore: backup manual/otomatis, validasi, restore berkonfirmasi (sesi 18). -->
    <BackupSettingsPanel v-else-if="activeTab === 'backup'" />

    <!-- Import/Export: pilih bagian + format, import tervalidasi (sesi 18). -->
    <ImportExportPanel v-else-if="activeTab === 'io'" />

    <!-- Tentang: informasi aplikasi nyata dari binding GetAppInfo. -->
    <div
      v-else-if="activeTab === 'tentang'"
      role="tabpanel"
      :aria-label="t(TAB_LABEL_KEYS.tentang)"
      class="max-w-2xl"
    >
      <p v-if="infoLoading" role="status" class="flex items-center gap-2 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
        {{ t('settings.about.loading') }}
      </p>

      <div v-else-if="infoError" class="rounded-lg border border-mf-danger/40 bg-mf-surface p-4">
        <p class="text-[13px] font-medium text-mf-danger">{{ t('settings.about.loadError') }}</p>
        <p role="alert" class="mt-1 break-words text-[13px] text-mf-text">{{ infoError }}</p>
        <button
          type="button"
          class="mt-3 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app"
          @click="loadInfo"
        >
          <i class="bx bx-refresh" aria-hidden="true"></i>
          {{ t('common.retry') }}
        </button>
      </div>

      <dl
        v-else-if="info"
        class="grid grid-cols-1 gap-x-6 gap-y-3 rounded-lg border border-mf-border bg-mf-surface p-4 sm:grid-cols-[160px_1fr]"
      >
        <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.about.appName') }}</dt>
        <dd class="font-mono text-[13px] text-mf-text">{{ info.name }}</dd>

        <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.about.version') }}</dt>
        <dd class="font-mono text-[13px] text-mf-text">{{ info.version }}</dd>

        <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.about.platform') }}</dt>
        <dd class="font-mono text-[13px] text-mf-text">{{ info.platform }}</dd>

        <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.about.dataDir') }}</dt>
        <dd class="break-all font-mono text-[13px] text-mf-text">{{ info.dataDir }}</dd>

        <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.about.dbPath') }}</dt>
        <dd class="break-all font-mono text-[13px] text-mf-text">{{ info.dbPath }}</dd>

        <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.about.logsDir') }}</dt>
        <dd class="break-all font-mono text-[13px] text-mf-text">{{ info.logsDir }}</dd>

        <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.about.database') }}</dt>
        <dd>
          <span
            class="rounded-md px-2 py-0.5 text-[11px] font-medium"
            :class="info.dbOk ? 'bg-mf-success/15 text-mf-success' : 'bg-mf-danger/15 text-mf-danger'"
          >
            {{ info.dbOk ? t('settings.about.connected') : t('settings.about.disconnected') }}
          </span>
        </dd>

        <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.about.schemaVersion') }}</dt>
        <dd class="font-mono text-[13px] text-mf-text">v{{ info.schemaVersion }}</dd>
      </dl>
    </div>

    <!-- Tab lain: panel info jujur tanpa kontrol palsu (diisi pada sesi terkait). -->
    <div v-else role="tabpanel" :aria-label="t(TAB_LABEL_KEYS[activeTab])">
      <EmptyState
        icon="bx-info-circle"
        :title="t('settings.unavailable.title')"
        :description="t(`settings.unavailable.${activeTab}`)"
      />
    </div>
  </section>
</template>
