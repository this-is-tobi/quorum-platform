import { describe, expect, it } from 'vitest'
import { commitWords, durationWords, plural, sizeWords, timeWords } from './values'

describe('durationWords', () => {
  it.each([
    [0, '0.0s'],
    [1500, '1.5s'],
    [9999, '9.9s'],
    [10_000, '10s'],
    [42_000, '42s'],
    [59_999, '59s'],
    [60_000, '1m00s'],
    [468_000, '7m48s'],
    [3_599_000, '59m59s'],
    [3_600_000, '1h00m00s'],
    [86_400_000, '24h00m00s'],
  ])('writes %d ms as %s', (ms, words) => {
    expect(durationWords(ms)).toBe(words)
  })
})

describe('sizeWords', () => {
  it.each([
    [0, '0 bytes'],
    [1, '1 byte'],
    [1023, '1023 bytes'],
    [1024, '1.0 KiB'],
    [1536, '1.5 KiB'],
    [1_048_575, '1023.9 KiB'],
    [1_048_576, '1.0 MiB'],
    [5_452_595, '5.1 MiB'],
  ])('writes %d bytes as %s', (bytes, words) => {
    expect(sizeWords(bytes)).toBe(words)
  })
})

describe('timeWords', () => {
  const now = new Date('2026-12-05T12:00:00Z')
  const before = (ms: number) => new Date(now.getTime() - ms)
  const minute = 60_000
  const hour = 60 * minute
  const day = 24 * hour

  it.each([
    [0, 'just now'],
    [59_000, 'just now'],
    [-5 * minute, 'just now'],
    [minute, '1m ago'],
    [59 * minute, '59m ago'],
    [hour, '1h ago'],
    [23 * hour, '23h ago'],
    [day, '1 day ago'],
    [3 * day, '3 days ago'],
    [29 * day, '29 days ago'],
    [30 * day, '2026-11-05'],
    [200 * day, '2026-05-19'],
  ])('writes %d ms before now as %s', (ms, words) => {
    expect(timeWords(before(ms), now)).toBe(words)
  })
})

describe('plural', () => {
  it.each([
    [0, 'finding', '0 findings'],
    [1, 'finding', '1 finding'],
    [2, 'finding', '2 findings'],
    [1, 'run', '1 run'],
    [12, 'run', '12 runs'],
  ])('writes %d %s as %s', (count, noun, words) => {
    expect(plural(count, noun)).toBe(words)
  })
})

describe('commitWords', () => {
  it.each([
    ['1f3a9c2aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', '1f3a9c2'],
    ['1f3a9c2', '1f3a9c2'],
    ['abc', 'abc'],
  ])('writes the commit %s as %s', (commit, words) => {
    expect(commitWords(commit)).toBe(words)
  })
})
