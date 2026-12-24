import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { IdeaGet, IdeaSave } from '../../../wailsjs/go/main/App'
import type { idea } from '../../../wailsjs/go/models'
import IdeaForm from './IdeaForm.vue'
import { t as id } from '../../i18n/id'
import { setI18nLocale } from '../../i18n'

vi.mock('../../../wailsjs/go/main/App', () => ({
  IdeaGet: vi.fn(),
  IdeaSave: vi.fn(),
}))

enableAutoUnmount(afterEach)

const mockedGet = vi.mocked(IdeaGet)
const mockedSave = vi.mocked(IdeaSave)

function makeIdea(over: Partial<Record<string, string>> = {}): idea.Idea {
  return {
    id: 'i1',
    projectId: 'p1',
    whatToBuild: '',
    problem: '',
    solution: '',
    expectedOutcome: '',
    description: '',
    targetUsers: '',
    businessObjectives: '',
    scope: '',
    outOfScope: '',
    constraints: '',
    assumptions: '',
    risks: '',
    functionalRequirements: '',
    nonFunctionalRequirements: '',
    status: 'draft',
    createdAt: '2026-12-24T00:00:00Z',
    updatedAt: '2026-12-24T00:00:00Z',
    ...over,
  } as unknown as idea.Idea
}

function field(wrapper: ReturnType<typeof mount>, key: string) {
  return wrapper.find(`#idea-field-${key}`)
}

function saveButton(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('button').find((b) => b.text() === id.idea.actions.save)!
}

async function mountForm(ideaData: Partial<Record<string, string>> = {}, projectId = 'p1') {
  mockedGet.mockResolvedValueOnce(makeIdea(ideaData))
  const wrapper = mount(IdeaForm, { props: { projectId } })
  await flushPromises()
  return wrapper
}

