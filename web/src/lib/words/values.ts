const second = 1000
const minute = 60 * second
const hour = 60 * minute
const day = 24 * hour

const pad = (n: number) => String(n).padStart(2, '0')

/** What a screen reader hears as the term of a line of facts that has no name. */
export const namelessLine = 'a line with no name'

/**
 * A duration as the graphs and the lines write it: `0.4s` under ten seconds, `12s` under a minute,
 * `7m48s` under an hour, `1h05m` under a day, then `2d4h`. A fraction is cut, never rounded up, so
 * `9.99s` is never `10.0s`.
 */
export function duration(ms: number): string {
  if (ms < 10 * second) {
    return `${(Math.floor(ms / 100) / 10).toFixed(1)}s`
  }
  const seconds = Math.floor(ms / second)
  if (ms < minute) {
    return `${seconds}s`
  }
  if (ms < hour) {
    return `${Math.floor(seconds / 60)}m${pad(seconds % 60)}s`
  }
  if (ms < day) {
    return `${Math.floor(seconds / 3600)}h${pad(Math.floor(seconds / 60) % 60)}m`
  }
  return `${Math.floor(ms / day)}d${Math.floor((ms % day) / hour)}h`
}

const unitMs = { m: minute, h: hour, d: day } as const

/** A tick of a duration axis, in its unit: `30m`, `6h`, `2d`; the origin is a bare `0`. */
export function durationTick(ms: number, unit: keyof typeof unitMs): string {
  return ms === 0 ? '0' : `${ms / unitMs[unit]}${unit}`
}

const fullCount = new Intl.NumberFormat('en')

/** A count as a person reads it in full, in groups of three digits: `1,204`. */
export function count(n: number): string {
  return fullCount.format(n)
}

const inLetters = ['one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten', 'eleven', 'twelve']

/** A count as a sentence says it: up to twelve in letters, else in figures. */
export function countInWords(n: number): string {
  return inLetters[n - 1] ?? count(n)
}

/** Words that start a sentence: the first letter as a capital. */
export function startingCapital(words: string): string {
  return `${words.charAt(0).toUpperCase()}${words.slice(1)}`
}

/** A count on an axis, in the fewest characters: `950`, `1k`, `61k`, `412k`, `1.2M`. */
export function compactCount(n: number): string {
  if (n < 1000) {
    return String(n)
  }
  const suffixes = ['k', 'M', 'B']
  let scaled = n / 1000
  let unit = 0
  // 999,500 rounds up to 1000k, which is 1M: the next unit says it.
  while (unit < suffixes.length - 1 && scaled >= 999.5) {
    scaled /= 1000
    unit++
  }
  return `${scaled < 10 ? Math.round(scaled * 10) / 10 : Math.round(scaled)}${suffixes[unit]}`
}

