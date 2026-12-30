import type { AuditEntry } from './words/audit'
import { isTime, localDate } from './words/values'

/** The line between one ring and the next: whole between neighbours, dashed where entries are left out, broken where the chain is. */
type Join = 'solid' | 'dashed' | 'broken'

/** An entry on the line: whether the chain breaks at it, and the line over its ring and under it, none where the line stops. */
interface TrailLine { entry: AuditEntry, broken: boolean, above?: Join, below?: Join }

/** A day of the log, `YYYY-MM-DD`, and the line that goes past its heading from the day listed before it. */
export interface TrailDay { day: string, over?: Join, lines: TrailLine[] }

// The day an entry says it was written, none when its time is none.
const written = (entry?: AuditEntry) => entry !== undefined && isTime(entry.at) ? localDate(new Date(entry.at)) : undefined

/**
 * The entries read so far as the days the log lists them under, the newest first, in the reader's zone. An entry's moment is
 * taken before its place in the chain is, so two acts of one midnight may be numbered in one order and dated in the other: a
 * day never follows one before it, nor comes after today, so that no day is headed twice, whatever more is read.
 *
 * The entry where the chain breaks may be the one whose time was altered, so it moves no day: it stands under the day the list
 * has reached. At the top of the list none is reached yet, and it takes the later of its own day and the next entry's, so
 * that a time altered into the past moves nothing there either.
 *
 * The line joins neighbours only. A filter leaves entries out: the line is dashed where it did, and starts and stops at the
 * ends of the list. Without a filter nothing was left out, so a gap is a break, as is the line over the newest entry when the
 * chain breaks past it, and the line under the oldest when everything is read and it is not entry 1. While older entries are
 * unread the line goes on to them.
 */
export function trailDays(entries: readonly AuditEntry[], { filtered, brokenAt, allRead }: { filtered: boolean, brokenAt?: number, allRead: boolean }, now: Date): TrailDay[] {
  const days: TrailDay[] = []
  let day = localDate(now)
  const between = (newer: AuditEntry, older: AuditEntry): Join => newer.seq - older.seq === 1 ? 'solid' : filtered ? 'dashed' : 'broken'
  const past: Join | undefined = filtered ? undefined : 'solid'
  const end: Join | undefined = past !== undefined && allRead ? 'broken' : past
  entries.forEach((entry, at) => {
    const broken = entry.seq === brokenAt
    const newer = entries[at - 1]
    const older = entries[at + 1]
    let own = written(entry)
    if (broken) {
      // Days are `YYYY-MM-DD`, so the later of two is the greater text.
      own = newer === undefined ? [own, written(older)].filter(one => one !== undefined).sort().at(-1) : undefined
    }
    day = own !== undefined && own < day ? own : day
    const over = newer === undefined ? undefined : between(newer, entry)
    const above = over ?? (past !== undefined && brokenAt !== undefined && brokenAt > entry.seq ? 'broken' : past)
    const below = older === undefined ? (entry.seq > 1 ? end : undefined) : between(entry, older)
    // On the entry itself a line is broken only where there is one: nothing is drawn past an end.
    const drawn = (join?: Join): Join | undefined => broken && join !== undefined ? 'broken' : join
    const line: TrailLine = { entry, broken, above: drawn(above), below: drawn(below) }
    const last = days.at(-1)
    if (last?.day === day) {
      last.lines.push(line)
    } else {
      days.push({ day, over, lines: [line] })
    }
  })
  return days
}
