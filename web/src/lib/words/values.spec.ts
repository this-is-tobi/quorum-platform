import { describe, expect, it } from 'vitest'
import { asOf, clockTime, commitWords, compactCount, count, counted, countInWords, dollars, duration, durationTick, listed, localDateTime, localTime, namelessLine, numbered, plural, relativeTime, relativeTimeInFull, relativeTimeInHours, sizeWords, startingCapital, usd } from './values'

describe('namelessLine', () => {
  it('is the term of a line of facts that has no name', () => {
    expect(namelessLine).toBe('a line with no name')
  })
})

describe('duration', () => {
  it.each([
    [0, '0.0s'],
    [400, '0.4s'],
    [1500, '1.5s'],
    [9999, '9.9s'],
    [10_000, '10s'],
    [12_000, '12s'],
    [42_000, '42s'],
    [59_999, '59s'],
    [60_000, '1m00s'],
    [65_000, '1m05s'],
    [468_000, '7m48s'],
    [3_599_000, '59m59s'],
    [3_600_000, '1h00m'],
    [3_900_000, '1h05m'],
    [86_399_000, '23h59m'],
    [86_400_000, '1d0h'],
    [2 * 86_400_000 + 4 * 3_600_000, '2d4h'],
  ])('writes %d ms as %s', (ms, words) => {
    expect(duration(ms)).toBe(words)
  })
})

describe('durationTick', () => {
  it.each([
    [0, 'm', '0'],
    [30 * 60_000, 'm', '30m'],
    [6 * 3_600_000, 'h', '6h'],
    [2 * 86_400_000, 'd', '2d'],
  ] as const)('writes %d ms in %s as %s', (ms, unit, words) => {
    expect(durationTick(ms, unit)).toBe(words)
  })
})

describe('count', () => {
  it.each([
    [0, '0'],
    [999, '999'],
    [1204, '1,204'],
    [1_234_567, '1,234,567'],
  ])('writes %d as %s', (n, words) => {
    expect(count(n)).toBe(words)
  })
})

