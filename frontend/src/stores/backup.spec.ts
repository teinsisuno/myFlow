import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import {
  BackupCreate,
  BackupDelete,
  BackupPickFile,
  BackupRestore,
  BackupSettingsGet,
  BackupSettingsSet,
  BackupsList,
  BackupValidate,
} from '../../wailsjs/go/main/App'
import { useBackupStore } from './backup'

vi.mock('../../wailsjs/go/main/App', () => ({
  BackupsList: vi.fn(),
  BackupCreate: vi.fn(),
  BackupDelete: vi.fn(),
  BackupPickFile: vi.fn(),
  BackupValidate: vi.fn(),
  BackupRestore: vi.fn(),
  BackupSettingsGet: vi.fn(),
  BackupSettingsSet: vi.fn(),
}))

const settings = {
  autoEnabled: true,
  intervalHours: 24,
  retention: 7,
  folder: 'C:\\data\\backups',
  lastAutoAt: '',
}

const manualItem = {
  file: 'myflow-20261225-100000.db',
  kind: 'manual',
  createdAt: '2026-12-25T10:00:00Z',
  appVersion: '0.1.0-dev',
  schemaVersion: 14,
  sha256: 'abc',
  sizeBytes: 1024,
  projectCount: 2,
}

describe('useBackupStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(BackupsList).mockReset().mockResolvedValue([manualItem as never])
    vi.mocked(BackupSettingsGet).mockReset().mockResolvedValue(settings as never)
    vi.mocked(BackupCreate).mockReset().mockResolvedValue({
      ...manualItem,
      file: 'myflow-20261225-110000.db',
    } as never)
    vi.mocked(BackupDelete).mockReset().mockResolvedValue(undefined as never)
    vi.mocked(BackupPickFile).mockReset().mockResolvedValue('')
    vi.mocked(BackupValidate).mockReset().mockResolvedValue({
      path: 'C:\\data\\backups\\x.db', file: 'x.db', kind: 'manual', createdAt: '', appVersion: '',
      schemaVersion: 14, latestSchemaVersion: 14, projectCount: 2, sizeBytes: 10, sha256: 'x',
      manifestMatched: true, integrityOk: true,
    } as never)
    vi.mocked(BackupRestore).mockReset().mockResolvedValue({
      restoredFrom: 'x.db', preRestoreBackup: { file: 'pre.db' }, validation: {}, projectCount: 2,
      schemaVersion: 14, providersKeyInvalid: [], reloginRequired: true,
    } as never)
    vi.mocked(BackupSettingsSet).mockReset().mockResolvedValue({
      ...settings, autoEnabled: false, intervalHours: 12, retention: 5,
    } as never)
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  it('load memuat daftar backup dan pengaturan', async () => {
    const store = useBackupStore()
    await store.load()
    expect(store.loaded).toBe(true)
    expect(store.backups).toHaveLength(1)
    expect(store.settings?.folder).toBe('C:\\data\\backups')
    expect(BackupsList).toHaveBeenCalledTimes(1)
    expect(BackupSettingsGet).toHaveBeenCalledTimes(1)
  })

  it('create menambahkan backup dan menangani error', async () => {
    const store = useBackupStore()
    vi.mocked(BackupsList).mockResolvedValue([{ ...manualItem, file: 'myflow-20261225-110000.db' } as never, manualItem as never])
    const item = await store.create()
    expect(item?.file).toBe('myflow-20261225-110000.db')
    expect(store.backups).toHaveLength(2)
    expect(store.actionError).toBeNull()

    vi.mocked(BackupCreate).mockRejectedValue(
      JSON.stringify({ code: 'MF-FS-500', message: 'disk penuh' }),
    )
    const failed = await store.create()
    expect(failed).toBeNull()
    expect(store.actionError).toBe('disk penuh')
  })

  it('remove meneruskan flag konfirmasi ke binding', async () => {
    const store = useBackupStore()
    await store.load()
    vi.mocked(BackupsList).mockResolvedValue([])
    expect(await store.remove(manualItem.file, true)).toBe(true)
    expect(BackupDelete).toHaveBeenCalledWith(manualItem.file, true)
    expect(store.backups).toHaveLength(0)
  })

  it('pickAndValidate membatalkan bila dialog ditutup dan menangani error validasi', async () => {
    const store = useBackupStore()
    expect(await store.pickAndValidate()).toBeNull()
    expect(BackupValidate).not.toHaveBeenCalled()

    vi.mocked(BackupPickFile).mockResolvedValue('C:\\luar\\rusak.db')
    vi.mocked(BackupValidate).mockRejectedValue(
      JSON.stringify({ code: 'MF-BKP-INVALID', message: 'integrity_check gagal' }),
    )
    expect(await store.pickAndValidate()).toBe('C:\\luar\\rusak.db')
    expect(store.validation).toBeNull()
    expect(store.validateError).toBe('integrity_check gagal')
  })

  it('restore menyimpan hasil atau error', async () => {
    const store = useBackupStore()
    expect(await store.restore('x.db', '2')).toBe(true)
    expect(store.restoreResult?.projectCount).toBe(2)
    expect(BackupRestore).toHaveBeenCalledWith('x.db', '2')

    vi.mocked(BackupRestore).mockRejectedValue(
      JSON.stringify({ code: 'MF-BKP-CONFIRM', message: 'konfirmasi salah' }),
    )
    expect(await store.restore('x.db', '9')).toBe(false)
    expect(store.restoreError).toBe('konfirmasi salah')
  })

  it('saveSettings mengirim input dan memperbarui settings', async () => {
    const store = useBackupStore()
    await store.load()
    const ok = await store.saveSettings({ autoEnabled: false, intervalHours: 12, retention: 5 })
    expect(ok).toBe(true)
    expect(BackupSettingsSet).toHaveBeenCalledWith({
      autoEnabled: false,
      intervalHours: 12,
      retention: 5,
    })
    expect(store.settings?.intervalHours).toBe(12)
    expect(store.settingsSaved).toBe(true)
  })

  it('reset membersihkan state', async () => {
    const store = useBackupStore()
    await store.load()
    store.reset()
    expect(store.backups).toHaveLength(0)
    expect(store.settings).toBeNull()
    expect(store.loaded).toBe(false)
  })
})
