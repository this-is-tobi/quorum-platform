import type { Judged, JudgedCounts } from '~/lib/seats'
import { judged } from '~/lib/seats'
import { judgementNames } from './graphs'
import { count } from './values'

export const suppressedWord = 'suppressed'

export const unreviewedWord = 'unreviewed'

/** The name of a half circle with nobody in it. */
export const emptySeatsLabel = 'No finding yet: every seat is empty'

/** A count with its judgement: `7 true`, `1,240 not exploitable`. */
export function countWords(judgement: Judged, n: number): string {
  return `${count(n)} ${judgementNames[judgement]}`
}

/** Each judgement with its count, in the order of the seats, a judgement of nothing left out: `12 undecided, 7 true`. */
export function countsWords(counts: JudgedCounts): string {
  return judged.filter(judgement => counts[judgement] > 0).map(judgement => countWords(judgement, counts[judgement])).join(', ')
}

/** A count of the findings that are suppressed: `4 suppressed`. */
export function suppressedCount(n: number): string {
  return `${count(n)} ${suppressedWord}`
}

/** A count of the findings the panel could not review: `2 unreviewed`. */
export function unreviewedCount(n: number): string {
  return `${count(n)} ${unreviewedWord}`
}

/** The half circle's name: how many findings are open, how they are judged, and how many of them are suppressed and unreviewed. */
export function halfCircleLabel(open: number, counts: JudgedCounts, suppressed: number, unreviewed: number): string {
  const head = `${count(open)} open ${open === 1 ? 'finding' : 'findings'}`
  const parts = [countsWords(counts), suppressed > 0 ? suppressedCount(suppressed) : '', unreviewed > 0 ? unreviewedCount(unreviewed) : ''].filter(part => part !== '')
  return parts.length === 0 ? head : `${head}: ${parts.join(', ')}`
}
