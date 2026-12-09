import type { components } from '~/types/api'
import { gapWords } from './quorum'
import { plural } from './values'

type HistoryItem = components['schemas']['HistoryItem']

const reasonOf = (item: HistoryItem) => item.reason === undefined ? '' : gapWords(item.reason)
const inBrackets = (words: string) => words === '' ? '' : ` (${words})`

function silence(item: HistoryItem): string {
  const { file } = item
  switch (item.why) {
    case 'withheld':
      return 'the public view withheld discarded findings'
    case 'unasked':
      return 'the profile asked its finder nothing'
    case 'profile-gap':
      return `the run had a gap${inBrackets(reasonOf(item))}`
    case 'no-report':
      return `no ${item.reason ?? 'scanner'} report was read`
    case 'excluded':
      return `${file} excluded`
    case 'partial':
      return `${file} reviewed in part`
    case 'absent':
      return `${file} not in this run`
    case 'unreviewed':
      return `${file} left unreviewed${inBrackets(reasonOf(item))}`
    case 'gap':
      return `${file} had a gap${inBrackets(reasonOf(item))}`
    default:
      return ''
  }
}

/**
 * What one run says of a finding, as the history line words it (Decision 34, PF14): `#<n> found`,
 * `#<n> found, discarded`, `#<n> not seen (<file> reviewed whole)`, or `#<n> not seen, <why>, so
 * no evidence` for a run whose silence says nothing. The words hold a file's path and a scanner's
 * name, which a result wrote: whoever draws the line draws it through `ShownText`.
 */
export function historyWords(item: HistoryItem): string {
  const run = `#${item.run}`
  if (item.state === 'found') {
    return item.list === undefined || item.list === 'kept' ? `${run} found` : `${run} found, ${item.list}`
  }
  if (item.state === 'not-seen') {
    return `${run} not seen (${item.file} reviewed whole)`
  }
  const why = silence(item)
  return why === '' ? `${run} not seen, so no evidence` : `${run} not seen, ${why}, so no evidence`
}

/** The card's title: how many runs the history covers. */
export function historyHeading(runs: number): string {
  return `History · ${plural(runs, 'run')}`
}

/** The button that shows the runs past the first ten. */
export function showAllRuns(runs: number): string {
  return `Show all ${runs} runs`
}

/** How many runs of a finding's history show before the rest waits behind `Show all`. */
export const historyShown = 10
