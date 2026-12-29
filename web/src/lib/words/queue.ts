import type { components } from '~/types/api'
import { placeWords } from './finding'
import { decisionWords } from './judgement'
import { commitWords, count, numbered, plural } from './values'

type LastRun = components['schemas']['LastRun']
type Decision = components['schemas']['Decision']
type BatchResult = components['schemas']['DecisionBatchResult']
type BatchOutcome = BatchResult['outcomes'][number]

/** The line under the queue's table: what no finding has yet. It stood in 0.1.0's summary. */
export const proofsLine = 'Proof: none validated, no validator runs on this platform yet.'

/** The page's second line, for a project: its name and what its findings hold. */
export function projectLine(project: string, undecided: number, open: number): string {
  return `${project} · ${count(undecided)} undecided of ${count(open)} open`
}

/** The page's second line across projects. */
export function orgLine(projects: number, undecided: number, open: number): string {
  return `${plural(projects, 'project')} · ${count(undecided)} undecided of ${count(open)} open`
}

/** The labels of the filter bar's controls. */
export const filterLabels = {
  filter: 'Filter',
  status: 'Status',
  judgement: 'Judgement',
  profile: 'Profile',
  level: 'Level',
  path: 'Path',
  project: 'Project',
  sort: 'Sort',
} as const

/** What an option that takes every value is called. */
export const allOption = 'All'

export const statusOptions = [
  { value: 'open', label: 'Open' },
  { value: 'resolved', label: 'Resolved' },
  { value: 'all', label: allOption },
] as const

export const judgementOptions = [
  { value: 'undecided', label: 'Undecided' },
  { value: 'true', label: 'True' },
  { value: 'false', label: 'False' },
  { value: 'not-exploitable', label: 'Not exploitable' },
  { value: 'all', label: allOption },
] as const

export const levelOptions = [
  { value: 'all', label: allOption },
  { value: 'high', label: 'High' },
  { value: 'medium', label: 'Medium' },
  { value: 'low', label: 'Low' },
  { value: 'unreviewed', label: 'Unreviewed' },
] as const

/** The path field's placeholder. */
export const pathPlaceholder = 'contains…'

/** The switch that adds the discarded findings to the list, and the state's button that does the same. */
export const showDiscarded = 'Show discarded findings'

/** The sorts, each the value of the address' `sort` (the default first, W10). */
export const sortOptions = [
  { value: 'level', label: 'Level, then latest seen' },
  { value: 'first-seen', label: 'Oldest first' },
  { value: 'last-seen', label: 'Newest first' },
  { value: 'file', label: 'Path' },
] as const

/** The chips of the filters a link carries, and the button that clears every filter. */
export const chips = {
  folder: (folder: string) => folder === '.' ? 'at the root' : `folder ${folder}`,
  run: (run: number) => `Run ${numbered(run)}`,
  newIn: (run: number) => `New in run ${numbered(run)}`,
  age: (from: number, to?: number) => to === undefined ? `${from} days old or more` : `${from} to ${to} days old`,
  identity: 'Possible matches',
  suppressed: 'suppressed',
  withSuppressed: 'with suppressed',
  clear: 'Clear filters',
} as const

/** The name of the button that takes a chip's filter away. */
export function removeFilter(chip: string): string {
  return `Remove the filter ${chip}`
}

/** How many findings the filter shows of how many there are. */
export function shownOf(shown: number, total: number): string {
  return `${count(shown)} of ${count(total)}`
}

/** The grid's column heads; the first is the name of the header's checkbox. */
export const columns = {
  select: 'Select all shown',
  project: 'Project',
  level: 'Level',
  finding: 'Finding',
  profile: 'Profile',
  votes: 'Votes',
  triage: 'Triage',
  seen: 'Seen',
} as const

/** The grid's name: the project it lists the findings of, or the organization's projects. */
export function gridLabel(project: string | undefined): string {
  return project === undefined ? 'Findings across projects' : `Findings of ${project}`
}

/** The name of a row's checkbox. */
export function selectFinding(number: number): string {
  return `Select finding ${numbered(number)}`
}

/** The name of the button of a header that sorts. */
export function sortBy(column: string): string {
  return `Sort by ${column}`
}

/** The runs that held a finding, from the first to the last. */
export function seenCell(first: number, last: number, runs: number): string {
  return `${numbered(first)}–${numbered(last)} · ${plural(runs, 'run')}`
}

/** What stands before the claim of a finding the panel could not review. */
export const unreviewedPrefix = 'unreviewed: '

/** The line under a claim: its place, the rule when it has one, and its number. */
export function place(file: string, line: number | undefined, rule: string | undefined, number: number): string {
  return `${placeWords(file, line)}${rule === undefined ? '' : ` · ${rule}`} · ${numbered(number)}`
}

/** A row's menu. */
export const rowMenu = {
  label: (number: number) => `Triage ${numbered(number)}`,
  markTrue: 'Mark true',
  markFalse: 'Mark false…',
  markNotExploitable: 'Mark not exploitable…',
  setUndecided: 'Set back to undecided',
  resolve: 'Resolve',
  reopen: 'Reopen',
  open: (number: number) => `Open finding ${numbered(number)}`,
} as const

