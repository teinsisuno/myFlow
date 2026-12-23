import { describe, expect, it } from 'vitest'
import { formatBytes, truncate } from './format'

describe('formatBytes', () => {
  it('menampilkan byte di bawah 1 KB', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(1023)).toBe('1023 B')
  })

  it('menampilkan KB, MB, GB', () => {
    expect(formatBytes(1024)).toBe('1.0 KB')
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(1024 * 1024)).toBe('1.0 MB')
    expect(formatBytes(3 * 1024 * 1024 * 1024)).toBe('3.0 GB')
  })

  it('aman untuk nilai tidak valid', () => {
    expect(formatBytes(-5)).toBe('0 B')
    expect(formatBytes(Number.NaN)).toBe('0 B')
  })

  it('menghormati fractionDigits', () => {
    expect(formatBytes(1536, 2)).toBe('1.50 KB')
  })
})

describe('truncate', () => {
  it('memotong teks panjang dengan elipsis', () => {
    expect(truncate('abcdefghij', 5)).toBe('abcd…')
    expect(truncate('abc', 5)).toBe('abc')
    expect(truncate('abc', 0)).toBe('')
  })
})
