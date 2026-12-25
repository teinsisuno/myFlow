<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { t } from '../../i18n'
import { useMcpStore } from '../../stores/mcp'
import { useProjectStore } from '../../stores/project'
import type { mcp } from '../../../wailsjs/go/models'
import ModalDialog from '../common/ModalDialog.vue'

const store = useMcpStore()
const projectStore = useProjectStore()

const projects = computed(() => projectStore.projects ?? [])

type ConfirmAction =
  | { type: 'mcpEnable' }
  | { type: 'mcpDisable' }
  | { type: 'mcpRevoke'; id: string; label: string }
  | { type: 'localEnable' }
  | { type: 'localDisable' }
  | { type: 'localRevoke'; id: string; label: string }

const confirm = ref<ConfirmAction | null>(null)
const confirmBusy = ref(false)

const mcpPortInput = ref('34115')
watch(
  () => store.mcpStatus?.port,
  (port) => {
    if (port) mcpPortInput.value = String(port)
  },
  { immediate: true },
)
const localPortInput = ref('34116')
watch(
  () => store.localStatus?.port,
  (port) => {
    if (port) localPortInput.value = String(port)
  },
  { immediate: true },
)

const mcpLabel = ref('')
const mcpScopes = ref('read')
const mcpProject = ref('')
const localLabel = ref('')
const localScopes = ref('read')
const localProject = ref('')

const mcpPortMessage = ref<string | null>(null)
const localPortMessage = ref<string | null>(null)
const copied = ref<string | null>(null)
const copyError = ref<string | null>(null)

const scopeOptions = [
  { value: 'read', labelKey: 'settings.mcp.scopeRead' },
  { value: 'write', labelKey: 'settings.mcp.scopeWrite' },
  { value: 'read_write', labelKey: 'settings.mcp.scopeReadWrite' },
] as const

const mcpConfigExample = computed(() => {
  const url = store.mcpStatus?.url ?? 'http://127.0.0.1:34115/mcp'
  return JSON.stringify(
    { mcpServers: { myflow: { url, headers: { Authorization: 'Bearer <token-anda>' } } } },
    null,
    2,
  )
})

const localEndpoints = computed(() => {
  const base = store.localStatus?.baseUrl ?? 'http://127.0.0.1:34116'
  return [
    `GET ${base}/api/v1/health`,
    `GET ${base}/api/v1/projects`,
    `GET ${base}/api/v1/projects/{id}/context`,
    `GET ${base}/api/v1/tasks/{id}`,
  ]
})

const confirmMeta = computed(() => {
  const c = confirm.value
  switch (c?.type) {
    case 'mcpEnable':
      return {
        title: t('settings.mcp.enableTitle'),
        body: t('settings.mcp.enableConfirm', { port: store.mcpStatus?.port ?? 34115 }),
        button: t('settings.mcp.enableConfirmButton'),
        danger: false,
      }
    case 'mcpDisable':
      return {
        title: t('settings.mcp.disableTitle'),
        body: t('settings.mcp.disableConfirm'),
        button: t('settings.mcp.disableConfirmButton'),
        danger: true,
      }
    case 'mcpRevoke':
      return {
        title: t('settings.mcp.tokenRevokeTitle'),
        body: t('settings.mcp.tokenRevokeConfirm', { label: c.label }),
        button: t('settings.mcp.tokenRevokeConfirmButton'),
        danger: true,
      }
    case 'localEnable':
      return {
        title: t('settings.mcp.localEnableTitle'),
        body: t('settings.mcp.localEnableConfirm', { port: store.localStatus?.port ?? 34116 }),
        button: t('settings.mcp.localEnableConfirmButton'),
        danger: false,
      }
    case 'localDisable':
      return {
        title: t('settings.mcp.localDisableTitle'),
        body: t('settings.mcp.localDisableConfirm'),
        button: t('settings.mcp.localDisableConfirmButton'),
        danger: true,
      }
    case 'localRevoke':
      return {
        title: t('settings.mcp.tokenRevokeTitle'),
        body: t('settings.mcp.tokenRevokeConfirm', { label: c.label }),
        button: t('settings.mcp.tokenRevokeConfirmButton'),
        danger: true,
      }
    default:
      return { title: '', body: '', button: '', danger: false }
  }
})