/** The bulk bar, which takes the row menu's words for its actions. */
export const bulk = {
  label: 'Bulk triage',
  /** How many are selected and, when the person may not decide them all, how many of them they cannot. */
  selected: (n: number, deciding: number) => {
    if (deciding === n) {
      return `${count(n)} selected`
    }
    return deciding === 0
      ? `${count(n)} selected: you cannot decide ${n === 1 ? 'it' : 'them'}.`
      : `${count(deciding)} of ${count(n)} selected: you cannot decide ${count(n - deciding)} of them.`
  },
  clear: 'Clear selection',
  selectAllMatching: (total: number) => `Select all ${count(total)} matching this filter`,
} as const

/** A dialog's title for a batch: the finding page's title and how many findings it decides. */
export function batchTitle(title: string, findings: number): string {
  return `${title} (${plural(findings, 'finding')})`
}

/** What the toast says of one decision, which has the person's `Undo`. */
export function recorded(words: string): string {
  return `Recorded: ${words}.`
}

/** What the toast says when another person decided the finding first. */
export const conflictToast = 'Someone else decided this finding since you opened it: the page now shows their decision.'

/** What the toast says of a batch that recorded every finding. */
export function recordedOn(words: string, findings: number): string {
  return `Recorded ${words} on ${plural(findings, 'finding')}.`
}

/** What the toast says of a batch where others decided some of the findings first. */
export function partial(recordedCount: number, total: number, conflicts: number): string {
  const were = conflicts === 1 ? '1 finding was' : `${count(conflicts)} findings were`
  return `Recorded on ${recordedCount} of ${total}: ${were} decided by someone else since you loaded them. The queue now shows their decisions.`
}

/** What the toast says of a batch with findings that could not be decided at all: an archived project's, or one that is gone. */
export function notDecided(recordedCount: number, total: number, missed: number): string {
  return `Recorded on ${recordedCount} of ${total}: ${plural(missed, 'finding')} could not be decided; the queue now shows them as they are.`
}

const wasRecorded = (outcome: BatchOutcome): outcome is BatchOutcome & { decision: Decision } => outcome.outcome === 'recorded' && outcome.decision !== undefined

/**
 * What a batch's toast says, for the results of one batch or of the several that take one back: every finding recorded (the
 * decision's words once each, in the sentence `recordedWords` makes of them), some decided by someone else, or some that
 * cannot be decided at all.
 */
export function batchWords(results: BatchResult[], recordedWords: (words: string, total: number) => string): string {
  const outcomes = results.flatMap(result => result.outcomes)
  const done = outcomes.filter(wasRecorded)
  const conflicts = outcomes.filter(outcome => outcome.outcome === 'conflict').length
  if (done.length === outcomes.length) {
    return recordedWords([...new Set(done.map(outcome => decisionWords(outcome.decision)))].join(' and '), done.length)
  }
  return conflicts === outcomes.length - done.length ? partial(done.length, outcomes.length, conflicts) : notDecided(done.length, outcomes.length, outcomes.length - done.length)
}

/** How many of a batch's findings were recorded: every one, some, or none, which the toast's mark follows. */
export function batchRecorded(results: BatchResult[]): 'all' | 'some' | 'none' {
  const outcomes = results.flatMap(result => result.outcomes)
  const done = outcomes.filter(wasRecorded).length
  if (done === outcomes.length) {
    return 'all'
  }
  return done === 0 ? 'none' : 'some'
}

/** What the page says when a batch is past the platform's cap. */
export const tooMany = 'At most 100 findings at once: narrow the filter.'

/** The line under the table: what the list always shows, the discarded findings it hides, and the latest run read. */
export function footer(discardedHidden: number, run: Pick<LastRun, 'number' | 'head' | 'view'> | undefined): string {
  const parts = ['unreviewed findings are always shown', `${count(discardedHidden)} discarded hidden`]
  if (run !== undefined) {
    parts.push(`run ${numbered(run.number)}${run.head === undefined ? '' : ` of ${commitWords(run.head)}`} is ${run.view === 'public' ? 'a public view' : 'a full result'}`)
  }
  return parts.join(' · ')
}

/** What the queue says under its list of the suppressed findings it leaves out, and the button that lists them. */
export function suppressedHidden(n: number): string {
  return `${count(n)} suppressed finding${n === 1 ? ' is' : 's are'} not listed.`
}
export const listSuppressed = 'List them'

/** The button that reads the next page. */
export const showMore = 'Show more findings'

/** What the loads call what they read. */
export const loadingWhat = { queue: 'the queue', more: 'more findings', dialog: 'the dialog' } as const

/** The queue's states when it lists nothing. */
export const emptyStates = {
  noResult: 'No result yet. Upload one: run quorum with -f json, then drop the file on Upload.',
  noKept: (readRuns: number, discarded: number) => `No kept finding in ${plural(readRuns, 'read run')}; ${count(discarded)} discarded.`,
  noMatch: 'No finding matches these filters.',
} as const
