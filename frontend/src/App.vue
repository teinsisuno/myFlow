<script setup lang="ts">
import { ref } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import { useAuthStore } from './stores/auth'
import { t } from './i18n'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const retrying = ref(false)

async function retry() {
  if (retrying.value) return
  retrying.value = true
  try {
    const ok = await auth.refresh()
    if (ok) {
      await router.replace('/')
    }
  } finally {
    retrying.value = false
  }
}

async function onAuthenticated(username: string) {
  // SetupView/LoginView sudah membuat sesi di backend; tinggal sinkronkan store & rute.
  auth.markAuthenticated(username)
  await router.replace({ name: 'dashboard' })
}
</script>

<template>
  <div class="h-full">
    <div v-if="auth.fatalError" class="flex h-full items-center justify-center p-6">
      <section class="w-full max-w-md rounded-lg border border-mf-danger/40 bg-mf-surface p-6 shadow-lg">
        <h1 class="mb-2 text-xl font-semibold text-mf-danger">{{ t('errors.fatalTitle') }}</h1>
        <p role="alert" class="mb-4 break-words text-[13px] text-mf-text">{{ auth.fatalError }}</p>
        <button
          type="button"
          class="inline-flex items-center gap-1.5 rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          :disabled="retrying"
          @click="retry"
        >
          <i class="bx bx-refresh" :class="{ 'bx-spin': retrying }" aria-hidden="true"></i>
          {{ retrying ? t('common.processing') : t('errors.retry') }}
        </button>
      </section>
    </div>

    <div
      v-else-if="route.matched.length === 0"
      class="flex h-full items-center justify-center text-mf-muted"
      role="status"
    >
      <i class="bx bx-loader-alt bx-spin mr-2 text-lg" aria-hidden="true"></i>
      {{ t('common.loading') }}
    </div>

    <RouterView v-else v-slot="{ Component, route: currentRoute }">
      <component
        :is="Component"
        v-if="currentRoute.name === 'login' || currentRoute.name === 'setup'"
        @authenticated="onAuthenticated"
      />
      <component :is="Component" v-else />
    </RouterView>
  </div>
</template>
