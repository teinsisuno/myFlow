import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  ArchitectureModuleCreate,
  ArchitectureModuleDelete,
  ArchitectureModuleUpdate,
} from '../../../wailsjs/go/main/App'
import type { architecture } from '../../../wailsjs/go/models'
import ModulesPanel from './ModulesPanel.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  ArchitectureModuleCreate: vi.fn(),
  ArchitectureModuleUpdate: vi.fn(),
  ArchitectureModuleDelete: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedCreate = vi.mocked(ArchitectureModuleCreate)
const mockedUpdate = vi.mocked(ArchitectureModuleUpdate)
const mockedDelete = vi.mocked(ArchitectureModuleDelete)

function mod(modId: string, over: Partial<Record<string, unknown>> = {}): architecture.Module {
  return {
    id: modId,
    projectId: 'p1',
    name: `Module ${modId}`,
    description: '',
    responsibility: '',
    dependsOn: [],
    createdAt: '',
    updatedAt: '',
    ...over,
  } as unknown as architecture.Module
}

function mountPanel(items: architecture.Module[], extra: Record<string, unknown> = {}) {
  return mount(ModulesPanel, {
    props: { projectId: 'p1', items, loading: false, error: null, ...extra },
  })
}

describe('ModulesPanel', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedCreate.mockReset().mockResolvedValue(mod('baru'))
    mockedUpdate.mockReset().mockResolvedValue(mod('m1'))
    mockedDelete.mockReset().mockResolvedValue(undefined)
  })

  it('menampilkan daftar modul beserta tanggung jawab dan dependensi', async () => {
    const wrapper = mountPanel([
      mod('m1', { name: 'Auth', responsibility: 'Verifikasi pengguna', dependsOn: ['Core', 'Config'] }),
      mod('m2', { name: 'Core', description: 'Modul inti' }),
    ])
    await flushPromises()

    const row1 = wrapper.find('[data-module-id="m1"]')
    expect(row1.text()).toContain('Auth')
    expect(row1.text()).toContain('Verifikasi pengguna')
    expect(row1.text()).toContain('Bergantung pada: Core, Config')

    const row2 = wrapper.find('[data-module-id="m2"]')
    expect(row2.text()).toContain('Core')
    expect(row2.text()).toContain('Modul inti')
  })

  it('form tambah memvalidasi nama lalu memanggil ArchitectureModuleCreate', async () => {
    const wrapper = mountPanel([])
    await flushPromises()
    await wrapper.find('[data-action="add"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.architecture.modules.createTitle)

    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.text()).toContain(id.architecture.modules.nameRequired)
    expect(mockedCreate).not.toHaveBeenCalled()

    await dialog.find('#module-name').setValue('  Auth  ')
    await dialog.find('#module-description').setValue('Autentikasi')
    await dialog.find('#module-responsibility').setValue('Verifikasi pengguna')
    await dialog.find('#module-depends-on').setValue('Core, Config , ')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      name: 'Auth',
      description: 'Autentikasi',
      responsibility: 'Verifikasi pengguna',
      dependsOn: ['Core', 'Config'],
    })
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('form ubah terisi data modul lalu memanggil ArchitectureModuleUpdate', async () => {
    const wrapper = mountPanel([mod('m1', { name: 'Auth', responsibility: 'Verifikasi', dependsOn: ['Core'] })])
    await flushPromises()
    await wrapper.find('[data-module-id="m1"] [data-action="edit"]').trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.attributes('aria-label')).toBe(id.architecture.modules.editTitle)
    expect((dialog.find('#module-name').element as HTMLInputElement).value).toBe('Auth')
    expect((dialog.find('#module-depends-on').element as HTMLInputElement).value).toBe('Core')

    await dialog.find('#module-name').setValue('Auth Service')
    await dialog.find('form').trigger('submit')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 'm1', {
      name: 'Auth Service',
      description: '',
      responsibility: 'Verifikasi',
      dependsOn: ['Core'],
    })
    expect(mockedCreate).not.toHaveBeenCalled()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('hapus memerlukan konfirmasi sebelum memanggil ArchitectureModuleDelete', async () => {
    const wrapper = mountPanel([mod('m1')])
    await flushPromises()
    const row = wrapper.find('[data-module-id="m1"]')

    await row.find('[data-action="delete"]').trigger('click')
    expect(row.text()).toContain(id.architecture.modules.deleteConfirm)
    expect(mockedDelete).not.toHaveBeenCalled()

    await row.find('[data-action="confirm-delete"]').trigger('click')
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('p1', 'm1')
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })

  it('error aksi, empty state, dan error muat ditampilkan jujur', async () => {
    mockedCreate.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-DB-409', message: 'Nama modul sudah digunakan di proyek ini.' }),
    )
    const wrapper = mountPanel([])
    await flushPromises()
    expect(wrapper.text()).toContain(id.architecture.modules.empty)

    await wrapper.find('[data-action="add"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"]')
    await dialog.find('#module-name').setValue('Auth')
    await dialog.find('form').trigger('submit')
    await flushPromises()
    expect(dialog.text()).toContain('Nama modul sudah digunakan di proyek ini.')

    const failed = mountPanel([], { error: 'gagal memuat' })
    await flushPromises()
    expect(failed.text()).toContain('gagal memuat')
    const retry = failed.findAll('button').find((b) => b.text() === id.common.retry)!
    await retry.trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })
})
