<script setup lang="ts">
// Root sementara untuk fase autentikasi (App Shell lengkap di sesi_04).
import { onMounted, ref } from 'vue'
import { AuthLogout, AuthStatus, GetAppInfo, Health } from '../wailsjs/go/main/App'
import type { appmeta } from '../wailsjs/go/models'
import { toApiError } from './lib/api'
import { t } from './i18n/id'
import SetupView from './views/SetupView.vue'
import LoginView from './views/LoginView.vue'

type Phase = 'loading' | 'setup' | 'login' | 'authenticated' | 'error'

const phase = ref<Phase>('loading')
const username = ref('')
const info = ref<appmeta.AppInfo | null>(null)
const health = ref<appmeta.HealthResult | null>(null)
const fatalError = ref<string | null>(null)
const checking = ref(false)
const loggingOut = ref(false)

async function refresh() {
  fatalError.value = null
  try {
    const status = await AuthStatus()
    if (status.needsSetup) {
      phase.value = 'setup'
      return
    }
    if (status.authenticated) {
      username.value = status.username
      await enterApp()
      return
    }
    phase.value = 'login'
  } catch (e) {
    fatalError.value = toApiError(e).message
    phase.value = 'error'
  }
}

async function loadInfo() {
  info.value = await GetAppInfo()
}

async function runHealthCheck() {
  checking.value = true
  try {
    health.value = await Health()
  } catch (e) {
    fatalError.value = toApiError(e).message
  } finally {
    checking.value = false
  }
}

async function enterApp() {
  phase.value = 'authenticated'
  try {
    await Promise.all([loadInfo(), runHealthCheck()])
  } catch (e) {
    fatalError.value = toApiError(e).message
  }
}

function onAuthenticated(name: string) {
  username.value = name
  void enterApp()
}

async function logout() {
  if (loggingOut.value) return
  loggingOut.value = true
  try {
    await AuthLogout()
  } catch (e) {
    fatalError.value = toApiError(e).message
    phase.value = 'error'
    return
  } finally {
    loggingOut.value = false
  }
  username.value = ''
  info.value = null
  health.value = null
  await refresh()
}

onMounted(() => {
  void refresh()
})
</script>

<template>
  <div class="h-full">
    <div v-if="phase === 'loading'" class="flex h-full items-center justify-center text-mf-muted" role="status">
      <i class="bx bx-loader-alt bx-spin mr-2 text-lg" aria-hidden="true"></i>
      {{ t.loading }}
    </div>

    <SetupView v-else-if="phase === 'setup'" @authenticated="onAuthenticated" />

    <LoginView v-else-if="phase === 'login'" @authenticated="onAuthenticated" />

    <div v-else-if="phase === 'error'" class="flex h-full items-center justify-center p-6">
      <section class="w-full max-w-md rounded-lg border border-mf-danger/40 bg-mf-surface p-6">
        <h1 class="mb-2 text-xl font-semibold text-mf-danger">{{ t.errors.fatalTitle }}</h1>
        <p role="alert" class="mb-4 text-[13px] text-mf-text">{{ fatalError }}</p>
        <button
          type="button"
          class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary"
          @click="refresh"
        >
          {{ t.errors.retry }}
        </button>
      </section>
    </div>

    <main v-else class="flex h-full items-center justify-center p-6">
      <section class="w-full max-w-2xl rounded-lg border border-mf-border bg-mf-surface p-6 shadow-lg">
        <header class="mb-5 flex items-center gap-3">
          <div class="flex h-10 w-10 items-center justify-center rounded-md bg-mf-primary text-white">
            <i class="bx bx-git-branch text-xl" aria-hidden="true"></i>
          </div>
          <div class="min-w-0">
            <h1 class="text-xl font-semibold text-mf-text">{{ t.home.title }}, {{ username }}</h1>
            <p class="text-[11px] font-medium text-mf-muted">
              {{ t.home.signedInAs }} {{ username }} · {{ t.appName }} {{ info?.version ?? '' }}
            </p>
          </div>
          <span
            class="ml-auto rounded-md px-2 py-0.5 text-[11px] font-medium"
            :class="health?.status === 'ok' ? 'bg-mf-success/15 text-mf-success' : 'bg-mf-danger/15 text-mf-danger'"
          >
            {{ health?.status === 'ok' ? t.home.systemHealthy : t.home.systemChecking }}
          </span>
        </header>

        <dl class="grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2">
          <div>
            <dt class="text-[11px] font-medium text-mf-muted">{{ t.home.platform }}</dt>
            <dd class="font-mono text-[13px]">{{ info?.platform ?? '—' }}</dd>
          </div>
          <div>
            <dt class="text-[11px] font-medium text-mf-muted">{{ t.home.database }}</dt>
            <dd class="font-mono text-[13px]">
              {{ info?.dbOk ? t.home.connected : t.home.disconnected }} · {{ t.home.schemaVersion }} v{{ info?.schemaVersion ?? '—' }}
            </dd>
          </div>
          <div class="sm:col-span-2">
            <dt class="text-[11px] font-medium text-mf-muted">{{ t.home.dataDir }}</dt>
            <dd class="break-all font-mono text-[13px]">{{ info?.dataDir ?? '—' }}</dd>
          </div>
          <div class="sm:col-span-2">
            <dt class="text-[11px] font-medium text-mf-muted">{{ t.home.dbPath }}</dt>
            <dd class="break-all font-mono text-[13px]">{{ info?.dbPath ?? '—' }}</dd>
          </div>
        </dl>

        <p
          v-if="fatalError"
          role="alert"
          class="mt-4 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ fatalError }}
        </p>

        <p class="mt-4 text-[11px] text-mf-muted">{{ t.home.shellNote }}</p>

        <footer class="mt-5 flex flex-wrap items-center gap-3">
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary disabled:opacity-60"
            :disabled="checking"
            @click="runHealthCheck"
          >
            <i class="bx bx-pulse" :class="{ 'bx-spin': checking }" aria-hidden="true"></i>
            {{ checking ? t.home.checking : t.home.checkIpc }}
          </button>
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary disabled:opacity-60"
            :disabled="loggingOut"
            @click="logout"
          >
            <i class="bx bx-log-out" aria-hidden="true"></i>
            {{ loggingOut ? t.home.loggingOut : t.home.logout }}
          </button>
          <span v-if="health" class="text-[11px] text-mf-muted">
            {{ t.home.lastCheck }}: {{ health.time }}
          </span>
        </footer>
      </section>
    </main>
  </div>
</template>
