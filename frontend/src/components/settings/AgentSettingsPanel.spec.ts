import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  AgentPolicyGet,
  AgentPolicySet,
  TerminalAllowlistGet,
  TerminalAllowlistSet,
} from '../../../wailsjs/go/main/App'
import type { permissions, projects } from '../../../wailsjs/go/models'
import AgentSettingsPanel from './AgentSettingsPanel.vue'
import { useProjectStore } from '../../stores/project'
import { useTasksStore } from '../../stores/tasks'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  AgentPolicyGet: vi.fn(),
  AgentPolicySet: vi.fn(),
  TerminalAllowlistGet: vi.fn(),
  TerminalAllowlistSet: vi.fn(),
}))

enableAutoUnmount(afterEach)

function project(id: string, name: string): projects.Project {
  return {
    id,
    userId: '',
    name,
    description: '',
    status: 'active',
    templateId: '',
    templateKey: 'blank',
    templateName: 'Kosong',
    deletedAt: '',
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  } as unknown as projects.Project
}

async function mountPanel(withProject = true) {
  const pinia = createPinia()
  setActivePinia(pinia)
  if (withProject) {
    const store = useProjectStore()
    store.projects = [project('p1', 'Proyek Agent')]
    store.activeProjectId = 'p1'
  }
  const wrapper = mount(AgentSettingsPanel, { global: { plugins: [pinia] } })
  await flushPromises()
  return { wrapper, tasksStore: useTasksStore() }
}

describe('AgentSettingsPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.resetAllMocks()
    vi.mocked(AgentPolicyGet).mockResolvedValue({ maxAutoLevel: 2 } as permissions.Policy)
    vi.mocked(AgentPolicySet).mockImplementation(async (_pid: string, policy: permissions.Policy) => policy)
    vi.mocked(TerminalAllowlistGet).mockResolvedValue(['go test ./...'])
    vi.mocked(TerminalAllowlistSet).mockImplementation(async (_pid: string, list: string[]) => list)
  })

  it('memuat policy & allowlist proyek dan menampilkan catatan L4 selalu approval', async () => {
    const { wrapper } = await mountPanel()
    expect(AgentPolicyGet).toHaveBeenCalledWith('p1')
    expect(TerminalAllowlistGet).toHaveBeenCalledWith('p1')
    const select = wrapper.find('#agent-max-auto-level').element as HTMLSelectElement
    expect(select.value).toBe('2')
    expect(wrapper.find('[data-allowlist-entry="go test ./..."]').exists()).toBe(true)
    expect(wrapper.text()).toContain(id.settings.agent.l4Note)
  })

  it('mengubah max auto level memanggil AgentPolicySet dan menampilkan status tersimpan', async () => {
    const { wrapper } = await mountPanel()
    await wrapper.find('#agent-max-auto-level').setValue('3')
    await flushPromises()

    expect(AgentPolicySet).toHaveBeenCalledWith('p1', { maxAutoLevel: 3 })
    expect(wrapper.text()).toContain(id.settings.agent.saved)
  })

  it('kegagalan menyimpan policy menampilkan error dan mengembalikan pilihan', async () => {
    vi.mocked(AgentPolicySet).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Max auto level tidak valid.' }),
    )
    const { wrapper } = await mountPanel()
    const select = wrapper.find('#agent-max-auto-level')
    await select.setValue('3')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('tidak valid')
    expect((select.element as HTMLSelectElement).value).toBe('2')
  })

  it('menambah & menghapus entri allowlist lewat TerminalAllowlistSet', async () => {
    const { wrapper } = await mountPanel()
    await wrapper.find('#agent-allowlist-input').setValue('npm test:*')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(TerminalAllowlistSet).toHaveBeenCalledWith('p1', ['go test ./...', 'npm test:*'])
    expect(wrapper.find('[data-allowlist-entry="npm test:*"]').exists()).toBe(true)
    expect((wrapper.find('#agent-allowlist-input').element as HTMLInputElement).value).toBe('')

    await wrapper.find('[data-allowlist-entry="go test ./..."] [data-action="agent-allowlist-remove"]').trigger('click')
    await flushPromises()
    expect(TerminalAllowlistSet).toHaveBeenLastCalledWith('p1', ['npm test:*'])
    expect(wrapper.find('[data-allowlist-entry="go test ./..."]').exists()).toBe(false)
  })

  it('menolak entri allowlist injeksi dari backend dan menampilkan pesan', async () => {
    vi.mocked(TerminalAllowlistSet).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-VAL-400', message: 'Perintah allowlist memuat karakter shell yang tidak diizinkan.' }),
    )
    const { wrapper } = await mountPanel()
    await wrapper.find('#agent-allowlist-input').setValue('npm test && rm -rf /')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('karakter shell')
    expect((wrapper.find('#agent-allowlist-input').element as HTMLInputElement).value).toBe('npm test && rm -rf /')
    expect(wrapper.find('[data-allowlist-entry="npm test && rm -rf /"]').exists()).toBe(false)
  })

  it('tanpa proyek aktif menampilkan pesan jujur tanpa memanggil binding', async () => {
    const { wrapper } = await mountPanel(false)
    expect(wrapper.text()).toContain(id.settings.agent.noProject)
    expect(AgentPolicyGet).not.toHaveBeenCalled()
    expect(TerminalAllowlistGet).not.toHaveBeenCalled()
  })

  it('error pemuatan policy & allowlist ditampilkan', async () => {
    vi.mocked(AgentPolicyGet).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-DB-500', message: 'gagal membaca policy' }),
    )
    vi.mocked(TerminalAllowlistGet).mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-DB-500', message: 'gagal membaca allowlist' }),
    )
    const { wrapper } = await mountPanel()
    expect(wrapper.text()).toContain('gagal membaca policy')
    expect(wrapper.text()).toContain('gagal membaca allowlist')
  })
})
