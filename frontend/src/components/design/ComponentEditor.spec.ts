import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import {
  DesignComponentVersionsList,
  DesignComponentVersionsRestore,
  DesignComponentsCloneBuiltin,
  DesignComponentsCreate,
  DesignComponentsDelete,
  DesignComponentsUpdate,
} from '../../../wailsjs/go/main/App'
import type { design } from '../../../wailsjs/go/models'
import ComponentEditor from './ComponentEditor.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  DesignComponentVersionsList: vi.fn(),
  DesignComponentVersionsRestore: vi.fn(),
  DesignComponentsCloneBuiltin: vi.fn(),
  DesignComponentsCreate: vi.fn(),
  DesignComponentsDelete: vi.fn(),
  DesignComponentsUpdate: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedCreate = vi.mocked(DesignComponentsCreate)
const mockedUpdate = vi.mocked(DesignComponentsUpdate)
const mockedDelete = vi.mocked(DesignComponentsDelete)
const mockedClone = vi.mocked(DesignComponentsCloneBuiltin)
const mockedVersions = vi.mocked(DesignComponentVersionsList)
const mockedRestore = vi.mocked(DesignComponentVersionsRestore)

function comp(over: Partial<Record<string, unknown>> = {}): design.Component {
  return {
    id: 'c1',
    projectId: 'p1',
    componentKey: 'ds-button-primary-001',
    name: 'Button Primary',
    category: 'button',
    description: 'Tombol utama',
    htmlTemplate: '<button class="my-btn">Simpan</button>',
    css: '.my-btn{color:#fff}',
    tailwindClasses: 'px-4',
    spec: { dimensions: '36px', states: ['default', 'hover'], events: ['click'], accessibility: 'Label' },
    version: 2,
    createdAt: '2026-12-24T10:00:00Z',
    updatedAt: '2026-12-24T10:00:00Z',
    ...over,
  } as unknown as design.Component
}

function version(v: number, over: Partial<Record<string, unknown>> = {}): design.ComponentVersion {
  return {
    id: `v${v}`,
    componentId: 'c1',
    version: v,
    note: `catatan v${v}`,
    author: 'user',
    createdAt: '2026-12-24T10:00:00Z',
    snapshot: {
      componentKey: 'ds-button-primary-001',
      name: 'Button Primary',
      category: 'button',
      description: '',
      htmlTemplate: `<button>v${v}</button>`,
      css: '',
      tailwindClasses: '',
      spec: { dimensions: '', states: [], events: [], accessibility: '' },
    },
    ...over,
  } as unknown as design.ComponentVersion
}

function builtin(): design.Builtin {
  return {
    key: 'ds-button-primary-builtin',
    category: 'button',
    variant: 'primary',
    name: 'Button Primary',
    description: 'Tombol aksi utama dengan latar warna primary.',
    tailwindClasses: 'bg-blue-500 px-4',
    tokens: ['color-primary', 'radius-md'],
    spec: { dimensions: '36px', states: ['default'], events: ['click'], accessibility: 'Label' },
  } as unknown as design.Builtin
}

function mountEditor(over: Record<string, unknown> = {}) {
  return mount(ComponentEditor, {
    props: {
      projectId: 'p1',
      component: null,
      builtin: null,
      creating: false,
      versionsOpen: true,
      ...over,
    },
  })
}

