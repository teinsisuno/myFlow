import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { ArchitectureMessageAppend } from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import ChatPanel from './ChatPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  ArchitectureMessageAppend: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedAppend = vi.mocked(ArchitectureMessageAppend)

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

function mountPanel(messages: architecture.Message[], extra: Record<string, unknown> = {}) {
  return mount(ChatPanel, {
    props: { projectId: 'p1', messages, loading: false, error: null, ...extra },
  })
}

describe('ChatPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedAppend.mockReset().mockResolvedValue(msg('m-baru'))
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
  })

  it('menampilkan empty state jujur saat belum ada pesan', async () => {
    const wrapper = mountPanel([])
    await flushPromises()

    expect(wrapper.text()).toContain(id.architecture.messagesEmpty)
    expect(wrapper.text()).toContain(id.architecture.messagesEmptyHint)
  })

  it('mengirim pesan pengguna lewat ArchitectureMessageAppend lalu emit changed', async () => {
    const wrapper = mountPanel([])
    await flushPromises()

    await wrapper.find('#arch-chat-input').setValue('  Gunakan PostgreSQL  ')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedAppend).toHaveBeenCalledWith('p1', 'user', 'Gunakan PostgreSQL', {})
    expect((wrapper.find('#arch-chat-input').element as HTMLTextAreaElement).value).toBe('')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('input kosong tidak dapat dikirim', async () => {
    const wrapper = mountPanel([])
    await flushPromises()

    await wrapper.find('#arch-chat-input').setValue('   ')
    expect(wrapper.find('[data-action="send"]').attributes('disabled')).toBeDefined()
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(mockedAppend).not.toHaveBeenCalled()
  })

  it('error kirim ditampilkan dan draf tidak hilang', async () => {
    mockedAppend.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-DB-500', message: 'pesan gagal disimpan' }),
    )
    const wrapper = mountPanel([])
    await flushPromises()

    await wrapper.find('#arch-chat-input').setValue('Pesan penting')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('pesan gagal disimpan')
    expect((wrapper.find('#arch-chat-input').element as HTMLTextAreaElement).value).toBe('Pesan penting')
    expect(wrapper.emitted('changed')).toBeUndefined()
  })

  it('menampilkan catatan AI dan selector provider/model/agent nonaktif dengan alasan', async () => {
    const wrapper = mountPanel([])
    await flushPromises()

    expect(wrapper.text()).toContain(id.architecture.aiNote)
    const selects = wrapper.findAll('select')
    expect(selects).toHaveLength(3)
    for (const sel of selects) {
      expect(sel.attributes('disabled')).toBeDefined()
      expect(sel.attributes('title')).toBe(id.architecture.selectorDisabledReason)
    }
    expect(wrapper.text()).toContain(id.architecture.notConfigured)
  })

  it('loading dan error memuat menampilkan state yang benar dengan Coba lagi', async () => {
    const loading = mountPanel([], { loading: true })
    await flushPromises()
    expect(loading.text()).toContain(id.architecture.loading)

    const failed = mountPanel([], { error: 'database sibuk' })
    await flushPromises()
    expect(failed.text()).toContain(id.architecture.loadError)
    expect(failed.text()).toContain('database sibuk')
    const retry = failed.findAll('button').find((b) => b.text() === id.common.retry)!
    await retry.trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
