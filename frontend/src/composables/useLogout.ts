import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useProjectStore } from '../stores/project'
import { useTasksStore } from '../stores/tasks'
import { useAgentStore } from '../stores/agent'

/** Alur logout bersama untuk Sidebar dan menu pengguna di Header. */
export function useLogout() {
  const auth = useAuthStore()
  const router = useRouter()
  const loggingOut = computed(() => auth.loggingOut)

  async function logout(): Promise<void> {
    const ok = await auth.logout()
    if (ok) {
      useAgentStore().reset()
      useTasksStore().reset()
      useProjectStore().reset()
      await router.replace({ name: 'login' })
    }
  }

  return { logout, loggingOut }
}