onMounted(() => {
  void store.loadMcp()
  void store.loadLocalApi()
})

async function saveMcpPort() {
  mcpPortMessage.value = null
  const port = Number(mcpPortInput.value)
  if (!Number.isInteger(port) || port < 1024 || port > 65535) {
    mcpPortMessage.value = t('settings.mcp.portInvalid')
    return
  }
  const ok = await store.setMcpPort(port)
  if (ok) mcpPortMessage.value = t('settings.mcp.portSaved')
}

async function saveLocalPort() {
  localPortMessage.value = null
  const port = Number(localPortInput.value)
  if (!Number.isInteger(port) || port < 1024 || port > 65535) {
    localPortMessage.value = t('settings.mcp.portInvalid')
    return
  }
  const ok = await store.setLocalPort(port)
  if (ok) localPortMessage.value = t('settings.mcp.portSaved')
}

async function generateMcp() {
  const ok = await store.generateMcpToken({
    label: mcpLabel.value.trim(),
    scopes: mcpScopes.value,
    projectId: mcpProject.value,
  })
  if (ok) mcpLabel.value = ''
}

async function generateLocal() {
  const ok = await store.generateLocalToken({
    label: localLabel.value.trim(),
    scopes: localScopes.value,
    projectId: localProject.value,
  })
  if (ok) localLabel.value = ''
}

async function changeMcpScope(perm: mcp.PermissionView, event: Event) {
  const target = event.target as HTMLSelectElement
  const ok = await store.setMcpPermission({
    id: perm.id,
    label: perm.label,
    scopes: target.value,
    projectId: perm.projectId,
  })
  if (!ok) target.value = perm.scopes
}

async function runConfirm() {
  const c = confirm.value
  if (!c || confirmBusy.value) return
  confirmBusy.value = true
  switch (c.type) {
    case 'mcpEnable':
      await store.enableMcp(0)
      break
    case 'mcpDisable':
      await store.disableMcp()
      break
    case 'mcpRevoke':
      await store.revokeMcpToken(c.id)
      break
    case 'localEnable':
      await store.enableLocalApi(0)
      break
    case 'localDisable':
      await store.disableLocalApi()
      break
    case 'localRevoke':
      await store.revokeLocalToken(c.id)
      break
  }
  confirmBusy.value = false
  confirm.value = null
}

async function copyText(value: string, key: string) {
  copyError.value = null
  try {
    if (!navigator.clipboard || typeof navigator.clipboard.writeText !== 'function') {
      throw new Error('clipboard tidak tersedia')
    }
    await navigator.clipboard.writeText(value)
    copied.value = key
    setTimeout(() => {
      if (copied.value === key) copied.value = null
    }, 2000)
  } catch {
    copyError.value = t('settings.mcp.copyFailed')
  }
}

function formatTime(iso: string): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  try {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'short' }).format(date)
  } catch {
    return iso
  }
}
</script>