describe('IdeaForm', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    setI18nLocale('id')
    mockedGet.mockReset()
    mockedSave.mockReset().mockResolvedValue(makeIdea())
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('memuat idea tersimpan ke empat field utama dan field tambahan tanpa memicu autosave', async () => {
    const wrapper = await mountForm({
      whatToBuild: 'Aplikasi toko',
      problem: 'Sulit menjual',
      solution: 'Katalog daring',
      expectedOutcome: 'Omzet naik',
      description: 'Deskripsi',
      targetUsers: 'UMKM',
    })

    expect(mockedGet).toHaveBeenCalledWith('p1')
    expect((field(wrapper, 'whatToBuild').element as HTMLTextAreaElement).value).toBe('Aplikasi toko')
    expect((field(wrapper, 'problem').element as HTMLTextAreaElement).value).toBe('Sulit menjual')
    expect((field(wrapper, 'solution').element as HTMLTextAreaElement).value).toBe('Katalog daring')
    expect((field(wrapper, 'expectedOutcome').element as HTMLTextAreaElement).value).toBe('Omzet naik')

    // Status lengkap karena keempat field wajib terisi.
    expect(wrapper.find('[data-completeness]').text()).toBe(id.idea.status.complete)
    // Tidak ada peringatan field wajib.
    expect(wrapper.find('[data-warning="required"]').exists()).toBe(false)

    // Field tambahan tersembunyi secara default; dibuka lewat tombol toggle.
    const toggle = wrapper.find('[data-additional-toggle]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('#idea-additional-fields').attributes('style')).toContain('display: none')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('#idea-additional-fields').attributes('style') ?? '').not.toContain('display: none')
    expect((field(wrapper, 'targetUsers').element as HTMLTextAreaElement).value).toBe('UMKM')

    // Pemuatan data awal tidak menjadwalkan autosave.
    await vi.advanceTimersByTimeAsync(2000)
    expect(mockedSave).not.toHaveBeenCalled()
  })

  it('autosave debounce 800ms dengan indikator status menyimpan lalu tersimpan', async () => {
    const wrapper = await mountForm()
    let resolveSave!: (value: idea.Idea) => void
    mockedSave.mockReset().mockImplementation(
      () =>
        new Promise<idea.Idea>((resolve) => {
          resolveSave = resolve
        }),
    )

    await field(wrapper, 'whatToBuild').setValue('Toko online')
    await vi.advanceTimersByTimeAsync(799)
    expect(mockedSave).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(1)
    expect(mockedSave).toHaveBeenCalledTimes(1)
    const [projectId, input] = mockedSave.mock.calls[0]
    expect(projectId).toBe('p1')
    expect((input as unknown as { whatToBuild: string }).whatToBuild).toBe('Toko online')
    expect(wrapper.find('[data-autosave-status]').text()).toContain(id.idea.form.saving)

    resolveSave(makeIdea({ whatToBuild: 'Toko online' }))
    await flushPromises()
    expect(wrapper.find('[data-autosave-status]').text()).toContain(id.idea.form.saved)
  })

  it('ketikan beruntun hanya menyimpan nilai terakhir setelah jeda 800ms', async () => {
    const wrapper = await mountForm()

    await field(wrapper, 'problem').setValue('P')
    await vi.advanceTimersByTimeAsync(500)
    await field(wrapper, 'problem').setValue('Pa')
    await vi.advanceTimersByTimeAsync(500)
    await field(wrapper, 'solution').setValue('Sol')
    await vi.advanceTimersByTimeAsync(799)
    expect(mockedSave).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)

    expect(mockedSave).toHaveBeenCalledTimes(1)
    const input = mockedSave.mock.calls[0][1] as unknown as { problem: string; solution: string }
    expect(input.problem).toBe('Pa')
    expect(input.solution).toBe('Sol')
  })

  it('tombol Simpan menyimpan segera tanpa menunggu debounce', async () => {
    const wrapper = await mountForm()

    await field(wrapper, 'expectedOutcome').setValue('Omzet naik 20%')
    await saveButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockedSave).toHaveBeenCalledTimes(1)
    const input = mockedSave.mock.calls[0][1] as unknown as { expectedOutcome: string }
    expect(input.expectedOutcome).toBe('Omzet naik 20%')
    expect(wrapper.find('[data-autosave-status]').text()).toContain(id.idea.form.saved)

    // Timer debounce sudah dibatalkan; tidak ada simpan ganda.
    await vi.advanceTimersByTimeAsync(2000)
    expect(mockedSave).toHaveBeenCalledTimes(1)
  })

  it('peringatan field wajib kosong tampil tetapi tidak memblokir autosave', async () => {
    const wrapper = await mountForm()

    const warning = wrapper.find('[data-warning="required"]')
    expect(warning.exists()).toBe(true)
    expect(warning.text()).toContain(id.idea.form.missing.whatToBuild)
    expect(warning.text()).toContain(id.idea.form.missing.expectedOutcome)
    expect(wrapper.find('[data-completeness]').text()).toBe(id.idea.status.draft)

    // Isi satu field saja: peringatan tetap ada, autosave tetap berjalan.
    await field(wrapper, 'whatToBuild').setValue('Aplikasi toko')
    await vi.advanceTimersByTimeAsync(800)
    expect(mockedSave).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-warning="required"]').exists()).toBe(true)
    expect(wrapper.find('[data-warning="required"]').text()).not.toContain(id.idea.form.missing.whatToBuild)

    // Lengkapi semua field wajib: peringatan hilang & status lengkap.
    await field(wrapper, 'problem').setValue('Masalah')
    await field(wrapper, 'solution').setValue('Solusi')
    await field(wrapper, 'expectedOutcome').setValue('Hasil')
    expect(wrapper.find('[data-warning="required"]').exists()).toBe(false)
    expect(wrapper.find('[data-completeness]').text()).toBe(id.idea.status.complete)
  })

  it('field tambahan ikut disimpan lewat autosave', async () => {
    const wrapper = await mountForm()
    await wrapper.find('[data-additional-toggle]').trigger('click')

    await field(wrapper, 'targetUsers').setValue('UMKM')
    await field(wrapper, 'risks').setValue('Kompetitor')
    await vi.advanceTimersByTimeAsync(800)

    expect(mockedSave).toHaveBeenCalledTimes(1)
    const input = mockedSave.mock.calls[0][1] as unknown as { targetUsers: string; risks: string }
    expect(input.targetUsers).toBe('UMKM')
    expect(input.risks).toBe('Kompetitor')
  })

  it('menampilkan catatan AI tanpa tombol AI aktif', async () => {
    const wrapper = await mountForm()

    expect(wrapper.text()).toContain(id.idea.aiTitle)
    expect(wrapper.text()).toContain(id.idea.aiNote)
    const labels = wrapper.findAll('button').map((b) => b.text().toLowerCase())
    for (const label of labels) {
      expect(label).not.toContain('analyze')
      expect(label).not.toContain('refine')
      expect(label).not.toContain('generate')
    }
  })

  it('gagal memuat menampilkan pesan error dan Coba lagi memuat ulang', async () => {
    mockedGet
      .mockReset()
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'database sibuk' }))
      .mockResolvedValueOnce(makeIdea({ whatToBuild: 'Pulih' }))
    const wrapper = mount(IdeaForm, { props: { projectId: 'p1' } })
    await flushPromises()

    expect(wrapper.text()).toContain(id.idea.form.loadError)
    expect(wrapper.text()).toContain('database sibuk')

    const retry = wrapper.findAll('button').find((b) => b.text() === id.common.retry)!
    await retry.trigger('click')
    await flushPromises()

    expect((field(wrapper, 'whatToBuild').element as HTMLTextAreaElement).value).toBe('Pulih')
  })

  it('error simpan ditampilkan dan status pulih pada simpan berikutnya', async () => {
    mockedSave
      .mockReset()
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'gagal menulis' }))
      .mockResolvedValueOnce(makeIdea())
    const wrapper = await mountForm()

    await field(wrapper, 'whatToBuild').setValue('A')
    await vi.advanceTimersByTimeAsync(800)
    expect(wrapper.find('[data-autosave-status]').text()).toContain('gagal menulis')

    await saveButton(wrapper).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-autosave-status]').text()).toContain(id.idea.form.saved)
  })
})
