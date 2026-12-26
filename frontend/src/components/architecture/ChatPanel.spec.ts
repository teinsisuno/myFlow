import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ArchitectureChatSend } from '../../../wailsjs/go/main/App'
import type { architecture, features } from '../../../wailsjs/go/models'
import ChatPanel from './ChatPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'
import { useAiFeaturesStore } from '../../stores/aiFeatures'

vi.mock('../../../wailsjs/go/main/App', () => ({
  ArchitectureChatSend: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedChatSend = vi.mocked(ArchitectureChatSend)

function msg(msgId: string, over: Partial<Record<string, unknown>> = {}): architecture.Message {
  return {
    id: msgId,
    projectId: 'p1',
    sessionId: '',
    role: 'user',
    content: 'Halo',
    meta: {},
    createdAt: '2026-12-24T10:00:00Z',
    ...over,
  } as unknown as architecture.Message
}

function setStatus(over: Partial<Record<string, unknown>> = {}): void {
  const store = useAiFeaturesStore()
  store.status = {
    projectId: 'p1',
    configured: true,
    reason: '',
    providerCount: 1,
    modelCount: 1,
    defaultModel: {
      id: 'm1',
      providerId: 'prov1',
      modelId: 'gpt-mock',
      displayName: 'Model Mock',
      contextBudget: 16000,
      maxOutputTokens: 4096,
      supportsJsonSchema: true,
      cost: {},
      createdAt: '',
      updatedAt: '',
    },
    defaultProviderName: 'Provider Mock',
    designVersion: 0,
    ...over,
  } as unknown as features.Status
}

function mountPanel(messages: architecture.Message[], extra: Record<string, unknown> = {}) {
  return mount(ChatPanel, {
    props: { projectId: 'p1', messages, loading: false, error: null, ...extra },
  })
}

describe('ChatPanel', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setI18nLocale('id')
    setStatus()
    mockedChatSend.mockReset().mockResolvedValue({
      taskId: 't1',
      userMessage: msg('m-user'),
      assistantMessage: msg('m-ai', { role: 'assistant', content: 'Balasan' }),
      usage: { prompt_tokens: 1, completion_tokens: 1, total_tokens: 2 },
    } as unknown as features.ChatResult)
  })

  afterEach(() => {
    setI18nLocale('id')
  })

  it('menampilkan pesan dengan markdown tersanitasi dan label role', async () => {
    const wrapper = mountPanel([
      msg('m1', { content: '**Halo** arsitek' }),
      msg('m2', { role: 'assistant', content: 'Balasan **asisten**' }),
      msg('m3', { content: '<script>alert(1)</script> dan <img src=x onerror=alert(1)>' }),
    ])
    await flushPromises()

    const first = wrapper.find('[data-message-id="m1"]')
    expect(first.text()).toContain(id.architecture.you)
    expect(first.html()).toContain('<strong>Halo</strong>')
    expect(first.text()).toContain('Halo arsitek')

    const second = wrapper.find('[data-message-id="m2"]')
    expect(second.text()).toContain(id.architecture.assistant)
    expect(second.html()).toContain('<strong>asisten</strong>')

    // Script/HTML mentah dari pesan tidak pernah dieksekusi atau menjadi elemen.
    const third = wrapper.find('[data-message-id="m3"]')
    expect(third.html()).not.toContain('<script')
    expect(third.find('script').exists()).toBe(false)
    expect(third.find('img').exists()).toBe(false)
    expect(third.find('[onerror]').exists()).toBe(false)

    // Tombol "Jadikan Keputusan" lama sudah tidak ada di alur dokumen baru.
    expect(second.find('[data-action="decision-from-message"]').exists()).toBe(false)
  })

  it('menampilkan empty state jujur saat belum ada pesan', async () => {
    const wrapper = mountPanel([])
    await flushPromises()

    expect(wrapper.text()).toContain(id.architecture.messagesEmpty)
    expect(wrapper.text()).toContain(id.architecture.messagesEmptyHint)
  })

  it('mengirim pesan lewat ArchitectureChatSend lalu emit changed', async () => {
    const wrapper = mountPanel([])
    await flushPromises()

    await wrapper.find('#arch-chat-input').setValue('  Gunakan PostgreSQL  ')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedChatSend).toHaveBeenCalledWith('p1', 'Gunakan PostgreSQL')
    expect((wrapper.find('#arch-chat-input').element as HTMLTextAreaElement).value).toBe('')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('menampilkan peringatan docsSyncError dan menghapusnya saat kirim berikutnya sukses', async () => {
    mockedChatSend.mockResolvedValueOnce({
      taskId: 't1',
      userMessage: msg('u1'),
      assistantMessage: msg('a1', { role: 'assistant', content: 'Balasan' }),
      usage: { prompt_tokens: 1, completion_tokens: 1, total_tokens: 2 },
      docsSyncError: 'Sinkronisasi dokumen gagal.',
    } as unknown as features.ChatResult)
    const wrapper = mountPanel([])
    await flushPromises()
    await wrapper.find('#arch-chat-input').setValue('Halo')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    const warning = wrapper.find('[data-chat-sync-warning]')
    expect(warning.exists()).toBe(true)
    expect(warning.text()).toContain('Sinkronisasi dokumen gagal.')

    mockedChatSend.mockResolvedValueOnce({
      taskId: 't2',
      userMessage: msg('u2'),
      assistantMessage: msg('a2', { role: 'assistant', content: 'Balasan 2' }),
      usage: { prompt_tokens: 1, completion_tokens: 1, total_tokens: 2 },
    } as unknown as features.ChatResult)
    await wrapper.find('#arch-chat-input').setValue('Halo lagi')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[data-chat-sync-warning]').exists()).toBe(false)
  })

  it('input kosong tidak dapat dikirim', async () => {
    const wrapper = mountPanel([])
    await flushPromises()

    await wrapper.find('#arch-chat-input').setValue('   ')
    expect(wrapper.find('[data-action="send"]').attributes('disabled')).toBeDefined()
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(mockedChatSend).not.toHaveBeenCalled()
  })

  it('tanpa provider: tombol kirim nonaktif dan menampilkan state belum terkonfigurasi dengan tautan Settings', async () => {
    setStatus({
      configured: false,
      reason: 'no_provider',
      providerCount: 0,
      modelCount: 0,
      defaultModel: undefined,
      defaultProviderName: '',
    })
    const wrapper = mountPanel([])
    await flushPromises()

    expect(wrapper.find('[data-ai-unavailable]').text()).toContain(id.ai.unavailable.noProvider)
    const link = wrapper.find('[data-ai-settings-link]')
    expect(link.exists()).toBe(true)
    expect(link.attributes('href') ?? link.attributes('to')).toBe('/settings?tab=ai')
    await wrapper.find('#arch-chat-input').setValue('Halo')
    expect(wrapper.find('[data-action="send"]').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain(id.architecture.notConfigured)
  })

  it('menampilkan provider, model, dan agent dari model default proyek', async () => {
    const wrapper = mountPanel([])
    await flushPromises()

    const selects = wrapper.findAll('select')
    expect(selects).toHaveLength(3)
    expect(wrapper.find('#arch-provider').text()).toContain('Provider Mock')
    expect(wrapper.find('#arch-model').text()).toContain('Model Mock')
    expect(wrapper.find('#arch-agent').text()).toContain(id.ai.architecture.agentAssistant)
    for (const sel of selects) {
      expect(sel.attributes('disabled')).toBeDefined()
      expect(sel.attributes('title')).toBe(id.ai.architecture.selectorSource)
    }
    expect(wrapper.text()).toContain(id.ai.architecture.streamNote)
  })

  it('error kirim ditampilkan dan draf tidak hilang', async () => {
    mockedChatSend.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-AI-UPSTREAM', message: 'provider gagal' }),
    )
    const wrapper = mountPanel([])
    await flushPromises()

    await wrapper.find('#arch-chat-input').setValue('Pesan penting')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('provider gagal')
    expect((wrapper.find('#arch-chat-input').element as HTMLTextAreaElement).value).toBe('Pesan penting')
    // Pesan pengguna mungkin sudah tersimpan sebelum AI gagal → daftar dimuat ulang.
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('menampilkan balasan streaming aman (markdown tersanitasi) dari event ai:stream', async () => {
    let handler: ((data: unknown) => void) | null = null
    ;(window as unknown as { runtime?: unknown }).runtime = {
      EventsOnMultiple: (name: string, cb: (data: unknown) => void) => {
        if (name === 'ai:stream') handler = cb
        return () => {}
      },
      EventsOff: () => {},
    }
    let resolveSend: (value: features.ChatResult) => void = () => {}
    mockedChatSend.mockImplementationOnce(
      () =>
        new Promise<features.ChatResult>((resolve) => {
          resolveSend = resolve
        }),
    )
    const wrapper = mountPanel([])
    await flushPromises()
    await wrapper.find('#arch-chat-input').setValue('Halo AI')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(handler).not.toBeNull()
    handler!({ projectId: 'p1', taskId: 't1', delta: '**Halo** ' })
    handler!({ projectId: 'p-lain', taskId: 't1', delta: 'abaikan' })
    handler!({ projectId: 'p1', taskId: 't1', delta: '<script>alert(1)</script>aman' })
    await flushPromises()

    const bubble = wrapper.find('[data-streaming-message]')
    expect(bubble.exists()).toBe(true)
    expect(bubble.html()).toContain('<strong>Halo</strong>')
    expect(bubble.html()).not.toContain('<script')
    expect(bubble.text()).not.toContain('abaikan')

    resolveSend({
      taskId: 't1',
      userMessage: msg('u'),
      assistantMessage: msg('a', { role: 'assistant', content: 'Halo aman' }),
      usage: { prompt_tokens: 0, completion_tokens: 0, total_tokens: 0 },
    } as unknown as features.ChatResult)
    await flushPromises()
    expect(wrapper.find('[data-streaming-message]').exists()).toBe(false)
    delete (window as unknown as { runtime?: unknown }).runtime
  })

  it('loading dan error memuat menampilkan state yang benar dengan Coba lagi', async () => {
    const loading = mountPanel([], { loading: true })
    await flushPromises()
    expect(loading.text()).toContain(id.architecture.loading)

    const failed = mountPanel([], { error: 'database sibuk' })
    await flushPromises()
    expect(failed.text()).toContain(id.architecture.loadError)
    expect(failed.text()).toContain('database sibuk')
    await failed.find('button').trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