<template>
  <div role="tabpanel" :aria-label="t('settings.mcp.title')" class="flex max-w-4xl flex-col gap-5">
    <div>
      <h3 class="text-[15px] font-semibold text-mf-text">{{ t('settings.mcp.title') }}</h3>
      <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.mcp.description') }}</p>
    </div>

    <!-- ================= MCP Server ================= -->
    <section class="rounded-lg border border-mf-border bg-mf-surface p-4" data-mcp-section>
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.mcp.serverTitle') }}</h4>
          <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.mcp.serverDesc') }}</p>
        </div>
        <span
          v-if="store.mcpStatus"
          data-mcp-status
          class="rounded-md px-2 py-0.5 text-[11px] font-medium"
          :class="
            store.mcpStatus.running
              ? 'bg-mf-success/15 text-mf-success'
              : store.mcpStatus.enabled
                ? 'bg-mf-inspect/15 text-mf-inspect'
                : 'bg-mf-app text-mf-muted'
          "
        >
          {{
            store.mcpStatus.running
              ? t('settings.mcp.statusRunning')
              : store.mcpStatus.enabled
                ? t('settings.mcp.statusEnabledStopped')
                : t('settings.mcp.statusStopped')
          }}
        </span>
      </div>

      <p v-if="store.mcpLoading && !store.mcpStatus" role="status" class="mt-3 flex items-center gap-2 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
        {{ t('settings.mcp.loading') }}
      </p>
      <div v-else-if="store.mcpError && !store.mcpStatus" class="mt-3">
        <p role="alert" class="text-[13px] text-mf-danger">{{ t('settings.mcp.loadError') }} {{ store.mcpError }}</p>
        <button
          type="button"
          class="mt-2 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
          @click="store.loadMcp(true)"
        >
          <i class="bx bx-refresh" aria-hidden="true"></i>
          {{ t('common.retry') }}
        </button>
      </div>
      <div v-else-if="store.mcpStatus" class="mt-3 flex flex-col gap-3">
        <dl class="grid grid-cols-1 gap-x-6 gap-y-2 text-[13px] sm:grid-cols-[150px_1fr]">
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.hostLabel') }}</dt>
          <dd class="font-mono text-mf-text">{{ store.mcpStatus.host }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.endpointLabel') }}</dt>
          <dd class="break-all font-mono text-mf-text" data-mcp-url>{{ store.mcpStatus.url }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.rateLabel') }}</dt>
          <dd class="text-mf-text">{{ t('settings.mcp.rateLimitInfo', { limit: store.mcpStatus.rateLimitPerMinute }) }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.activeTokensLabel') }}</dt>
          <dd class="text-mf-text">{{ store.mcpStatus.activeTokens }}</dd>
        </dl>

        <p v-if="store.mcpStatus.lastError" role="alert" class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger">
          {{ store.mcpStatus.lastError }}
        </p>

        <div class="flex flex-wrap items-end gap-2">
          <div class="flex flex-col gap-1">
            <label for="mcp-port" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.portLabel') }}</label>
            <input
              id="mcp-port"
              v-model="mcpPortInput"
              data-mcp-port
              type="number"
              min="1024"
              max="65535"
              class="w-36 rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text disabled:opacity-60"
              :disabled="store.mcpStatus.enabled || store.mcpSaving"
            />
          </div>
          <button
            type="button"
            data-action="mcp-port-save"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
            :disabled="store.mcpStatus.enabled || store.mcpSaving"
            @click="saveMcpPort"
          >
            {{ t('settings.mcp.portSave') }}
          </button>
          <button
            v-if="!store.mcpStatus.enabled"
            type="button"
            data-action="mcp-enable"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
            :disabled="store.mcpSaving"
            @click="confirm = { type: 'mcpEnable' }"
          >
            <i class="bx bx-play" aria-hidden="true"></i>
            {{ t('settings.mcp.enable') }}
          </button>
          <button
            v-else
            type="button"
            data-action="mcp-disable"
            class="rounded-md border border-mf-danger/40 px-3 py-1.5 text-[13px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
            :disabled="store.mcpSaving"
            @click="confirm = { type: 'mcpDisable' }"
          >
            <i class="bx bx-stop" aria-hidden="true"></i>
            {{ t('settings.mcp.disable') }}
          </button>
          <span v-if="store.mcpSaving" role="status" class="flex items-center gap-1.5 text-[12px] text-mf-muted">
            <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
            {{ t('settings.mcp.working') }}
          </span>
          <span v-else-if="mcpPortMessage" role="status" class="text-[12px] text-mf-success">{{ mcpPortMessage }}</span>
        </div>
        <p class="text-[11px] text-mf-muted">{{ t('settings.mcp.portHint') }}</p>
        <p class="text-[12px] text-mf-muted">{{ t('settings.mcp.securityNote') }}</p>
        <p v-if="store.mcpActionError" role="alert" data-mcp-error class="text-[12px] text-mf-danger">
          {{ store.mcpActionError }}
        </p>

        <div class="rounded-md border border-mf-border bg-mf-app/50 p-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h5 class="text-[13px] font-semibold text-mf-text">{{ t('settings.mcp.configTitle') }}</h5>
            <button
              type="button"
              data-action="mcp-copy-config"
              class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2 py-0.5 text-[11px] font-medium text-mf-text hover:bg-mf-app"
              @click="copyText(mcpConfigExample, 'config')"
            >
              <i class="bx bx-copy" aria-hidden="true"></i>
              {{ copied === 'config' ? t('settings.mcp.copied') : t('settings.mcp.copy') }}
            </button>
          </div>
          <p class="mt-0.5 text-[12px] text-mf-muted">{{ t('settings.mcp.configDesc') }}</p>
          <pre data-mcp-config-example class="mt-2 overflow-x-auto rounded bg-mf-surface px-2 py-1.5 font-mono text-[11px] text-mf-text">{{ mcpConfigExample }}</pre>
        </div>
      </div>
    </section>

    <!-- ================= MCP Tokens ================= -->
    <section class="rounded-lg border border-mf-border bg-mf-surface p-4" data-mcp-tokens>
      <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.mcp.tokensTitle') }}</h4>
      <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.mcp.tokensDesc') }}</p>

      <!-- Token sekali tampil -->
      <div
        v-if="store.mcpNewToken"
        data-mcp-new-token
        class="mt-3 rounded-md border border-mf-inspect/50 bg-mf-inspect/10 p-3"
      >
        <p class="text-[13px] font-semibold text-mf-text">{{ t('settings.mcp.tokenOnceTitle') }}</p>
        <p class="mt-0.5 text-[12px] text-mf-muted">{{ t('settings.mcp.tokenOnceDesc') }}</p>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <code data-mcp-token-value class="min-w-0 flex-1 break-all rounded bg-mf-surface px-2 py-1.5 font-mono text-[12px] text-mf-text">{{ store.mcpNewToken.token }}</code>
          <button
            type="button"
            data-action="mcp-copy-token"
            class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text hover:bg-mf-app"
            @click="copyText(store.mcpNewToken.token, 'token')"
          >
            <i class="bx bx-copy" aria-hidden="true"></i>
            {{ copied === 'token' ? t('settings.mcp.copied') : t('settings.mcp.copy') }}
          </button>
          <button
            type="button"
            data-action="mcp-dismiss-token"
            class="rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90"
            @click="store.dismissMcpNewToken()"
          >
            {{ t('settings.mcp.tokenDismiss') }}
          </button>
        </div>
      </div>
      <p v-if="copyError" role="alert" class="mt-2 text-[12px] text-mf-danger">{{ copyError }}</p>

      <form class="mt-3 flex flex-wrap items-end gap-2" @submit.prevent="generateMcp">
        <div class="flex min-w-[160px] flex-1 flex-col gap-1">
          <label for="mcp-token-label" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.tokenLabel') }}</label>
          <input
            id="mcp-token-label"
            v-model="mcpLabel"
            type="text"
            maxlength="100"
            autocomplete="off"
            :placeholder="t('settings.mcp.tokenLabelPlaceholder')"
            class="w-full rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="mcp-token-scope" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.tokenScopes') }}</label>
          <select
            id="mcp-token-scope"
            v-model="mcpScopes"
            data-mcp-token-scope
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option v-for="opt in scopeOptions" :key="opt.value" :value="opt.value">{{ t(opt.labelKey) }}</option>
          </select>
        </div>
        <div class="flex flex-col gap-1">
          <label for="mcp-token-project" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.tokenProject') }}</label>
          <select
            id="mcp-token-project"
            v-model="mcpProject"
            data-mcp-token-project
            class="max-w-[220px] rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option value="">{{ t('settings.mcp.tokenProjectAll') }}</option>
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </div>
        <button
          type="submit"
          data-action="mcp-token-generate"
          class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
          :disabled="store.mcpSaving"
        >
          {{ store.mcpSaving ? t('settings.mcp.tokenGenerating') : t('settings.mcp.tokenGenerate') }}
        </button>
      </form>

      <p v-if="store.mcpPermissionsLoading && store.mcpPermissions.length === 0" role="status" class="mt-3 flex items-center gap-2 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
        {{ t('settings.mcp.tokensLoading') }}
      </p>
      <p v-else-if="store.mcpPermissionsError" role="alert" class="mt-3 text-[13px] text-mf-danger">
        {{ t('settings.mcp.tokensError') }} {{ store.mcpPermissionsError }}
      </p>
      <p v-else-if="store.mcpPermissions.length === 0" class="mt-3 text-[13px] text-mf-muted">
        {{ t('settings.mcp.tokensEmpty') }}
      </p>
      <ul v-else class="mt-3 flex flex-col gap-2">
        <li
          v-for="perm in store.mcpPermissions"
          :key="perm.id"
          :data-token-id="perm.id"
          class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app/40 p-3"
        >
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-[13px] font-medium text-mf-text">{{ perm.label }}</span>
            <code data-token-mask class="rounded bg-mf-surface px-1.5 py-0.5 font-mono text-[11px] text-mf-muted">{{ perm.tokenMask }}</code>
            <span
              class="rounded-full px-2 py-0.5 text-[10px] font-medium"
              :class="perm.revokedAt ? 'bg-mf-danger/15 text-mf-danger' : 'bg-mf-success/15 text-mf-success'"
            >
              {{ perm.revokedAt ? t('settings.mcp.tokenStatusRevoked') : t('settings.mcp.tokenStatusActive') }}
            </span>
          </div>
          <div class="flex flex-wrap items-end gap-3">
            <div class="flex flex-col gap-1">
              <label :for="`mcp-perm-scope-${perm.id}`" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.tokenScopes') }}</label>
              <select
                :id="`mcp-perm-scope-${perm.id}`"
                :value="perm.scopes"
                :disabled="Boolean(perm.revokedAt) || store.mcpPermSavingId === perm.id"
                :data-perm-scope="perm.id"
                class="rounded-md border border-mf-border bg-mf-app px-2 py-1 text-[12px] text-mf-text disabled:opacity-60"
                @change="changeMcpScope(perm, $event)"
              >
                <option v-for="opt in scopeOptions" :key="opt.value" :value="opt.value">{{ t(opt.labelKey) }}</option>
              </select>
            </div>
            <div class="text-[12px] text-mf-muted">
              {{ t('settings.mcp.tokenProject') }}:
              <span class="text-mf-text">{{ perm.projectName || t('settings.mcp.tokenProjectAll') }}</span>
            </div>
            <div class="text-[12px] text-mf-muted">
              {{ t('settings.mcp.tokenLastUsedLabel') }}:
              <span class="text-mf-text">{{ perm.lastUsedAt ? formatTime(perm.lastUsedAt) : t('settings.mcp.tokenNeverUsed') }}</span>
            </div>
            <button
              v-if="!perm.revokedAt"
              type="button"
              :data-action="`mcp-token-revoke`"
              class="ml-auto rounded-md border border-mf-danger/40 px-2.5 py-1 text-[12px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
              :disabled="store.mcpPermSavingId === perm.id"
              @click="confirm = { type: 'mcpRevoke', id: perm.id, label: perm.label }"
            >
              {{ store.mcpPermSavingId === perm.id ? t('settings.mcp.tokenRevoking') : t('settings.mcp.tokenRevoke') }}
            </button>
          </div>
        </li>
      </ul>
    </section>

    <!-- ================= Local API ================= -->
    <section class="rounded-lg border border-mf-border bg-mf-surface p-4" data-local-section>
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.mcp.localTitle') }}</h4>
          <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.mcp.localDesc') }}</p>
        </div>
        <span
          v-if="store.localStatus"
          data-local-status
          class="rounded-md px-2 py-0.5 text-[11px] font-medium"
          :class="
            store.localStatus.running
              ? 'bg-mf-success/15 text-mf-success'
              : store.localStatus.enabled
                ? 'bg-mf-inspect/15 text-mf-inspect'
                : 'bg-mf-app text-mf-muted'
          "
        >
          {{
            store.localStatus.running
              ? t('settings.mcp.statusRunning')
              : store.localStatus.enabled
                ? t('settings.mcp.statusEnabledStopped')
                : t('settings.mcp.statusStopped')
          }}
        </span>
      </div>

      <p v-if="store.localLoading && !store.localStatus" role="status" class="mt-3 flex items-center gap-2 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin text-base" aria-hidden="true"></i>
        {{ t('settings.mcp.loading') }}
      </p>
      <div v-else-if="store.localError && !store.localStatus" class="mt-3">
        <p role="alert" class="text-[13px] text-mf-danger">{{ t('settings.mcp.loadError') }} {{ store.localError }}</p>
        <button
          type="button"
          class="mt-2 inline-flex items-center gap-1.5 rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
          @click="store.loadLocalApi(true)"
        >
          <i class="bx bx-refresh" aria-hidden="true"></i>
          {{ t('common.retry') }}
        </button>
      </div>
      <div v-else-if="store.localStatus" class="mt-3 flex flex-col gap-3">
        <dl class="grid grid-cols-1 gap-x-6 gap-y-2 text-[13px] sm:grid-cols-[150px_1fr]">
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.hostLabel') }}</dt>
          <dd class="font-mono text-mf-text">{{ store.localStatus.host }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.localBaseUrlLabel') }}</dt>
          <dd class="break-all font-mono text-mf-text" data-local-url>{{ store.localStatus.baseUrl }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.rateLabel') }}</dt>
          <dd class="text-mf-text">{{ t('settings.mcp.rateLimitInfo', { limit: store.localStatus.rateLimitPerMinute }) }}</dd>
          <dt class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.activeTokensLabel') }}</dt>
          <dd class="text-mf-text">{{ store.localStatus.activeTokens }}</dd>
        </dl>

        <p v-if="store.localStatus.lastError" role="alert" class="rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger">
          {{ store.localStatus.lastError }}
        </p>

        <div class="flex flex-wrap items-end gap-2">
          <div class="flex flex-col gap-1">
            <label for="local-port" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.portLabel') }}</label>
            <input
              id="local-port"
              v-model="localPortInput"
              data-local-port
              type="number"
              min="1024"
              max="65535"
              class="w-36 rounded-md border border-mf-border bg-mf-app px-3 py-1.5 font-mono text-[13px] text-mf-text disabled:opacity-60"
              :disabled="store.localStatus.enabled || store.localSaving"
            />
          </div>
          <button
            type="button"
            data-action="local-port-save"
            class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text transition-colors hover:bg-mf-app disabled:opacity-60"
            :disabled="store.localStatus.enabled || store.localSaving"
            @click="saveLocalPort"
          >
            {{ t('settings.mcp.portSave') }}
          </button>
          <button
            v-if="!store.localStatus.enabled"
            type="button"
            data-action="local-enable"
            class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
            :disabled="store.localSaving"
            @click="confirm = { type: 'localEnable' }"
          >
            <i class="bx bx-play" aria-hidden="true"></i>
            {{ t('settings.mcp.enable') }}
          </button>
          <button
            v-else
            type="button"
            data-action="local-disable"
            class="rounded-md border border-mf-danger/40 px-3 py-1.5 text-[13px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
            :disabled="store.localSaving"
            @click="confirm = { type: 'localDisable' }"
          >
            <i class="bx bx-stop" aria-hidden="true"></i>
            {{ t('settings.mcp.disable') }}
          </button>
          <span v-if="store.localSaving" role="status" class="flex items-center gap-1.5 text-[12px] text-mf-muted">
            <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
            {{ t('settings.mcp.working') }}
          </span>
          <span v-else-if="localPortMessage" role="status" class="text-[12px] text-mf-success">{{ localPortMessage }}</span>
        </div>
        <p class="text-[12px] text-mf-muted">{{ t('settings.mcp.localSecurityNote') }}</p>
        <p v-if="store.localActionError" role="alert" data-local-error class="text-[12px] text-mf-danger">
          {{ store.localActionError }}
        </p>

        <div class="rounded-md border border-mf-border bg-mf-app/50 p-3">
          <h5 class="text-[13px] font-semibold text-mf-text">{{ t('settings.mcp.localEndpointsTitle') }}</h5>
          <p class="mt-0.5 text-[12px] text-mf-muted">{{ t('settings.mcp.localEndpointsDesc') }}</p>
          <ul class="mt-2 flex flex-col gap-1">
            <li v-for="ep in localEndpoints" :key="ep" class="break-all font-mono text-[11px] text-mf-text">{{ ep }}</li>
          </ul>
        </div>
      </div>
    </section>

    <!-- ================= Local API Tokens ================= -->
    <section class="rounded-lg border border-mf-border bg-mf-surface p-4" data-local-tokens>
      <h4 class="text-[14px] font-semibold text-mf-text">{{ t('settings.mcp.localTokensTitle') }}</h4>
      <p class="mt-0.5 text-[13px] text-mf-muted">{{ t('settings.mcp.localTokensDesc') }}</p>

      <div
        v-if="store.localNewToken"
        data-local-new-token
        class="mt-3 rounded-md border border-mf-inspect/50 bg-mf-inspect/10 p-3"
      >
        <p class="text-[13px] font-semibold text-mf-text">{{ t('settings.mcp.tokenOnceTitle') }}</p>
        <p class="mt-0.5 text-[12px] text-mf-muted">{{ t('settings.mcp.tokenOnceDesc') }}</p>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <code data-local-token-value class="min-w-0 flex-1 break-all rounded bg-mf-surface px-2 py-1.5 font-mono text-[12px] text-mf-text">{{ store.localNewToken.token }}</code>
          <button
            type="button"
            data-action="local-copy-token"
            class="inline-flex items-center gap-1 rounded-md border border-mf-border px-2.5 py-1 text-[12px] font-medium text-mf-text hover:bg-mf-app"
            @click="copyText(store.localNewToken.token, 'local-token')"
          >
            <i class="bx bx-copy" aria-hidden="true"></i>
            {{ copied === 'local-token' ? t('settings.mcp.copied') : t('settings.mcp.copy') }}
          </button>
          <button
            type="button"
            data-action="local-dismiss-token"
            class="rounded-md bg-mf-primary px-2.5 py-1 text-[12px] font-medium text-white hover:opacity-90"
            @click="store.dismissLocalNewToken()"
          >
            {{ t('settings.mcp.tokenDismiss') }}
          </button>
        </div>
      </div>

      <form class="mt-3 flex flex-wrap items-end gap-2" @submit.prevent="generateLocal">
        <div class="flex min-w-[160px] flex-1 flex-col gap-1">
          <label for="local-token-label" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.tokenLabel') }}</label>
          <input
            id="local-token-label"
            v-model="localLabel"
            type="text"
            maxlength="100"
            autocomplete="off"
            :placeholder="t('settings.mcp.tokenLabelPlaceholder')"
            class="w-full rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label for="local-token-scope" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.tokenScopes') }}</label>
          <select
            id="local-token-scope"
            v-model="localScopes"
            data-local-token-scope
            class="rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option v-for="opt in scopeOptions" :key="opt.value" :value="opt.value">{{ t(opt.labelKey) }}</option>
          </select>
        </div>
        <div class="flex flex-col gap-1">
          <label for="local-token-project" class="text-[11px] font-medium text-mf-muted">{{ t('settings.mcp.tokenProject') }}</label>
          <select
            id="local-token-project"
            v-model="localProject"
            data-local-token-project
            class="max-w-[220px] rounded-md border border-mf-border bg-mf-app px-3 py-1.5 text-[13px] text-mf-text"
          >
            <option value="">{{ t('settings.mcp.tokenProjectAll') }}</option>
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </div>
        <button
          type="submit"
          data-action="local-token-generate"
          class="rounded-md bg-mf-primary px-3 py-1.5 text-[13px] font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-60"
          :disabled="store.localSaving"
        >
          {{ store.localSaving ? t('settings.mcp.tokenGenerating') : t('settings.mcp.tokenGenerate') }}
        </button>
      </form>

      <p v-if="store.localTokensLoading && store.localTokens.length === 0" role="status" class="mt-3 flex items-center gap-2 text-[13px] text-mf-muted">
        <i class="bx bx-loader-alt bx-spin" aria-hidden="true"></i>
        {{ t('settings.mcp.tokensLoading') }}
      </p>
      <p v-else-if="store.localTokensError" role="alert" class="mt-3 text-[13px] text-mf-danger">
        {{ t('settings.mcp.tokensError') }} {{ store.localTokensError }}
      </p>
      <p v-else-if="store.localTokens.length === 0" class="mt-3 text-[13px] text-mf-muted">
        {{ t('settings.mcp.tokensEmpty') }}
      </p>
      <ul v-else class="mt-3 flex flex-col gap-2">
        <li
          v-for="tok in store.localTokens"
          :key="tok.id"
          :data-local-token-id="tok.id"
          class="flex flex-col gap-2 rounded-md border border-mf-border bg-mf-app/40 p-3"
        >
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-[13px] font-medium text-mf-text">{{ tok.label }}</span>
            <code data-token-mask class="rounded bg-mf-surface px-1.5 py-0.5 font-mono text-[11px] text-mf-muted">{{ tok.tokenMask }}</code>
            <span
              class="rounded-full px-2 py-0.5 text-[10px] font-medium"
              :class="tok.revokedAt ? 'bg-mf-danger/15 text-mf-danger' : 'bg-mf-success/15 text-mf-success'"
            >
              {{ tok.revokedAt ? t('settings.mcp.tokenStatusRevoked') : t('settings.mcp.tokenStatusActive') }}
            </span>
          </div>
          <div class="flex flex-wrap items-center gap-3 text-[12px] text-mf-muted">
            <span>{{ t('settings.mcp.tokenScopes') }}: <span class="text-mf-text">{{ t(scopeOptions.find((o) => o.value === tok.scopes)?.labelKey ?? 'settings.mcp.scopeRead') }}</span></span>
            <span>{{ t('settings.mcp.tokenProject') }}: <span class="text-mf-text">{{ tok.projectName || t('settings.mcp.tokenProjectAll') }}</span></span>
            <span>{{ t('settings.mcp.tokenLastUsedLabel') }}: <span class="text-mf-text">{{ tok.lastUsedAt ? formatTime(tok.lastUsedAt) : t('settings.mcp.tokenNeverUsed') }}</span></span>
            <button
              v-if="!tok.revokedAt"
              type="button"
              data-action="local-token-revoke"
              class="ml-auto rounded-md border border-mf-danger/40 px-2.5 py-1 text-[12px] font-medium text-mf-danger transition-colors hover:bg-mf-danger/10 disabled:opacity-60"
              :disabled="store.localRevokingId === tok.id"
              @click="confirm = { type: 'localRevoke', id: tok.id, label: tok.label }"
            >
              {{ store.localRevokingId === tok.id ? t('settings.mcp.tokenRevoking') : t('settings.mcp.tokenRevoke') }}
            </button>
          </div>
        </li>
      </ul>
    </section>

    <ModalDialog v-if="confirm" :title="confirmMeta.title" @close="confirm = null">
      <p class="text-[13px] text-mf-text">{{ confirmMeta.body }}</p>
      <template #footer>
        <button
          type="button"
          class="rounded-md border border-mf-border px-3 py-1.5 text-[13px] font-medium text-mf-text hover:bg-mf-app"
          :disabled="confirmBusy"
          @click="confirm = null"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          data-action="confirm-dialog-submit"
          class="rounded-md px-3 py-1.5 text-[13px] font-medium text-white disabled:opacity-60"
          :class="confirmMeta.danger ? 'bg-mf-danger' : 'bg-mf-primary'"
          :disabled="confirmBusy"
          @click="runConfirm"
        >
          {{ confirmMeta.button }}
        </button>
      </template>
    </ModalDialog>
  </div>
</template>
