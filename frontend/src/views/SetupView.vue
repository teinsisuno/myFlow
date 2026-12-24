<script setup lang="ts">
import { reactive, ref } from 'vue'
import { AuthSetup } from '../../wailsjs/go/main/App'
import { toApiError } from '../lib/api'
import { t } from '../i18n'

const emit = defineEmits<{ (e: 'authenticated', username: string): void }>()

const usernamePattern = /^[a-zA-Z0-9_.-]{3,32}$/

const form = reactive({ username: '', password: '', confirm: '' })
const fieldErrors = reactive({ username: '', password: '', confirm: '' })
const submitError = ref<string | null>(null)
const submitting = ref(false)

function validate(): boolean {
  fieldErrors.username = ''
  fieldErrors.password = ''
  fieldErrors.confirm = ''

  if (!usernamePattern.test(form.username.trim())) {
    fieldErrors.username = t('setup.usernameInvalid')
  }
  if (form.password.length < 8) {
    fieldErrors.password = t('setup.passwordTooShort')
  }
  if (form.confirm !== form.password) {
    fieldErrors.confirm = t('setup.passwordMismatch')
  }
  return !fieldErrors.username && !fieldErrors.password && !fieldErrors.confirm
}

async function submit() {
  submitError.value = null
  if (submitting.value) return
  if (!validate()) return

  submitting.value = true
  try {
    const res = await AuthSetup(form.username.trim(), form.password)
    emit('authenticated', res.username)
  } catch (e) {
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
          <i class="bx bx-shield-alt-2 text-xl" aria-hidden="true"></i>
        </div>
        <div>
          <p class="text-[11px] font-medium text-mf-muted">{{ t('appName') }}</p>
          <h1 class="text-xl font-semibold text-mf-text">{{ t('setup.title') }}</h1>
        </div>
      </header>

      <p class="mb-4 text-[13px] text-mf-muted">{{ t('setup.subtitle') }}</p>

      <form novalidate class="flex flex-col gap-4" @submit.prevent="submit">
        <div class="flex flex-col gap-1">
          <label for="setup-username" class="text-[11px] font-medium text-mf-muted">
            {{ t('common.username') }}
          </label>
          <input
            id="setup-username"
            v-model="form.username"
            name="username"
            type="text"
            autocomplete="username"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary"
            :aria-invalid="fieldErrors.username ? 'true' : undefined"
            aria-describedby="setup-username-error"
          />
          <p v-if="fieldErrors.username" id="setup-username-error" role="alert" class="text-[11px] text-mf-danger">
            {{ fieldErrors.username }}
          </p>
        </div>

        <div class="flex flex-col gap-1">
          <label for="setup-password" class="text-[11px] font-medium text-mf-muted">
            {{ t('common.password') }}
          </label>
          <input
            id="setup-password"
            v-model="form.password"
            name="password"
            type="password"
            autocomplete="new-password"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary"
            :aria-invalid="fieldErrors.password ? 'true' : undefined"
            aria-describedby="setup-password-error"
          />
          <p v-if="fieldErrors.password" id="setup-password-error" role="alert" class="text-[11px] text-mf-danger">
            {{ fieldErrors.password }}
          </p>
        </div>

        <div class="flex flex-col gap-1">
          <label for="setup-confirm" class="text-[11px] font-medium text-mf-muted">
            {{ t('setup.confirmLabel') }}
          </label>
          <input
            id="setup-confirm"
            v-model="form.confirm"
            name="confirm"
            type="password"
            autocomplete="new-password"
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mf-primary"
            :aria-invalid="fieldErrors.confirm ? 'true' : undefined"
            aria-describedby="setup-confirm-error"
          />
          <p v-if="fieldErrors.confirm" id="setup-confirm-error" role="alert" class="text-[11px] text-mf-danger">
            {{ fieldErrors.confirm }}
          </p>
        </div>

        <p class="text-[11px] text-mf-muted">{{ t('setup.hint') }}</p>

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
          <i class="bx bx-user-plus" aria-hidden="true"></i>
          {{ submitting ? t('setup.submitting') : t('setup.submit') }}
        </button>
      </form>
    </section>
  </main>
</template>
