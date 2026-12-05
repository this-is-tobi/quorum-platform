const second = 1000
const minute = 60 * second
const hour = 60 * minute
const day = 24 * hour

const pad = (n: number) => String(n).padStart(2, '0')

/**
 * A duration as quorum's reports write it: `1.5s` under ten seconds, `42s` under a
 * minute, then `7m48s`, and `24h00m00s` from an hour. A fraction is cut, never rounded
 * up, so `9.99s` is never `10.0s`.
 */
export function durationWords(ms: number): string {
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
  return `${Math.floor(seconds / 3600)}h${pad(Math.floor(seconds / 60) % 60)}m${pad(seconds % 60)}s`
}

/** A count with its noun, which is plural but at 1: `1 finding`, `2 findings`. */
export function plural(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? '' : 's'}`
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

/**
 * When a thing happened, as a person says it: `just now`, `<n>m ago`, `<n>h ago`,
 * `<n> days ago` under 30 days, then the date in UTC, `YYYY-MM-DD`.
 */
export function timeWords(at: Date, now: Date): string {
  const elapsed = now.getTime() - at.getTime()
  if (elapsed < minute) {
    return 'just now'
  }
  if (elapsed < hour) {
    return `${Math.floor(elapsed / minute)}m ago`
  }
  if (elapsed < day) {
    return `${Math.floor(elapsed / hour)}h ago`
  }
  if (elapsed < 30 * day) {
    return `${plural(Math.floor(elapsed / day), 'day')} ago`
  }
  return at.toISOString().slice(0, 10)
}

/** A commit as the app shows it: its first 7 characters. */
export function commitWords(commit: string): string {
  return commit.slice(0, 7)
}

/** Whether a value is a JSON object: what a result's meta holds is read through this, never assumed. */
export const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value)
