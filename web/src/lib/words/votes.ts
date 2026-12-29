import type { components } from '~/types/api'
import { failureWords } from './quorum'

type Votes = components['schemas']['Votes']

// Figures past nine, as the app writes a count it does not spell.
const everyVote = ['no vote', 'the one vote keeps it', 'both keep it', 'all three keep it', 'all four keep it', 'all five keep it', 'all six keep it', 'all seven keep it', 'all eight keep it', 'all nine keep it']

/** How many votes kept the finding, which the marks draw: their name, and what is said when no lens is named. */
export function keptWords({ kept, total }: Pick<Votes, 'kept' | 'total'>): string {
  return `${kept} of ${total} keep${kept === 1 ? 's' : ''} it`
}

function named(lenses: string[], one: string, several: string): string {
  switch (lenses.length) {
    case 1:
      return `${lenses[0]} ${one}`
    case 2:
      return `${lenses[0]} and ${lenses[1]} ${several}`
    default:
      return `${lenses.length} ${several}`
  }
}

/**
 * How the panel voted on a finding, as the queue says it beside the marks (Decision 34): `all three keep it`, else the
 * lenses that rejected a kept finding (`defenses dissents`, `impact and defenses dissent`, `3 dissent`), then the votes
 * that gave no answer with the status the provider answered or quorum's word for the failure (`impact failed (503)`). A
 * finding the panel did not keep names no dissent, so the count says how many keep it. The lenses are a result's text:
 * whoever draws the words draws them through `ShownText`.
 */
export function votesWords(votes: Votes): string {
  const { kept, total, dissent, failed } = votes
  if (kept === total) {
    return everyVote[total] ?? `all ${total} keep it`
  }
  const parts: string[] = []
  if (dissent.length === 0 && total - kept - failed.length > 0) {
    parts.push(keptWords(votes))
  }
  if (dissent.length > 0) {
    parts.push(named(dissent, 'dissents', 'dissent'))
  }
  if (failed.length > 0) {
    // The provider's status when it gave one, else quorum's word for how the vote failed, each once.
    const causes = new Set(failed.map(vote => vote.status === undefined ? failureWords({ kind: vote.kind }) : String(vote.status)))
    parts.push(`${named(failed.map(vote => vote.lens), 'failed', 'failed')} (${[...causes].join(', ')})`)
  }
  return parts.join(', ')
}
