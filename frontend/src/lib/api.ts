/**
 * Wrapper error binding Wails.
 *
 * Backend mengembalikan error berupa JSON envelope:
 *   {"code":"MF-AUTH-401","message":"...","details":{},"correlation_id":"..."}
 * Wails meneruskannya ke JS sebagai string error. Modul ini mem-parse menjadi ApiError.
 */

export interface ApiErrorShape {
  code?: string
  message?: string
  details?: Record<string, unknown>
  correlation_id?: string
}

export const FALLBACK_ERROR_CODE = 'MF-APP-500'

export class ApiError extends Error {
  readonly code: string
  readonly details?: Record<string, unknown>
  readonly correlationId?: string

  constructor(shape: ApiErrorShape) {
    super(shape.message && shape.message.length > 0 ? shape.message : 'Terjadi kesalahan internal')
    this.name = 'ApiError'
    this.code = shape.code && shape.code.length > 0 ? shape.code : FALLBACK_ERROR_CODE
    this.details = shape.details
    this.correlationId = shape.correlation_id
  }
}

/** Mengubah error apa pun dari binding Wails menjadi ApiError. */
export function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) return err

  let parsed: unknown = err
  if (typeof err === 'string') {
    const trimmed = err.trim()
    if (trimmed.startsWith('{')) {
      try {
        parsed = JSON.parse(trimmed)
      } catch {
        parsed = err
      }
    }
  }

  if (parsed && typeof parsed === 'object') {
    const shape = parsed as ApiErrorShape
    if (typeof shape.code === 'string') {
      return new ApiError(shape)
    }
  }

  const message =
    typeof err === 'string' && err.length > 0
      ? err
      : err instanceof Error && err.message.length > 0
        ? err.message
        : 'Terjadi kesalahan internal'
  return new ApiError({ code: FALLBACK_ERROR_CODE, message })
}

/** Memanggil binding Wails dan menormalkan error menjadi ApiError. */
export async function call<T, A extends unknown[]>(
  fn: (...args: A) => Promise<T>,
  ...args: A
): Promise<T> {
  try {
    return await fn(...args)
  } catch (err) {
    throw toApiError(err)
  }
}
