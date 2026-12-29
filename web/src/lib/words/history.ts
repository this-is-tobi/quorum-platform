import type { components } from '~/types/api'
import { gapWords } from './unread'
import { plural } from './values'

type HistoryItem = components['schemas']['HistoryItem']

/** A piece of a history line: the run's number (a link to the run), a path (drawn in mono), or plain words. */
export interface HistoryPart { text: string, kind?: 'run' | 'path' }

const reasonOf = (item: HistoryItem) => item.reason === undefined ? '' : gapWords(item.reason)
const inBrackets = (words: string) => words === '' ? '' : ` (${words})`
const plain = (text: string): HistoryPart => ({ text })
const path = (text: string): HistoryPart => ({ text, kind: 'path' })

function silence(item: HistoryItem): HistoryPart[] {
  const file = path(item.file)
  switch (item.why) {
    case 'withheld':
      return [plain('the public view withheld discarded findings')]
    case 'unasked':
      return [plain('the profile asked its finder nothing')]
    case 'profile-gap':
      return [plain(`the run had a gap${inBrackets(reasonOf(item))}`)]
    case 'no-report':
      return [plain(`no ${item.reason ?? 'scanner'} report was read`)]
    case 'excluded':
      return [file, plain(' excluded')]
    case 'partial':
      return [file, plain(' reviewed in part')]
    case 'absent':
      return [file, plain(' not in this run')]
    case 'unreviewed':
      return [file, plain(` left unreviewed${inBrackets(reasonOf(item))}`)]
    case 'gap':
      return [file, plain(` had a gap${inBrackets(reasonOf(item))}`)]
    default:
      return []
  }
}

/**
 * What one run says of a finding, as the history line words it (Decision 34, PF14), in parts: `#<n>` (kind `run`, which
 * a page links to the run) then `found`, `found, discarded`, `not seen (<file> reviewed whole)`, or `not seen, <why>, so
 * no evidence` for a run whose silence says nothing, a path (kind `path`) apart from the words around it. The parts hold a
 * file's path and a scanner's name, which a result wrote: whoever draws them draws each through `ShownText`.
 */
export function historyParts(item: HistoryItem): HistoryPart[] {
  const run: HistoryPart = { text: `#${item.run}`, kind: 'run' }
  if (item.state === 'found') {
    return [run, plain(item.list === undefined || item.list === 'kept' ? ' found' : ` found, ${item.list}`)]
  }
  if (item.state === 'not-seen') {
    return [run, plain(' not seen ('), path(item.file), plain(' reviewed whole)')]
  }
  const why = silence(item)
  return why.length === 0 ? [run, plain(' not seen, so no evidence')] : [run, plain(' not seen, '), ...why, plain(', so no evidence')]
}

/** The same line as one string. */
export function historyWords(item: HistoryItem): string {
  return historyParts(item).map(part => part.text).join('')
}

/** The history's title, and how many runs it covers, said beside it. */
export const history = {
  title: 'Its history',
  runs: (runs: number) => plural(runs, 'run'),
} as const

/** The button that shows the runs past the first ten. */
export function showAllRuns(runs: number): string {
  return `Show all ${runs} runs`
}

/** How many runs of a finding's history show before the rest waits behind `Show all`. */
export const historyShown = 10
