import { defineStore } from 'pinia'
import { ref } from 'vue'
import { AuthLogin, AuthLogout, AuthSetup, AuthStatus } from '../../wailsjs/go/main/App'
import type { auth } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'
import { useUiStore } from './ui'

export const useAuthStore = defineStore('auth', () => {
  const needsSetup = ref(false)
  const authenticated = ref(false)
  const username = ref('')
  const initialized = ref(false)
  const fatalError = ref<string | null>(null)
  const loggingOut = ref(false)

  function applyStatus(status: auth.StatusResult) {
    needsSetup.value = status.needsSetup
    authenticated.value = status.authenticated
    username.value = status.username
    initialized.value = true
    fatalError.value = null
  }

  /** Meminta status terbaru dari backend (juga mendeteksi sesi kedaluwarsa). */
  async function refresh(): Promise<boolean> {
    fatalError.value = null
    try {
      const status = await call(AuthStatus)
      applyStatus(status)
      return true
    } catch (e) {
      fatalError.value = toApiError(e).message
      initialized.value = true
      return false
    }
  }

  async function setup(name: string, password: string): Promise<void> {
    const status = await call(AuthSetup, name, password)
    applyStatus(status)
  }

  async function login(name: string, password: string): Promise<void> {
    const status = await call(AuthLogin, name, password)
    applyStatus(status)
  }

  /** Mengakhiri sesi. Mengembalikan false bila gagal (fatalError terisi). */
  async function logout(): Promise<boolean> {
    if (loggingOut.value) return false
    loggingOut.value = true
    try {
      await call(AuthLogout)
      needsSetup.value = false
      authenticated.value = false
      username.value = ''
      useUiStore().resetSession()
      return true
    } catch (e) {
      fatalError.value = toApiError(e).message
      return false
    } finally {
      loggingOut.value = false
    }
  }

  /** Menyinkronkan state setelah login/setup sukses dari form autentikasi. */
  function markAuthenticated(name: string) {
    needsSetup.value = false
    authenticated.value = true
    username.value = name
    initialized.value = true
    fatalError.value = null
  }

  return {
    needsSetup,
    authenticated,
    username,
    initialized,
    fatalError,
    loggingOut,
    refresh,
    setup,
    login,
    logout,
    markAuthenticated,
  }
})
