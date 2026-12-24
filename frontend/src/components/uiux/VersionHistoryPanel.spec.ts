import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { UiPageVersionsRestore } from '../../../wailsjs/go/main/App'
import type { uiux } from '../../../wailsjs/go/models'
import VersionHistoryPanel from './VersionHistoryPanel.vue'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  UiPageVersionsRestore: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedRestore = vi.mocked(UiPageVersionsRestore)

function versionRow(version: number): uiux.Version {
  return {
    id: `v${version}`,
    projectId: 'p1',
    pageId: 'pg1',
    version,
    html: '<main></main>',
    nodes: [],
    note: '',
    author: 'user',
    createdAt: '2026-01-01T00:00:00Z',
  } as unknown as uiux.Version
}

const RESULT = {
  page: { id: 'pg1' },
  version: 3,
  html: '<main>ok</main>',
  assignedKeys: [],
} as unknown as uiux.SaveResult

function mountPanel(versions: uiux.Version[] = [versionRow(2), versionRow(1)], pageId = 'pg1') {
  return mount(VersionHistoryPanel, {
    props: { projectId: 'p1', pageId, versions, loading: false, error: null },
    attachTo: document.body,
  })
}

describe('VersionHistoryPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedRestore.mockReset()
  })

  it('dialog tidak bisa ditutup & respons halaman lama diabaikan saat halaman berganti ketika restore berjalan', async () => {
    const wrapper = mountPanel()
    let resolveRestore: (v: uiux.SaveResult) => void = () => {}
    const pending = new Promise<uiux.SaveResult>((resolve) => {
      resolveRestore = resolve
    })
    mockedRestore.mockReturnValueOnce(pending)

    await wrapper.findAll('[data-action="restore-version"]')[1].trigger('click')
    await wrapper.find('[data-action="confirm-restore"]').trigger('click')
    await flushPromises()
    expect(mockedRestore).toHaveBeenCalledWith('p1', 'pg1', 1, '')

    // Escape tidak menutup dialog selama permintaan pemulihan berjalan.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(wrapper.find('[data-action="confirm-restore"]').exists()).toBe(true)

    // Pindah ke halaman lain saat restore halaman lama masih berjalan.
    await wrapper.setProps({ pageId: 'pg2', versions: [] })
    expect(wrapper.find('[data-action="confirm-restore"]').exists()).toBe(false)

    resolveRestore(RESULT)
    await flushPromises()
    const events = wrapper.emitted('restored')!
    expect(events).toHaveLength(1)
    expect(events[0][0]).toBe('pg1')
    expect(events[0][1]).toBe(1)
    expect(events[0][2]).toBe(RESULT)
  })

  it('menampilkan error restore lalu berhasil menutup dialog saat sukses', async () => {
    const wrapper = mountPanel()
    mockedRestore.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-DB-404', message: 'Versi halaman tidak ditemukan.' }),
    )
    await wrapper.findAll('[data-action="restore-version"]')[1].trigger('click')
    await wrapper.find('#restore-note').setValue('Kembali')
    await wrapper.find('[data-action="confirm-restore"]').trigger('click')
    await flushPromises()
    expect(mockedRestore).toHaveBeenCalledWith('p1', 'pg1', 1, 'Kembali')
    expect(wrapper.find('[data-restore-error]').text()).toContain('Versi halaman tidak ditemukan.')
    expect(wrapper.find('[data-action="confirm-restore"]').exists()).toBe(true)

    mockedRestore.mockResolvedValueOnce(RESULT)
    await wrapper.find('[data-action="confirm-restore"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-action="confirm-restore"]').exists()).toBe(false)
    expect(wrapper.emitted('restored')![0][0]).toBe('pg1')
  })
})
