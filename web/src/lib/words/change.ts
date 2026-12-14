import { gapWords } from './dashboard'
import { count } from './values'

/** The label of the row that says what the newest pull request run changed. */
export const changeLabel = 'Change'

/** What a run made of findings: `no new finding`, `1 new`, `2 new`. */
export function newFindings(made: number): string {
  return made === 0 ? 'no new finding' : `${count(made)} new`
}

/** The open findings a run did not see where it reviewed their file whole: `1 not seen (its file reviewed whole)`, `3 not seen (their files reviewed whole)`, and nothing at none. */
export function notSeenFindings(notSeen: number): string {
  if (notSeen === 0) {
    return ''
  }
  return `${count(notSeen)} not seen (${notSeen === 1 ? 'its file' : 'their files'} reviewed whole)`
}

/** The change row's line: `pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap`, the part that is none left out. */
export function changeLine(pullRequest: number, made: number, notSeen: number, gaps: number): string {
  const parts = [newFindings(made), notSeenFindings(notSeen), gapWords(gaps)].filter(part => part !== '')
  return `pull request ${pullRequest}: ${parts.join(', ')}`
}
