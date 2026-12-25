import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import {
  AuthStatus,
  BackupCreate,
  BackupDelete,
  BackupPickFile,
  BackupRestore,
  BackupSettingsGet,
  BackupSettingsSet,
  BackupsList,
  BackupValidate,
} from '../../../wailsjs/go/main/App'
import BackupSettingsPanel from './BackupSettingsPanel.vue'
import { setI18nLocale } from '../../i18n'
import { t as id } from '../../i18n/id'

vi.mock('../../../wailsjs/go/main/App', () => ({
  BackupsList: vi.fn(),
  BackupCreate: vi.fn(),
  BackupDelete: vi.fn(),
  BackupPickFile: vi.fn(),
  BackupValidate: vi.fn(),
  BackupRestore: vi.fn(),
  BackupSettingsGet: vi.fn(),
  BackupSettingsSet: vi.fn(),
  AuthStatus: vi.fn(),
}))

enableAutoUnmount(afterEach)

const FOLDER = 'C:\\data\\backups'

const manualItem = {
  file: 'myflow-20261225-100000.db',
  kind: 'manual',
  createdAt: '2026-12-25T10:00:00Z',
  appVersion: '0.1.0-dev',
  schemaVersion: 14,
  sha256: 'a'.repeat(64),
  sizeBytes: 2048,
  projectCount: 0,
}
const autoItem = {
  ...manualItem,
  file: 'myflow-20261224-100000.db',
  kind: 'auto',
  createdAt: '2026-12-24T10:00:00Z',
  projectCount: 1,
}
const preItem = {
  ...manualItem,
  file: 'myflow-20261223-100000.db',
  kind: 'pre_restore',
  createdAt: '2026-12-23T10:00:00Z',
}

const settings = {
  autoEnabled: true,
  intervalHours: 24,
  retention: 7,
  folder: FOLDER,
  lastAutoAt: '2026-12-24T10:00:00Z',
}

const validation = {
  path: `${FOLDER}/myflow-20261225-100000.db`,
  file: manualItem.file,
  kind: 'manual',
  appVersion: '0.1.0-dev',
  schemaVersion: 14,
  latestSchemaVersion: 14,
  projectCount: 2,
  sizeBytes: 2048,
  sha256: 'b'.repeat(64),
  createdAt: '2026-12-25T10:00:00Z',
  manifestMatched: true,
  integrityOk: true,
}

const restoreResult = {
  restoredFrom: manualItem.file,
  preRestoreBackup: { file: 'myflow-20261225-110000.db', kind: 'pre_restore' },
  validation,
  projectCount: 2,
  schemaVersion: 14,
  providersKeyInvalid: ['OpenAI Saya'],
  reloginRequired: true,
}

async function mountPanel() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/settings', name: 'settings', component: { template: '<div />' } },
      { path: '/login', name: 'login', component: { template: '<div />' } },
    ],
  })
  await router.push('/settings')
  const wrapper = mount(BackupSettingsPanel, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { wrapper, router }
}

