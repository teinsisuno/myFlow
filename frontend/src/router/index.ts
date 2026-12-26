import { createRouter, createWebHashHistory, type RouteRecordRaw, type RouterHistory } from 'vue-router'
import AppShell from '../components/layout/AppShell.vue'
import SetupView from '../views/SetupView.vue'
import LoginView from '../views/LoginView.vue'
import DashboardView from '../views/DashboardView.vue'
import IdeaView from '../views/IdeaView.vue'
import ArchitectureView from '../views/ArchitectureView.vue'
import DesignSystemView from '../views/DesignSystemView.vue'
import UiUxView from '../views/UiUxView.vue'
import BackendWiringView from '../views/BackendWiringView.vue'
import SettingsView from '../views/SettingsView.vue'
import AgentView from '../views/AgentView.vue'
import ConvertView from '../views/ConvertView.vue'
import { installAuthGuard } from './guard'
import { installNavigationTiming } from '../lib/perf'

declare module 'vue-router' {
  interface RouteMeta {
    /** Key i18n untuk judul halaman di Header (PRD §4.1). */
    titleKey?: string
  }
}

export const routes: RouteRecordRaw[] = [
  { path: '/setup', name: 'setup', component: SetupView },
  { path: '/login', name: 'login', component: LoginView },
  {
    path: '/',
    component: AppShell,
    children: [
      { path: '', redirect: { name: 'dashboard' } },
      {
        path: 'dashboard',
        name: 'dashboard',
        component: DashboardView,
        meta: { titleKey: 'pages.dashboard.title' },
      },
      { path: 'idea', name: 'idea', component: IdeaView, meta: { titleKey: 'pages.idea.title' } },
      {
        path: 'convert',
        name: 'convert',
        component: ConvertView,
        meta: { titleKey: 'pages.convert.title' },
      },
      {
        path: 'architecture',
        name: 'architecture',
        component: ArchitectureView,
        meta: { titleKey: 'pages.architecture.title' },
      },
      {
        path: 'design-system',
        name: 'design-system',
        component: DesignSystemView,
        meta: { titleKey: 'pages.designSystem.title' },
      },
      { path: 'ui-ux', name: 'ui-ux', component: UiUxView, meta: { titleKey: 'pages.uiUx.title' } },
      {
        path: 'backend-wiring',
        name: 'backend-wiring',
        component: BackendWiringView,
        meta: { titleKey: 'pages.backendWiring.title' },
      },
      {
        path: 'settings',
        name: 'settings',
        component: SettingsView,
        meta: { titleKey: 'pages.settings.title' },
      },
      {
        path: 'agent',
        name: 'agent',
        component: AgentView,
        meta: { titleKey: 'pages.agent.title' },
      },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

/**
 * Membuat router aplikasi dengan hash history (Wails menyajikan aset statis
 * sehingga tidak ada server-side fallback untuk HTML5 history).
 */
export function createAppRouter(history: RouterHistory = createWebHashHistory()) {
  const router = createRouter({ history, routes })
  // Timing dipasang sebelum guard agar durasi mencakup pengecekan sesi (AuthStatus).
  installNavigationTiming(router)
  installAuthGuard(router)
  return router
}

const router = createAppRouter()
export default router
