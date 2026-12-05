import type { components } from '~/types/api'
import { failureWords } from './quorum'

type Votes = components['schemas']['Votes']

function dissentWords(lenses: string[]): string {
  switch (lenses.length) {
    case 0:
      return ''
    case 1:
      return `, ${lenses[0]} dissents`
    case 2:
      return `, ${lenses[0]} and ${lenses[1]} dissent`
    default:
      return `, ${lenses.length} dissent`
  }
}

function failedWords(failed: Votes['failed']): string {
  if (failed.length === 0) {
    return ''
  }
  // The provider's status when it gave one, else quorum's word for how the vote failed, each once.
  const causes = new Set(failed.map(vote => vote.status === undefined ? failureWords({ kind: vote.kind }) : String(vote.status)))
  return `, ${failed.length} failed (${[...causes].join(', ')})`
}

/**
 * How the panel voted on a finding, as the queue's `Votes` column says it (Decision 34):
 * `<k> of <t>`, the lenses that rejected a kept finding (`defenses dissents`,
 * `impact and defenses dissent`, `3 dissent`), then the votes that gave no answer with the
 * status the provider answered or quorum's word for the failure. The lenses are a result's
 * text: whoever draws the line draws it through `ShownText`.
 */
export function votesWords(votes: Votes): string {
  return `${votes.kept} of ${votes.total}${dissentWords(votes.dissent)}${failedWords(votes.failed)}`
}
