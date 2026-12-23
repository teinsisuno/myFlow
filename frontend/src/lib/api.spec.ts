import { describe, expect, it } from 'vitest'
import { ApiError, FALLBACK_ERROR_CODE, call, toApiError } from './api'

describe('toApiError', () => {
  it('mem-parse JSON envelope dari backend', () => {
    const raw = JSON.stringify({
      code: 'MF-AUTH-401',
      message: 'Username atau password salah',
      details: { field: 'password' },
      correlation_id: 'corr-123',
    })
    const err = toApiError(raw)
    expect(err).toBeInstanceOf(ApiError)
    expect(err.code).toBe('MF-AUTH-401')
    expect(err.message).toBe('Username atau password salah')
    expect(err.details).toEqual({ field: 'password' })
    expect(err.correlationId).toBe('corr-123')
  })

  it('membungkus string biasa sebagai MF-APP-500', () => {
    const err = toApiError('koneksi putus')
    expect(err.code).toBe(FALLBACK_ERROR_CODE)
    expect(err.message).toBe('koneksi putus')
  })

  it('membungkus Error JS dan objek asing', () => {
    expect(toApiError(new Error('x')).code).toBe(FALLBACK_ERROR_CODE)
    expect(toApiError({ foo: 1 }).code).toBe(FALLBACK_ERROR_CODE)
    expect(toApiError(null).message.length).toBeGreaterThan(0)
  })

  it('mengembalikan ApiError yang sama tanpa membungkus ulang', () => {
    const original = new ApiError({ code: 'MF-VAL-400', message: 'invalid' })
    expect(toApiError(original)).toBe(original)
  })
})

describe('call', () => {
  it('mengembalikan hasil saat sukses', async () => {
    const fn = async (n: number) => n * 2
    await expect(call(fn, 21)).resolves.toBe(42)
  })

  it('menormalkan rejection menjadi ApiError', async () => {
    const fn = async () => {
      throw JSON.stringify({ code: 'MF-DB-404', message: 'tidak ditemukan' })
    }
    await expect(call(fn)).rejects.toMatchObject({ code: 'MF-DB-404', message: 'tidak ditemukan' })
  })
})
