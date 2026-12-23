<script setup lang="ts">
// Bootstrap screen sementara (diganti App Shell di sesi_04).
// Fungsinya memverifikasi IPC Wails, database, dan lokasi data.
import { onMounted, ref } from 'vue'
import { GetAppInfo, Health } from '../wailsjs/go/main/App'
import type { appmeta } from '../wailsjs/go/models'
import { toApiError } from './lib/api'

const info = ref<appmeta.AppInfo | null>(null)
const health = ref<appmeta.HealthResult | null>(null)
const checking = ref(false)
const error = ref<string | null>(null)

async function loadInfo() {
  try {
    info.value = await GetAppInfo()
    error.value = null
  } catch (e) {
    const apiErr = toApiError(e)
    error.value = `${apiErr.code}: ${apiErr.message}`
  }
}

async function runHealthCheck() {
  checking.value = true
  try {
    health.value = await Health()
    error.value = null
  } catch (e) {
    const apiErr = toApiError(e)
    error.value = `${apiErr.code}: ${apiErr.message}`
  } finally {
    checking.value = false
  }
}

onMounted(() => {
  void loadInfo()
  void runHealthCheck()
})
</script>

<template>
  <main class="flex h-full items-center justify-center p-6">
    <section class="w-full max-w-2xl rounded-lg border border-mf-border bg-mf-surface p-6 shadow-lg">
      <header class="mb-5 flex items-center gap-3">
        <div class="flex h-10 w-10 items-center justify-center rounded-md bg-mf-primary text-white">
          <i class="bx bx-git-branch text-xl" aria-hidden="true"></i>
        </div>
        <div>
          <h1 class="text-xl font-semibold text-mf-text">MyFlow</h1>
          <p class="text-[11px] font-medium text-mf-muted">
            Engineering Foundation · {{ info?.version ?? '…' }}
          </p>
        </div>
        <span
          class="ml-auto rounded-md px-2 py-0.5 text-[11px] font-medium"
          :class="health?.status === 'ok' ? 'bg-mf-success/15 text-mf-success' : 'bg-mf-danger/15 text-mf-danger'"
        >
          {{ health?.status === 'ok' ? 'Sistem sehat' : 'Memeriksa…' }}
        </span>
      </header>

      <dl class="grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2">
        <div>
          <dt class="text-[11px] font-medium text-mf-muted">Platform</dt>
          <dd class="font-mono text-[13px]">{{ info?.platform ?? '—' }}</dd>
        </div>
        <div>
          <dt class="text-[11px] font-medium text-mf-muted">Database</dt>
          <dd class="font-mono text-[13px]">
            {{ info?.dbOk ? 'terhubung' : 'tidak terhubung' }} · schema v{{ info?.schemaVersion ?? '—' }}
          </dd>
        </div>
        <div class="sm:col-span-2">
          <dt class="text-[11px] font-medium text-mf-muted">Lokasi data</dt>
          <dd class="break-all font-mono text-[13px]">{{ info?.dataDir ?? '—' }}</dd>
        </div>
        <div class="sm:col-span-2">
          <dt class="text-[11px] font-medium text-mf-muted">File database</dt>
          <dd class="break-all font-mono text-[13px]">{{ info?.dbPath ?? '—' }}</dd>
        </div>
      </dl>

      <p
        v-if="error"
        role="alert"
        class="mt-4 rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
      >
        {{ error }}
      </p>

      <footer class="mt-5 flex items-center gap-3">
        <button
          type="button"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary disabled:opacity-60"
          :disabled="checking"
          @click="runHealthCheck"
        >
          <i class="bx bx-pulse" :class="{ 'bx-spin': checking }" aria-hidden="true"></i>
          {{ checking ? 'Memeriksa…' : 'Uji IPC' }}
        </button>
        <span v-if="health" class="text-[11px] text-mf-muted">
          Pemeriksaan terakhir: {{ health.time }}
        </span>
      </footer>
    </section>
  </main>
</template>