describe('ComponentEditor', () => {
  beforeEach(() => {
    setI18nLocale('id')
    mockedVersions.mockReset().mockResolvedValue([version(2), version(1)])
    mockedCreate.mockReset().mockResolvedValue(comp({ id: 'c-baru', componentKey: 'ds-card-x-001', version: 1 }))
    mockedUpdate.mockReset().mockResolvedValue(comp({ version: 3, name: 'Button Primary v3' }))
    mockedDelete.mockReset().mockResolvedValue(undefined)
    mockedClone.mockReset().mockResolvedValue(comp({ id: 'c-baru', componentKey: 'ds-button-primary-001' }))
    mockedRestore.mockReset().mockResolvedValue(comp({ version: 4 }))
  })

  it('mode edit mengisi field dari komponen dan menampilkan riwayat versi', async () => {
    const wrapper = mountEditor({ component: comp() })
    await flushPromises()

    expect((wrapper.find('#component-name').element as HTMLInputElement).value).toBe('Button Primary')
    expect((wrapper.find('#component-category').element as HTMLSelectElement).value).toBe('button')
    expect((wrapper.find('#component-description').element as HTMLTextAreaElement).value).toBe('Tombol utama')
    expect((wrapper.find('#component-html').element as HTMLTextAreaElement).value).toBe(
      '<button class="my-btn">Simpan</button>',
    )
    expect((wrapper.find('#component-css').element as HTMLTextAreaElement).value).toBe('.my-btn{color:#fff}')
    expect((wrapper.find('#component-tailwind').element as HTMLInputElement).value).toBe('px-4')
    expect((wrapper.find('#component-dimensions').element as HTMLInputElement).value).toBe('36px')
    expect((wrapper.find('#component-states').element as HTMLInputElement).value).toBe('default, hover')
    expect((wrapper.find('#component-events').element as HTMLInputElement).value).toBe('click')
    expect((wrapper.find('#component-accessibility').element as HTMLInputElement).value).toBe('Label')
    expect(wrapper.find('[data-component-key]').text()).toBe('ds-button-primary-001')

    expect(mockedVersions).toHaveBeenCalledWith('p1', 'c1')
    expect(wrapper.find('[data-version="2"]').text()).toContain('Versi 2')
    expect(wrapper.find('[data-version="2"]').text()).toContain('catatan v2')
    expect(wrapper.find('[data-version="1"]').exists()).toBe(true)
  })

  it('Simpan pada mode edit memanggil DesignComponentsUpdate dengan spec terurai', async () => {
    const wrapper = mountEditor({ component: comp() })
    await flushPromises()

    await wrapper.find('#component-name').setValue('Button Primary v3')
    await wrapper.find('#component-states').setValue('default, focus , ')
    await wrapper.find('#component-note').setValue('Ubah state')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedUpdate).toHaveBeenCalledWith('p1', 'c1', {
      name: 'Button Primary v3',
      category: 'button',
      description: 'Tombol utama',
      htmlTemplate: '<button class="my-btn">Simpan</button>',
      css: '.my-btn{color:#fff}',
      tailwindClasses: 'px-4',
      spec: { dimensions: '36px', states: ['default', 'focus'], events: ['click'], accessibility: 'Label' },
      note: 'Ubah state',
    })
    expect(mockedCreate).not.toHaveBeenCalled()
    expect(wrapper.emitted('saved')).toHaveLength(1)
    expect((wrapper.emitted('saved')![0][0] as design.Component).version).toBe(3)
  })

  it('memvalidasi nama dan template HTML wajib sebelum memanggil binding', async () => {
    const wrapper = mountEditor({ component: comp() })
    await flushPromises()

    await wrapper.find('#component-name').setValue('   ')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain(id.design.editor.nameRequired)
    expect(mockedUpdate).not.toHaveBeenCalled()

    await wrapper.find('#component-name').setValue('Valid')
    await wrapper.find('#component-html').setValue('   ')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain(id.design.editor.htmlRequired)
    expect(mockedUpdate).not.toHaveBeenCalled()
  })

  it('mode tambah memanggil DesignComponentsCreate tanpa component key', async () => {
    const wrapper = mountEditor({ creating: true })
    await flushPromises()

    expect(wrapper.text()).toContain(id.design.editor.createTitle)
    expect(wrapper.text()).toContain(id.design.editor.keyAuto)
    expect(mockedVersions).not.toHaveBeenCalled()

    await wrapper.find('#component-name').setValue('Kartu Info')
    await wrapper.find('#component-category').setValue('card')
    await wrapper.find('#component-html').setValue('<div class="card">Isi</div>')
    await wrapper.find('#component-note').setValue('Versi awal')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(mockedCreate).toHaveBeenCalledWith('p1', {
      name: 'Kartu Info',
      category: 'card',
      description: '',
      htmlTemplate: '<div class="card">Isi</div>',
      css: '',
      tailwindClasses: '',
      spec: { dimensions: '', states: [], events: [], accessibility: '' },
      note: 'Versi awal',
    })
    expect(wrapper.emitted('saved')).toHaveLength(1)
  })

  it('mode builtin menampilkan detail read-only dan tombol Salin ke Proyek', async () => {
    const wrapper = mountEditor({ builtin: builtin() })
    await flushPromises()

    expect(wrapper.find('#component-name').exists()).toBe(false)
    expect(wrapper.text()).toContain(id.design.editor.builtinTitle)
    expect(wrapper.text()).toContain('ds-button-primary-builtin')
    expect(wrapper.text()).toContain('Tombol aksi utama dengan latar warna primary.')
    expect(wrapper.text()).toContain(id.design.editor.builtinHint)
    expect(wrapper.text()).toContain('color-primary')

    await wrapper.find('[data-action="clone-builtin"]').trigger('click')
    await flushPromises()
    expect(mockedClone).toHaveBeenCalledWith('p1', 'ds-button-primary-builtin')
    expect(wrapper.emitted('cloned')).toHaveLength(1)
    expect((wrapper.emitted('cloned')![0][0] as design.Component).id).toBe('c-baru')
  })

  it('riwayat versi: lihat snapshot dan pulihkan dengan dialog konfirmasi', async () => {
    const wrapper = mountEditor({ component: comp() })
    await flushPromises()

    await wrapper.find('[data-version="1"] [data-action="view-version"]').trigger('click')
    const snapshot = wrapper.find('[data-version="1"] [data-version-snapshot]')
    expect(snapshot.exists()).toBe(true)
    expect(snapshot.text()).toContain('Snapshot versi 1')
    expect(snapshot.text()).toContain('<button>v1</button>')
    expect(wrapper.find('[data-version="2"] [data-version-snapshot]').exists()).toBe(false)

    await wrapper.find('[data-version="1"] [data-action="restore-version"]').trigger('click')
    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.attributes('aria-label')).toBe(id.design.versions.restoreTitle)
    expect(dialog.text()).toContain('versi 1')
    expect(mockedRestore).not.toHaveBeenCalled()

    await dialog.find('[data-action="confirm-restore"]').trigger('click')
    await flushPromises()
    expect(mockedRestore).toHaveBeenCalledWith('p1', 'c1', 1)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('saved')).toHaveLength(1)
  })

  it('error pulihkan versi ditampilkan di dialog', async () => {
    mockedRestore.mockRejectedValueOnce(
      JSON.stringify({ code: 'MF-DB-500', message: 'snapshot versi komponen tidak valid' }),
    )
    const wrapper = mountEditor({ component: comp() })
    await flushPromises()
    await wrapper.find('[data-version="1"] [data-action="restore-version"]').trigger('click')
    await wrapper.find('[data-action="confirm-restore"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').text()).toContain('snapshot versi komponen tidak valid')
  })

  it('perubahan form tidak hilang saat objek komponen diganti dengan id dan versi yang sama', async () => {
    const wrapper = mountEditor({ component: comp() })
    await flushPromises()
    await wrapper.find('#component-name').setValue('Draf Belum Disimpan')
    // Reload karena aksi lain (mis. simpan token) menghasilkan objek komponen baru
    // dengan id & versi yang sama; draf editor tidak boleh di-reset.
    await wrapper.setProps({ component: comp() })
    await flushPromises()
    expect((wrapper.find('#component-name').element as HTMLInputElement).value).toBe('Draf Belum Disimpan')
  })

  it('hapus komponen memerlukan konfirmasi; mode kosong menampilkan petunjuk', async () => {
    const wrapper = mountEditor({ component: comp() })
    await flushPromises()
    await wrapper.find('[data-action="delete-component"]').trigger('click')
    expect(wrapper.text()).toContain(id.design.editor.deleteConfirm)
    await wrapper.find('[data-action="confirm-delete-component"]').trigger('click')
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('p1', 'c1')
    expect(wrapper.emitted('deleted')).toHaveLength(1)

    const empty = mountEditor()
    await flushPromises()
    expect(empty.text()).toContain(id.design.editor.empty)
  })
})
