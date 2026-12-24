import type { RouteLocationNormalized, RouteLocationRaw, Router } from 'vue-router'
import { useAuthStore } from '../stores/auth'

/**
 * Guard global (PRD §4.1, §13):
 * - belum setup → /setup
 * - belum login → /login
 * - sudah login tidak boleh ke /setup atau /login → /dashboard
 *
 * Status selalu dibaca ulang dari backend supaya sesi yang kedaluwarsa
 * langsung terdeteksi pada navigasi berikutnya.
 */
export function createAuthGuard() {
  return async (to: RouteLocationNormalized): Promise<boolean | RouteLocationRaw> => {
    const auth = useAuthStore()
    const ok = await auth.refresh()
    if (!ok) return false

    if (auth.needsSetup) {
      return to.name === 'setup' ? true : { name: 'setup' }
    }
    if (!auth.authenticated) {
      return to.name === 'login' ? true : { name: 'login' }
    }
    if (to.name === 'setup' || to.name === 'login') {
      return { name: 'dashboard' }
    }
    return true
  }
}

export function installAuthGuard(router: Router): void {
  router.beforeEach(createAuthGuard())
}
