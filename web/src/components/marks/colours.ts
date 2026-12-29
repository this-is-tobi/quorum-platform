import type { Judged } from '~/lib/seats'

/** The colour of each judgement's shape, in a mark and in a seat: a class, so a theme reaches both from one place. */
export const judgementColours: Record<Judged, string> = {
  undecided: 'text-(--qp-undecided)',
  true: 'text-(--qp-true)',
  'not-exploitable': 'text-(--qp-not-exploitable)',
  false: 'text-(--qp-false)',
}