describe('compactCount', () => {
  it.each([
    [0, '0'],
    [950, '950'],
    [999, '999'],
    [1000, '1k'],
    [1500, '1.5k'],
    [9960, '10k'],
    [61_000, '61k'],
    [412_000, '412k'],
    [999_500, '1M'],
    [1_200_000, '1.2M'],
    [1_260_000, '1.3M'],
    [12_000_000, '12M'],
    [3_000_000_000, '3B'],
  ])('writes %d as %s', (n, words) => {
    expect(compactCount(n)).toBe(words)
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

describe('relativeTime', () => {
  const now = new Date(2026, 11, 5, 12, 0)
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
    [day, 'yesterday'],
    [47 * hour, 'yesterday'],
    [2 * day, '2 days ago'],
    [3 * day, '3 days ago'],
    [30 * day, '30 days ago'],
    [31 * day, '2026-11-04'],
    [200 * day, '2026-05-19'],
  ])('writes %d ms before now as %s', (ms, words) => {
    expect(relativeTime(before(ms), now)).toBe(words)
  })

  it('reads a timestamp the API wrote as well as a date', () => {
    expect(relativeTime(before(5 * minute).toISOString(), now)).toBe('5m ago')
  })

  it('writes the date in the browser\'s zone, not in UTC', () => {
    const lateEvening = new Date(2026, 10, 2, 23, 30)

    expect(relativeTime(lateEvening, new Date(2026, 11, 20, 12, 0))).toBe('2026-11-02')
  })

  it('draws nothing for a time that is none, never NaN', () => {
    expect(relativeTime('', now)).toBe('')
    expect(relativeTime('not a time', now)).toBe('')
  })
})

describe('relativeTimeInFull', () => {
  const now = new Date(2026, 11, 5, 12, 0)
  const before = (ms: number) => new Date(now.getTime() - ms)
  const minute = 60_000
  const hour = 60 * minute

  it.each([
    [0, 'just now'],
    [59_000, 'just now'],
    [-5 * minute, 'just now'],
    [minute, '1 minute ago'],
    [8 * minute, '8 minutes ago'],
    [59 * minute, '59 minutes ago'],
    [hour, '1 hour ago'],
    [3 * hour, '3 hours ago'],
    [24 * hour - 1, '23 hours ago'],
    [24 * hour, 'yesterday'],
    [47 * hour, 'yesterday'],
    [72 * hour, '3 days ago'],
    [30 * 24 * hour, '30 days ago'],
    [40 * 24 * hour, '2026-10-26'],
  ])('writes %d ms before now as %s', (ms, words) => {
    expect(relativeTimeInFull(before(ms), now)).toBe(words)
  })

  it('counts in hours past 24 for a moment of the reader\'s own day, which may last 25', () => {
    expect([relativeTimeInHours(before(8 * minute), now), relativeTimeInHours(before(24 * hour + 40 * minute), now)]).toEqual(['8 minutes ago', '24 hours ago'])
    expect(relativeTimeInHours('', now)).toBe('')
  })

  it('draws nothing for a time that is none', () => {
    expect(relativeTimeInFull('', now)).toBe('')
  })
})

describe('clockTime', () => {
  it('writes the browser\'s time on a 24-hour clock, to the minute', () => {
    expect(clockTime(new Date(2026, 11, 5, 9, 2, 30))).toBe('09:02')
    expect(clockTime(new Date(2026, 11, 5, 23, 59).toISOString())).toBe('23:59')
  })

  it('draws nothing for a time that is none', () => {
    expect(clockTime('not a time')).toBe('')
  })
})

describe('asOf', () => {
  it('writes the browser\'s time on a 24-hour clock', () => {
    expect(asOf(new Date(2026, 11, 5, 14, 2))).toBe('as of 14:02')
    expect(asOf(new Date(2026, 11, 5, 0, 5).toISOString())).toBe('as of 00:05')
  })

  it('draws nothing for a time that is none, never NaN', () => {
    expect(asOf('')).toBe('')
    expect(asOf('not a time')).toBe('')
    expect(asOf(new Date(Number.NaN))).toBe('')
  })
})

describe('localDateTime', () => {
  it('writes the date, the time and the zone\'s short name', () => {
    expect(localDateTime(new Date(2026, 10, 2, 14, 2))).toMatch(/^2026-11-02 14:02 \S+/)
  })

  it('draws nothing for a time that is none', () => {
    expect(localDateTime('')).toBe('')
  })
})

describe('localTime', () => {
  it('writes the browser\'s time on a 24-hour clock, to the second', () => {
    expect(localTime(new Date(2026, 11, 6, 14, 2, 11))).toBe('14:02:11')
    expect(localTime(new Date(2026, 11, 6, 0, 5, 9))).toBe('00:05:09')
  })
})

describe('dollars', () => {
  it.each([
    [1.5, '1.50'],
    [0.25, '0.25'],
    [0.0042, '0.0042'],
    [12, '12.00'],
  ])('writes a cost of %d as %s', (cost, words) => {
    expect(dollars(cost)).toBe(words)
  })
})

describe('usd', () => {
  it.each([
    [1.5, '$1.50'],
    [0.0042, '$0.0042'],
    [12, '$12.00'],
  ])('writes a cost of %d as %s', (cost, words) => {
    expect(usd(cost)).toBe(words)
  })
})

describe('numbered', () => {
  it('writes a run\'s or a finding\'s number with its hash', () => {
    expect(numbered(16)).toBe('#16')
    expect(numbered(1204)).toBe('#1204')
  })
})

describe('counted', () => {
  it.each([
    [0, '0 findings'],
    [1, '1 finding'],
    [2, '2 findings'],
    [1204, '1,204 findings'],
  ])('groups %i in threes beside its noun', (n, words) => {
    expect(counted(n, 'finding')).toBe(words)
  })
})

describe('listed', () => {
  it('joins several things as a sentence lists them, and says nothing of none', () => {
    expect([listed([]), listed(['a']), listed(['a', 'b']), listed(['a', 'b', 'c'])]).toEqual(['', 'a', 'a and b', 'a, b and c'])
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

describe('startingCapital', () => {
  it('writes the first letter as a capital, and leaves a figure and nothing as they are', () => {
    expect(['two runs', '13 runs', ''].map(startingCapital)).toEqual(['Two runs', '13 runs', ''])
  })
})

describe('countInWords', () => {
  it('writes a count up to twelve in letters and a larger one, or none, in figures', () => {
    expect([1, 2, 12, 13, 1204, 0].map(countInWords)).toEqual(['one', 'two', 'twelve', '13', '1,204', '0'])
  })
})
