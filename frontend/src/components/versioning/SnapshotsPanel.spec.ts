import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import {
  SnapshotCreate,
  SnapshotDiff,
  SnapshotRestore,
  SnapshotsList,
} from '../../../wailsjs/go/main/App'
import type { versioning } from '../../../wailsjs/go/models'
import SnapshotsPanel from './SnapshotsPanel.vue'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  SnapshotsList: vi.fn(),
  SnapshotCreate: vi.fn(),
  SnapshotDiff: vi.fn(),
  SnapshotRestore: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedList = vi.mocked(SnapshotsList)
const mockedCreate = vi.mocked(SnapshotCreate)
const mockedDiff = vi.mocked(SnapshotDiff)
const mockedRestore = vi.mocked(SnapshotRestore)

function snap(over: Partial<Record<string, unknown>> = {}): versioning.Snapshot {
  return {
    id: 's1',
    projectId: 'p1',
    note: 'awal',
    author: 'user',
    appVersion: '0.1.0-dev',
    hash: 'sha256:' + 'a'.repeat(64),
    createdAt: '2026-12-25T10:00:00Z',
    counts: { requirements: 2, design_tokens: 21, ui_pages: 1 },
    ...over,
  } as unknown as versioning.Snapshot
}

function mountPanel() {
  return mount(SnapshotsPanel, { props: { projectId: 'p1' }, attachTo: document.body })
}

describe('SnapshotsPanel', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setI18nLocale('id')
    mockedList.mockReset().mockResolvedValue([])
    mockedCreate.mockReset().mockResolvedValue(snap())
    mockedDiff.mockReset().mockResolvedValue({
      projectId: 'p1',
      fromSnapshotId: 's1',
      toSnapshotId: 's2',
      fromHash: 'sha256:' + 'a'.repeat(64),
      toHash: 'sha256:' + 'b'.repeat(64),
      changes: [
        { entityType: 'requirements', entityId: 'req-1', changeType: 'changed', summary: 'Berubah: title', fields: ['title'] },
        { entityType: 'requirements', entityId: 'req-2', changeType: 'added', summary: 'Ditambahkan: Req Baru', fields: [] },
      ],
      added: 1,
      removed: 0,
      changed: 1,
      createdAt: '2026-12-25T11:00:00Z',
    } as unknown as versioning.SnapshotDiff)
    mockedRestore.mockReset().mockResolvedValue({
      restoredSnapshotId: 's1',
      preRestoreSnapshot: snap({ id: 's-pre', note: 'Pre-restore', hash: 'sha256:' + 'c'.repeat(64) }),
      counts: { requirements: 2 },
      restoredAt: '2026-12-25T12:00:00Z',
    } as unknown as versioning.RestoreResult)
  })

  afterEach(() => setI18nLocale('id'))

  it('menampilkan empty state dan membuat snapshot dengan catatan', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.find('[data-snapshot-empty]').exists()).toBe(true)
    expect(wrapper.find('[data-snapshot-empty]').text()).toContain(id.versioning.empty)

    await wrapper.find('#snapshot-note').setValue('sebelum refactor')
    await wrapper.find('[data-action="snapshot-create"]').trigger('click')
    await flushPromises()
    expect(mockedCreate).toHaveBeenCalledWith('p1', 'sebelum refactor')
    expect(wrapper.find('[data-snapshot-notice]').text()).toContain('sha256:')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('membandingkan dua snapshot dan menampilkan daftar perubahan', async () => {
    mockedList.mockResolvedValue([
      snap({ id: 's2', note: 'setelah', hash: 'sha256:' + 'b'.repeat(64) }),
      snap({ id: 's1', note: 'awal' }),
    ] as unknown as versioning.Snapshot[])
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.findAll('[data-snapshot-id]')).toHaveLength(2)
    // Default: from = snapshot lebih lama, to = terbaru.
    expect((wrapper.find('#snapshot-diff-from').element as HTMLSelectElement).value).toBe('s1')
    expect((wrapper.find('#snapshot-diff-to').element as HTMLSelectElement).value).toBe('s2')
    await wrapper.find('[data-action="snapshot-diff"]').trigger('click')
    await flushPromises()
    expect(mockedDiff).toHaveBeenCalledWith('p1', 's1', 's2')
    const diff = wrapper.find('[data-snapshot-diff]')
    expect(diff.find('[data-snapshot-diff-summary]').text()).toContain('1')
    expect(diff.find('[data-change-type="changed"]').text()).toContain('Berubah: title')
    expect(diff.find('[data-change-type="added"]').text()).toContain('Req Baru')
  })

  it('restore meminta konfirmasi, memanggil SnapshotRestore, dan menutup dialog ke Activity Panel', async () => {
    mockedList.mockResolvedValue([snap()] as unknown as versioning.Snapshot[])
    let resolveRestore: (v: versioning.RestoreResult) => void = () => {}
    mockedRestore.mockImplementationOnce(
      () =>
        new Promise<versioning.RestoreResult>((resolve) => {
          resolveRestore = resolve
        }),
    )
    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('[data-action="snapshot-restore"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.text()).toContain(id.versioning.restoreTitle)
    expect(dialog.text()).toContain('awal')
    expect(dialog.text()).toContain('pre-restore')
    await dialog.find('[data-action="snapshot-restore-confirm"]').trigger('click')
    await flushPromises()
    expect(mockedRestore).toHaveBeenCalledWith('p1', 's1')
    expect(wrapper.emitted('close')).toHaveLength(1)
    // Menunggu approval di Activity Panel.
    expect(wrapper.find('[data-snapshot-approval-waiting]').text()).toContain(id.versioning.restoreWaiting)

    resolveRestore({
      restoredSnapshotId: 's1',
      preRestoreSnapshot: snap({ id: 's-pre', hash: 'sha256:' + 'c'.repeat(64) }),
      counts: {},
      restoredAt: '2026-12-25T12:00:00Z',
    } as unknown as versioning.RestoreResult)
    await flushPromises()
    expect(wrapper.find('[data-snapshot-restore-done]').exists()).toBe(true)
  })

  it('error restore (ditolak pengguna) ditampilkan sebagai actionError', async () => {
    mockedList.mockResolvedValue([snap()] as unknown as versioning.Snapshot[])
    mockedRestore.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-PERM-DENIED', message: 'Aksi ditolak oleh pengguna.' }),
    )
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.find('[data-action="snapshot-restore"]').trigger('click')
    await wrapper.find('[data-action="snapshot-restore-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-snapshot-action-error]').text()).toContain('ditolak oleh pengguna')
  })
})
