<script setup lang="ts">
import { ref } from 'vue'
import { AuthLogin } from '../../wailsjs/go/main/App'
import { toApiError } from '../lib/api'
import { t } from '../i18n'

const emit = defineEmits<{ (e: 'authenticated', username: string): void }>()

const username = ref('')
const password = ref('')
const submitError = ref<string | null>(null)
const submitting = ref(false)

async function submit() {
  submitError.value = null
  if (submitting.value) return

  const trimmedUsername = username.value.trim()
  if (!trimmedUsername || !password.value) {
    submitError.value = t('login.required')
    return
  }

  submitting.value = true
  try {
    const res = await AuthLogin(trimmedUsername, password.value)
    emit('authenticated', res.username)
  } catch (e) {
    // Pesan dari backend ditampilkan apa adanya (termasuk sisa waktu kunci).
    submitError.value = toApiError(e).message
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <main class="flex h-full items-center justify-center p-6">
    <section class="w-full max-w-md rounded-lg border border-mf-border bg-mf-surface p-6 shadow-lg">
      <header class="mb-5 flex items-center gap-3">
        <div class="flex h-10 w-10 items-center justify-center rounded-md bg-mf-primary text-white">
          <i class="bx bx-log-in-circle text-xl" aria-hidden="true"></i>
        </div>
        <div>
          <p class="text-[11px] font-medium text-mf-muted">{{ t('appName') }}</p>
          <h1 class="text-xl font-semibold text-mf-text">{{ t('login.title') }}</h1>
        </div>
      </header>

      <p class="mb-4 text-[13px] text-mf-muted">{{ t('login.subtitle') }}</p>

      <form novalidate class="flex flex-col gap-4" @submit.prevent="submit">
        <div class="flex flex-col gap-1">
          <label for="login-username" class="text-[11px] font-medium text-mf-muted">
            {{ t('common.username') }}
          </label>
          <input
            id="login-username"
            v-model="username"
            name="username"
            type="text"
            autocomplete="username"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary"
          />
        </div>

        <div class="flex flex-col gap-1">
          <label for="login-password" class="text-[11px] font-medium text-mf-muted">
            {{ t('common.password') }}
          </label>
          <input
            id="login-password"
            v-model="password"
            name="password"
            type="password"
            autocomplete="current-password"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary"
          />
        </div>

        <p
          v-if="submitError"
          role="alert"
          class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[13px] text-mf-danger"
        >
          {{ submitError }}
        </p>

        <button
          type="submit"
          class="inline-flex items-center justify-center gap-1.5 rounded-md bg-mf-primary px-3 py-2 text-[13px] font-medium text-white hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary disabled:opacity-60"
          :disabled="submitting"
        >
          <i class="bx bx-log-in" aria-hidden="true"></i>
          {{ submitting ? t('login.submitting') : t('login.submit') }}
        </button>
      </form>
    </section>
  </main>
</template>