describe('BackupSettingsPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    vi.mocked(BackupsList).mockReset().mockResolvedValue([manualItem, autoItem, preItem] as never)
    vi.mocked(BackupSettingsGet).mockReset().mockResolvedValue(settings as never)
    vi.mocked(BackupCreate).mockReset().mockResolvedValue({
      ...manualItem,
      file: 'myflow-20261225-120000.db',
      createdAt: '2026-12-25T12:00:00Z',
    } as never)
    vi.mocked(BackupDelete).mockReset().mockResolvedValue(undefined as never)
    vi.mocked(BackupPickFile).mockReset().mockResolvedValue('')
    vi.mocked(BackupValidate).mockReset().mockResolvedValue(validation as never)
    vi.mocked(BackupRestore).mockReset().mockResolvedValue(restoreResult as never)
    vi.mocked(BackupSettingsSet).mockReset().mockResolvedValue({
      ...settings,
      autoEnabled: false,
      intervalHours: 12,
      retention: 5,
    } as never)
    vi.mocked(AuthStatus).mockReset().mockResolvedValue({
      needsSetup: false,
      authenticated: false,
      username: '',
    } as never)
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  it('menampilkan folder, pengaturan auto backup, dan daftar backup dengan label jenis', async () => {
    const { wrapper } = await mountPanel()
    expect(wrapper.find('[data-backup-folder]').text()).toBe(FOLDER)
    expect(wrapper.text()).toContain(id.settings.backup.kindManual)
    expect(wrapper.text()).toContain(id.settings.backup.kindAuto)
    expect(wrapper.text()).toContain(id.settings.backup.kindPreRestore)
    expect(wrapper.findAll('[data-backup-item]')).toHaveLength(3)
    expect(wrapper.find('[data-backup-file="myflow-20261225-100000.db"]').exists()).toBe(true)
    expect((wrapper.find('[data-backup-interval]').element as HTMLInputElement).value).toBe('24')
    expect((wrapper.find('[data-backup-retention]').element as HTMLInputElement).value).toBe('7')
    expect((wrapper.find('[data-backup-auto-toggle]').element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.text()).toContain('Backup otomatis terakhir')
  })

  it('menampilkan empty state bila belum ada backup', async () => {
    vi.mocked(BackupsList).mockResolvedValue([])
    const { wrapper } = await mountPanel()
    expect(wrapper.find('[data-backup-empty]').exists()).toBe(true)
    expect(wrapper.text()).toContain(id.settings.backup.emptyTitle)
  })

  it('Backup Sekarang memanggil BackupCreate dan menampilkan file baru', async () => {
    const { wrapper } = await mountPanel()
    vi.mocked(BackupsList).mockResolvedValue([
      { ...manualItem, file: 'myflow-20261225-120000.db' } as never,
      manualItem as never,
    ])
    await wrapper.find('[data-action="backup-create"]').trigger('click')
    await flushPromises()
    expect(BackupCreate).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-backup-created]').text()).toContain('myflow-20261225-120000.db')
    expect(wrapper.findAll('[data-backup-item]')).toHaveLength(2)
  })

  it('menyimpan pengaturan auto backup dengan input terparse', async () => {
    const { wrapper } = await mountPanel()
    await wrapper.find('[data-backup-auto-toggle]').setValue(false)
    await wrapper.find('[data-backup-interval]').setValue('12')
    await wrapper.find('[data-backup-retention]').setValue('5')
    await wrapper.find('[data-action="backup-settings-save"]').trigger('click')
    await flushPromises()
    expect(BackupSettingsSet).toHaveBeenCalledWith({
      autoEnabled: false,
      intervalHours: 12,
      retention: 5,
    })
    expect(wrapper.find('[data-backup-settings-saved]').exists()).toBe(true)
  })

  it('hapus backup wajib konfirmasi dialog', async () => {
    const { wrapper } = await mountPanel()
    await wrapper
      .find('[data-backup-file="myflow-20261225-100000.db"] [data-action="backup-item-delete"]')
      .trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain(id.settings.backup.deleteTitle)
    expect(dialog.text()).toContain(manualItem.file)
    expect(BackupDelete).not.toHaveBeenCalled()

    vi.mocked(BackupsList).mockResolvedValue([autoItem, preItem] as never)
    await dialog.find('[data-action="confirm-dialog-submit"]').trigger('click')
    await flushPromises()
    expect(BackupDelete).toHaveBeenCalledWith(manualItem.file, true)
    expect(wrapper.findAll('[data-backup-item]')).toHaveLength(2)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('restore: validasi read-only, konfirmasi ketik jumlah proyek, progress, hasil, login ulang', async () => {
    const { wrapper, router } = await mountPanel()
    await wrapper
      .find('[data-backup-file="myflow-20261225-100000.db"] [data-action="backup-item-restore"]')
      .trigger('click')
    await flushPromises()
    expect(BackupValidate).toHaveBeenCalledWith(`${FOLDER}/${manualItem.file}`)
    const card = wrapper.get('[data-restore-validation]')
    expect(card.text()).toContain(id.settings.backup.validBadge)
    expect(card.get('[data-restore-project-count]').text()).toBe('2')
    expect(card.text()).toContain('b'.repeat(64))
    expect(BackupRestore).not.toHaveBeenCalled()

    await card.find('[data-action="backup-restore-open"]').trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain(id.settings.backup.restoreWarning)
    const submit = dialog.get('[data-action="restore-confirm-submit"]')
    expect(submit.attributes('disabled')).toBeDefined()

    await dialog.find('[data-restore-confirm-input]').setValue('9')
    expect(dialog.find('[data-restore-confirm-mismatch]').exists()).toBe(true)
    expect(submit.attributes('disabled')).toBeDefined()

    await dialog.find('[data-restore-confirm-input]').setValue('2')
    expect(dialog.find('[data-restore-confirm-mismatch]').exists()).toBe(false)
    expect(submit.attributes('disabled')).toBeUndefined()

    await submit.trigger('click')
    await flushPromises()
    expect(BackupRestore).toHaveBeenCalledWith(validation.path, '2')

    const resultDialog = wrapper.get('[role="dialog"]')
    expect(resultDialog.text()).toContain(id.settings.backup.restoreSuccessTitle)
    expect(resultDialog.text()).toContain(manualItem.file)
    expect(resultDialog.find('[data-restore-pre-backup]').text()).toContain('myflow-20261225-110000.db')
    expect(resultDialog.find('[data-restore-invalid-keys]').text()).toContain('OpenAI Saya')

    await resultDialog.find('[data-action="restore-relogin"]').trigger('click')
    await flushPromises()
    expect(AuthStatus).toHaveBeenCalled()
    expect(router.currentRoute.value.name).toBe('login')
  })

  it('menampilkan error validasi untuk file rusak', async () => {
    const { wrapper } = await mountPanel()
    vi.mocked(BackupPickFile).mockResolvedValue('C:\\luar\\rusak.db')
    vi.mocked(BackupValidate).mockRejectedValue(
      JSON.stringify({ code: 'MF-BKP-INVALID', message: 'integrity_check gagal: file backup rusak.' }),
    )
    await wrapper.find('[data-action="backup-pick-file"]').trigger('click')
    await flushPromises()
    expect(BackupValidate).toHaveBeenCalledWith('C:\\luar\\rusak.db')
    expect(wrapper.get('[data-backup-validate-error]').text()).toContain('integrity_check gagal')
    expect(wrapper.find('[data-restore-validation]').exists()).toBe(false)
  })

  it('menampilkan error restore di dialog konfirmasi', async () => {
    const { wrapper } = await mountPanel()
    await wrapper
      .find('[data-backup-file="myflow-20261225-100000.db"] [data-action="backup-item-restore"]')
      .trigger('click')
    await flushPromises()
    vi.mocked(BackupRestore).mockRejectedValue(
      JSON.stringify({ code: 'MF-BKP-RESTORE', message: 'gagal memulihkan' }),
    )
    await wrapper.find('[data-action="backup-restore-open"]').trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    await dialog.find('[data-restore-confirm-input]').setValue('2')
    await dialog.find('[data-action="restore-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-restore-error]').text()).toContain('gagal memulihkan')
    expect(wrapper.find('[data-restore-validation]').exists()).toBe(true)
  })
})
