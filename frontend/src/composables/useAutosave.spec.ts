import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { AUTOSAVE_DELAY_MS, useAutosave } from './useAutosave'

describe('useAutosave', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('menunda save 800ms dan hanya menyimpan nilai terakhir', async () => {
    const save = vi.fn().mockResolvedValue(undefined)
    const autosave = useAutosave<string>({ save })

    autosave.schedule('a')
    expect(autosave.hasPending()).toBe(true)
    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS - 1)
    expect(save).not.toHaveBeenCalled()

    autosave.schedule('ab')
    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS - 1)
    expect(save).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(1)
    expect(save).toHaveBeenCalledTimes(1)
    expect(save).toHaveBeenCalledWith('ab')
    expect(autosave.status.value).toBe('saved')
    expect(autosave.error.value).toBeNull()
    expect(autosave.hasPending()).toBe(false)
  })

  it('flush menyimpan segera lalu timer tidak memicu save ganda', async () => {
    const save = vi.fn().mockResolvedValue(undefined)
    const autosave = useAutosave<string>({ save })

    autosave.schedule('x')
    const pending = autosave.flush()
    expect(autosave.status.value).toBe('saving')
    await pending
    expect(save).toHaveBeenCalledTimes(1)
    expect(save).toHaveBeenCalledWith('x')
    expect(autosave.status.value).toBe('saved')

    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS * 2)
    expect(save).toHaveBeenCalledTimes(1)
  })

  it('flush tanpa perubahan tidak memanggil save', async () => {
    const save = vi.fn().mockResolvedValue(undefined)
    const autosave = useAutosave<string>({ save })
    await autosave.flush()
    expect(save).not.toHaveBeenCalled()
    expect(autosave.status.value).toBe('idle')
  })

  it('mencatat status error dari envelope ApiError dan pulih pada simpan berikutnya', async () => {
    const save = vi
      .fn()
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-500', message: 'gagal menyimpan' }))
      .mockResolvedValueOnce(undefined)
    const autosave = useAutosave<string>({ save })

    autosave.schedule('pertama')
    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS)
    expect(autosave.status.value).toBe('error')
    expect(autosave.error.value).toBe('gagal menyimpan')

    autosave.schedule('kedua')
    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS)
    expect(autosave.status.value).toBe('saved')
    expect(autosave.error.value).toBeNull()
  })

  it('flush otomatis saat scope/component di-unmount', async () => {
    const save = vi.fn().mockResolvedValue(undefined)
    const scope = effectScope()
    const autosave = scope.run(() => useAutosave<string>({ save }))!
    autosave.schedule('belum tersimpan')

    scope.stop()
    await vi.advanceTimersByTimeAsync(0)

    expect(save).toHaveBeenCalledTimes(1)
    expect(save).toHaveBeenCalledWith('belum tersimpan')
  })

  it('cancel membatalkan perubahan tertunda', async () => {
    const save = vi.fn().mockResolvedValue(undefined)
    const autosave = useAutosave<string>({ save })
    autosave.schedule('x')
    autosave.cancel()
    expect(autosave.hasPending()).toBe(false)
    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS * 2)
    expect(save).not.toHaveBeenCalled()
  })

  it('mendukung delay kustom', async () => {
    const save = vi.fn().mockResolvedValue(undefined)
    const autosave = useAutosave<string>({ save, delay: 100 })
    autosave.schedule('cepat')
    await vi.advanceTimersByTimeAsync(100)
    expect(save).toHaveBeenCalledWith('cepat')
  })

  it('error simpan mempertahankan perubahan tertunda agar flush unmount mencoba lagi', async () => {
    const save = vi
      .fn()
      .mockRejectedValueOnce(JSON.stringify({ code: 'MF-DB-503', message: 'database sibuk' }))
      .mockResolvedValueOnce(undefined)
    const scope = effectScope()
    const autosave = scope.run(() => useAutosave<string>({ save }))!

    autosave.schedule('isi penting')
    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS)
    expect(autosave.status.value).toBe('error')
    expect(autosave.hasPending()).toBe(true)

    // Navigasi/pindah tab meng-unmount komponen: perubahan yang gagal disimpan dicoba lagi.
    scope.stop()
    await vi.advanceTimersByTimeAsync(0)

    expect(save).toHaveBeenCalledTimes(2)
    expect(save).toHaveBeenLastCalledWith('isi penting')
    expect(autosave.status.value).toBe('saved')
  })

  it('nilai lebih baru yang dijadwalkan saat save gagal tidak tertimpa nilai lama', async () => {
    let rejectFirst!: (reason: unknown) => void
    const save = vi
      .fn()
      .mockImplementationOnce(
        () =>
          new Promise<void>((_resolve, reject) => {
            rejectFirst = reject
          }),
      )
      .mockResolvedValueOnce(undefined)
    const autosave = useAutosave<string>({ save })

    autosave.schedule('lama')
    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS)
    expect(save).toHaveBeenCalledTimes(1)

    autosave.schedule('baru')
    rejectFirst(JSON.stringify({ code: 'MF-DB-503', message: 'database sibuk' }))
    await vi.advanceTimersByTimeAsync(AUTOSAVE_DELAY_MS)

    expect(save).toHaveBeenCalledTimes(2)
    expect(save).toHaveBeenLastCalledWith('baru')
    expect(autosave.status.value).toBe('saved')
    expect(autosave.hasPending()).toBe(false)
  })
})
