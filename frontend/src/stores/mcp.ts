import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  LocalApiDisable,
  LocalApiEnable,
  LocalApiSetPort,
  LocalApiStatus,
  LocalApiTokenGenerate,
  LocalApiTokenRevoke,
  LocalApiTokensList,
  McpDisable,
  McpEnable,
  McpPermissionsList,
  McpPermissionsSet,
  McpSetPort,
  McpStatus,
  McpTokenGenerate,
  McpTokenRevoke,
  OpenCodeSetEnabled,
  OpenCodeStatus,
} from '../../wailsjs/go/main/App'
import type { localapi, mcp, opencode } from '../../wailsjs/go/models'
import { call, toApiError } from '../lib/api'

export interface TokenFormInput {
  label: string
  scopes: string
  projectId: string
}

export const useMcpStore = defineStore('mcp', () => {
  // --- MCP Server ---
  const mcpStatus = ref<mcp.Status | null>(null)
  const mcpLoading = ref(false)
  const mcpLoaded = ref(false)
  const mcpError = ref<string | null>(null)
  const mcpSaving = ref(false)
  const mcpActionError = ref<string | null>(null)

  const mcpPermissions = ref<mcp.PermissionView[]>([])
  const mcpPermissionsLoading = ref(false)
  const mcpPermissionsError = ref<string | null>(null)
  // Token asli hanya disimpan di memori sampai pengguna menutup panel sekali-tampil.
  const mcpNewToken = ref<mcp.TokenGenerated | null>(null)
  const mcpPermSavingId = ref<string | null>(null)

  // --- Local API ---
  const localStatus = ref<localapi.Status | null>(null)
  const localLoading = ref(false)
  const localLoaded = ref(false)
  const localError = ref<string | null>(null)
  const localSaving = ref(false)
  const localActionError = ref<string | null>(null)

  const localTokens = ref<localapi.TokenView[]>([])
  const localTokensLoading = ref(false)
  const localTokensError = ref<string | null>(null)
  const localNewToken = ref<localapi.TokenGenerated | null>(null)
  const localRevokingId = ref<string | null>(null)

  // --- OpenCode (feature flag) ---
  const openCodeStatus = ref<opencode.Status | null>(null)
  const openCodeLoading = ref(false)
  const openCodeLoaded = ref(false)
  const openCodeError = ref<string | null>(null)
  const openCodeSaving = ref(false)
  const openCodeActionError = ref<string | null>(null)

  // --- MCP actions ---

  async function loadMcp(force = false): Promise<void> {
    if (mcpLoading.value || (mcpLoaded.value && !force)) return
    mcpLoading.value = true
    mcpError.value = null
    try {
      const st = await call(McpStatus)
      mcpStatus.value = st
      mcpLoaded.value = true
    } catch (e) {
      mcpError.value = toApiError(e).message
    } finally {
      mcpLoading.value = false
    }
    await loadMcpPermissions()
  }

  async function loadMcpPermissions(): Promise<void> {
    if (mcpPermissionsLoading.value) return
    mcpPermissionsLoading.value = true
    mcpPermissionsError.value = null
    try {
      const list = await call(McpPermissionsList)
      mcpPermissions.value = Array.isArray(list) ? list : []
    } catch (e) {
      mcpPermissionsError.value = toApiError(e).message
    } finally {
      mcpPermissionsLoading.value = false
    }
  }

  async function setMcpPort(port: number): Promise<boolean> {
    if (mcpSaving.value) return false
    mcpSaving.value = true
    mcpActionError.value = null
    try {
      mcpStatus.value = await call(McpSetPort, port)
      return true
    } catch (e) {
      mcpActionError.value = toApiError(e).message
      return false
    } finally {
      mcpSaving.value = false
    }
  }

  async function enableMcp(port = 0): Promise<boolean> {
    if (mcpSaving.value) return false
    mcpSaving.value = true
    mcpActionError.value = null
    try {
      mcpStatus.value = await call(McpEnable, port)
      return true
    } catch (e) {
      mcpActionError.value = toApiError(e).message
      return false
    } finally {
      mcpSaving.value = false
    }
  }

  async function disableMcp(): Promise<boolean> {
    if (mcpSaving.value) return false
    mcpSaving.value = true
    mcpActionError.value = null
    try {
      mcpStatus.value = await call(McpDisable)
      return true
    } catch (e) {
      mcpActionError.value = toApiError(e).message
      return false
    } finally {
      mcpSaving.value = false
    }
  }

  async function generateMcpToken(input: TokenFormInput): Promise<boolean> {
    if (mcpSaving.value) return false
    mcpSaving.value = true
    mcpActionError.value = null
    try {
      const generated = await call(McpTokenGenerate, {
        label: input.label,
        scopes: input.scopes,
        projectId: input.projectId,
      })
      mcpNewToken.value = generated
      await loadMcpPermissions()
      return true
    } catch (e) {
      mcpActionError.value = toApiError(e).message
      return false
    } finally {
      mcpSaving.value = false
    }
  }

  function dismissMcpNewToken(): void {
    mcpNewToken.value = null
  }

  async function setMcpPermission(upd: mcp.PermissionUpdate): Promise<boolean> {
    if (mcpPermSavingId.value) return false
    mcpPermSavingId.value = upd.id
    mcpActionError.value = null
    try {
      const updated = await call(McpPermissionsSet, upd)
      const idx = mcpPermissions.value.findIndex((p) => p.id === upd.id)
      if (idx >= 0) mcpPermissions.value.splice(idx, 1, updated)
      return true
    } catch (e) {
      mcpActionError.value = toApiError(e).message
      return false
    } finally {
      mcpPermSavingId.value = null
    }
  }

  async function revokeMcpToken(id: string): Promise<boolean> {
    if (mcpPermSavingId.value) return false
    mcpPermSavingId.value = id
    mcpActionError.value = null
    try {
      await call(McpTokenRevoke, id)
      await loadMcpPermissions()
      return true
    } catch (e) {
      mcpActionError.value = toApiError(e).message
      return false
    } finally {
      mcpPermSavingId.value = null
    }
  }

  // --- Local API actions ---

  async function loadLocalApi(force = false): Promise<void> {
    if (localLoading.value || (localLoaded.value && !force)) return
    localLoading.value = true
    localError.value = null
    try {
      localStatus.value = await call(LocalApiStatus)
      localLoaded.value = true
    } catch (e) {
      localError.value = toApiError(e).message
    } finally {
      localLoading.value = false
    }
    await loadLocalTokens()
  }

  async function loadLocalTokens(): Promise<void> {
    if (localTokensLoading.value) return
    localTokensLoading.value = true
    localTokensError.value = null
    try {
      const list = await call(LocalApiTokensList)
      localTokens.value = Array.isArray(list) ? list : []
    } catch (e) {
      localTokensError.value = toApiError(e).message
    } finally {
      localTokensLoading.value = false
    }
  }

  async function setLocalPort(port: number): Promise<boolean> {
    if (localSaving.value) return false
    localSaving.value = true
    localActionError.value = null
    try {
      localStatus.value = await call(LocalApiSetPort, port)
      return true
    } catch (e) {
      localActionError.value = toApiError(e).message
      return false
    } finally {
      localSaving.value = false
    }
  }

  async function enableLocalApi(port = 0): Promise<boolean> {
    if (localSaving.value) return false
    localSaving.value = true
    localActionError.value = null
    try {
      localStatus.value = await call(LocalApiEnable, port)
      return true
    } catch (e) {
      localActionError.value = toApiError(e).message
      return false
    } finally {
      localSaving.value = false
    }
  }

  async function disableLocalApi(): Promise<boolean> {
    if (localSaving.value) return false
    localSaving.value = true
    localActionError.value = null
    try {
      localStatus.value = await call(LocalApiDisable)
      return true
    } catch (e) {
      localActionError.value = toApiError(e).message
      return false
    } finally {
      localSaving.value = false
    }
  }

  async function generateLocalToken(input: TokenFormInput): Promise<boolean> {
    if (localSaving.value) return false
    localSaving.value = true
    localActionError.value = null
    try {
      const generated = await call(LocalApiTokenGenerate, {
        label: input.label,
        scopes: input.scopes,
        projectId: input.projectId,
      })
      localNewToken.value = generated
      await loadLocalTokens()
      return true
    } catch (e) {
      localActionError.value = toApiError(e).message
      return false
    } finally {
      localSaving.value = false
    }
  }

  function dismissLocalNewToken(): void {
    localNewToken.value = null
  }

  async function revokeLocalToken(id: string): Promise<boolean> {
    if (localRevokingId.value) return false
    localRevokingId.value = id
    localActionError.value = null
    try {
      await call(LocalApiTokenRevoke, id)
      await loadLocalTokens()
      return true
    } catch (e) {
      localActionError.value = toApiError(e).message
      return false
    } finally {
      localRevokingId.value = null
    }
  }

  // --- OpenCode actions ---

  async function loadOpenCode(force = false): Promise<void> {
    if (openCodeLoading.value || (openCodeLoaded.value && !force)) return
    openCodeLoading.value = true
    openCodeError.value = null
    try {
      openCodeStatus.value = await call(OpenCodeStatus)
      openCodeLoaded.value = true
    } catch (e) {
      openCodeError.value = toApiError(e).message
    } finally {
      openCodeLoading.value = false
    }
  }

  async function setOpenCodeEnabled(enabled: boolean): Promise<boolean> {
    if (openCodeSaving.value) return false
    openCodeSaving.value = true
    openCodeActionError.value = null
    try {
      openCodeStatus.value = await call(OpenCodeSetEnabled, enabled)
      return true
    } catch (e) {
      openCodeActionError.value = toApiError(e).message
      return false
    } finally {
      openCodeSaving.value = false
    }
  }

  function reset(): void {
    mcpStatus.value = null
    mcpLoaded.value = false
    mcpError.value = null
    mcpActionError.value = null
    mcpPermissions.value = []
    mcpNewToken.value = null
    localStatus.value = null
    localLoaded.value = false
    localError.value = null
    localActionError.value = null
    localTokens.value = []
    localNewToken.value = null
    openCodeStatus.value = null
    openCodeLoaded.value = false
    openCodeError.value = null
    openCodeActionError.value = null
  }

  return {
    mcpStatus, mcpLoading, mcpLoaded, mcpError, mcpSaving, mcpActionError,
    mcpPermissions, mcpPermissionsLoading, mcpPermissionsError, mcpNewToken, mcpPermSavingId,
    localStatus, localLoading, localLoaded, localError, localSaving, localActionError,
    localTokens, localTokensLoading, localTokensError, localNewToken, localRevokingId,
    openCodeStatus, openCodeLoading, openCodeLoaded, openCodeError, openCodeSaving, openCodeActionError,
    loadMcp, loadMcpPermissions, setMcpPort, enableMcp, disableMcp, generateMcpToken,
    dismissMcpNewToken, setMcpPermission, revokeMcpToken,
    loadLocalApi, loadLocalTokens, setLocalPort, enableLocalApi, disableLocalApi,
    generateLocalToken, dismissLocalNewToken, revokeLocalToken,
    loadOpenCode, setOpenCodeEnabled, reset,
  }
})