/** Several things as a sentence lists them: `a`, `a and b`, `a, b and c`. */
export function listed(items: readonly string[]): string {
  return items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} and ${items.at(-1)}`
}

/** A count with its noun, which is plural but at 1: `1 finding`, `2 findings`. */
export function plural(n: number, noun: string): string {
  return `${n} ${noun}${n === 1 ? '' : 's'}`
}

/** `plural` for a count that can run to thousands, which is grouped as `count` writes it: `1,204 findings`. */
export function counted(n: number, noun: string): string {
  return `${count(n)} ${noun}${n === 1 ? '' : 's'}`
}

const tenth = (n: number) => (Math.floor(n * 10) / 10).toFixed(1)

/** A size in bytes, then in KiB or MiB with one decimal, cut and never rounded up. */
export function sizeWords(bytes: number): string {
  if (bytes < 1024) {
    return plural(bytes, 'byte')
  }
  if (bytes < 1024 * 1024) {
    return `${tenth(bytes / 1024)} KiB`
  }
  return `${tenth(bytes / (1024 * 1024))} MiB`
}

/** The date in the browser's zone, `YYYY-MM-DD`. */
export function localDate(at: Date): string {
  return `${at.getFullYear()}-${pad(at.getMonth() + 1)}-${pad(at.getDate())}`
}

/** The time of day in the browser's zone on a 24-hour clock, to the second: `14:02:11`. */
export function localTime(at: Date): string {
  return `${pad(at.getHours())}:${pad(at.getMinutes())}:${pad(at.getSeconds())}`
}

/** Whether a time is one: a moment that was not read, as an empty `asOf` of a card that has no figures yet, is none. */
export function isTime(at: string | Date): boolean {
  return !Number.isNaN(new Date(at).getTime())
}

/**
 * When a thing happened, as a person says it, in the browser's zone: `just now`, `<n>m ago`,
 * `<n>h ago`, `yesterday`, `<n> days ago` up to 30 days, then the date, `YYYY-MM-DD`. A time that is none draws
 * nothing, as every format here.
 */
export function relativeTime(at: string | Date, now: Date): string {
  if (!isTime(at)) {
    return ''
  }
  const when = new Date(at)
  const elapsed = now.getTime() - when.getTime()
  if (elapsed < minute) {
    return 'just now'
  }
  if (elapsed < hour) {
    return `${Math.floor(elapsed / minute)}m ago`
  }
  if (elapsed < day) {
    return `${Math.floor(elapsed / hour)}h ago`
  }
  if (elapsed < 2 * day) {
    return 'yesterday'
  }
  if (!saidAsDate(when, now)) {
    return `${Math.floor(elapsed / day)} days ago`
  }
  return localDate(when)
}

/**
 * How long ago in whole words, in hours at most: `just now`, `1 minute ago`, `3 hours ago`. It is for a moment of the reader's
 * own day, which stays one of that day past 24 hours on a day of 25. A time that is none draws nothing.
 */
export function relativeTimeInHours(at: string | Date, now: Date): string {
  if (!isTime(at)) {
    return ''
  }
  const elapsed = now.getTime() - new Date(at).getTime()
  if (elapsed < minute) {
    return 'just now'
  }
  return elapsed < hour ? `${plural(Math.floor(elapsed / minute), 'minute')} ago` : `${plural(Math.floor(elapsed / hour), 'hour')} ago`
}

/**
 * How long ago in whole words, as a line read as a sentence says a moment of any age: as `relativeTimeInHours` under a day,
 * then as `relativeTime` does, `yesterday`, `3 days ago`, then the date.
 */
export function relativeTimeInFull(at: string | Date, now: Date): string {
  return isTime(at) && now.getTime() - new Date(at).getTime() >= day ? relativeTime(at, now) : relativeTimeInHours(at, now)
}

/** The time of day in the browser's zone on a 24-hour clock, to the minute: `09:02`; nothing for a time that is none. */
export function clockTime(at: string | Date): string {
  if (!isTime(at)) {
    return ''
  }
  const when = new Date(at)
  return `${pad(when.getHours())}:${pad(when.getMinutes())}`
}

/** Whether `relativeTime` says a moment as its date, past 30 days, which a sentence puts `on` before. */
export function saidAsDate(at: string | Date, now: Date): boolean {
  return isTime(at) && now.getTime() - new Date(at).getTime() >= 31 * day
}

/** The moment a card's figures were read, as `as of 14:02` on the browser's 24-hour clock; nothing for a time that is none. */
export function asOf(at: string | Date): string {
  return isTime(at) ? `as of ${clockTime(at)}` : ''
}

/** A moment in full, in the browser's zone, with the zone's short name: `2026-11-02 14:02 CET`; nothing for a time that is none. */
export function localDateTime(at: string | Date): string {
  if (!isTime(at)) {
    return ''
  }
  const when = new Date(at)
  const zone = new Intl.DateTimeFormat('en', { timeZoneName: 'short' }).formatToParts(when).find(part => part.type === 'timeZoneName')?.value ?? ''
  return `${localDate(when)} ${clockTime(when)} ${zone}`.trim()
}

/** A cost in dollars with the cents at least, and a tiny cost as far as it goes: `1.50`, `0.0042`. */
export function dollars(cost: number): string {
  const [whole = '0', cents = ''] = cost.toFixed(4).split('.')
  return `${whole}.${cents.replace(/0+$/, '').padEnd(2, '0')}`
}

/** A cost as a person reads it, the dollar sign before the figure `dollars` writes: `$1.50`, `$0.0042`. */
export function usd(cost: number): string {
  return `$${dollars(cost)}`
}

/** A run's or a finding's number as a person says it: `#16`. */
export function numbered(n: number): string {
  return `#${n}`
}

/** A commit as the app shows it: its first 7 characters. */
export function commitWords(commit: string): string {
  return commit.slice(0, 7)
}

/** Whether a value is a JSON object: what a result's meta holds is read through this, never assumed. */
export const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value)
