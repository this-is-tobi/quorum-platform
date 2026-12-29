import type { components } from '~/types/api'
import { levelWords } from './finding'
import { decisionWords } from './judgement'
import { commitWords, count, numbered, plural } from './values'

type LastRun = components['schemas']['LastRun']
type Row = components['schemas']['FindingRow']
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

/** The filter's sentence: the words between its choices. */
export const sentence = { show: 'Show', from: 'from', at: 'at', in: 'in', by: 'by' } as const

/** The names of the sentence's choices and of More filters' fields. */
export const filterLabels = {
  judgement: 'Judgement',
  profile: 'Profile',
  level: 'Confidence',
  project: 'Project',
  sort: 'Order',
  status: 'Status',
  path: 'Part of the path',
  filter: 'The filter, typed',
} as const

/** What the sentence says for no choice of profile, and for none of project. */
export const anyProfile = 'any profile'
export const everyProject = 'every project'

export const judgementOptions = [
  { value: 'undecided', label: 'undecided' },
  { value: 'true', label: 'true' },
  { value: 'not-exploitable', label: 'not exploitable' },
  { value: 'false', label: 'false' },
  { value: 'all', label: 'every judgement' },
] as const

/** A choice of `Judgement` with how many findings it shows, where the page holds the count. */
export function judgementCounted(label: string, shown: number): string {
  return `${label}, ${count(shown)}`
}

export const levelOptions = [
  { value: 'all', label: 'any confidence' },
  { value: 'high', label: 'high confidence' },
  { value: 'medium', label: 'medium confidence' },
  { value: 'low', label: 'low confidence' },
  { value: 'unreviewed', label: 'unreviewed' },
] as const

/** The button that opens the filters the sentence does not hold. */
export const moreFilters = 'More filters'

/** What the button says of itself to a screen reader while it cannot close what it opened. */
export const moreFiltersHeld = 'It stays open while one of its filters is set.'

export const statusOptions = [
  { value: 'open', label: 'open' },
  { value: 'resolved', label: 'resolved' },
  { value: 'all', label: 'open and resolved' },
] as const

/** The path field's placeholder. */
export const pathPlaceholder = 'contains…'

/** The checkbox that adds the discarded findings to the list, and the state's button that does the same. */
export const showDiscarded = 'Show discarded findings'

/** The orders, each the value of the address' `sort` (the app's default first). */
export const sortOptions = [
  { value: 'file', label: 'file' },
  { value: 'level', label: 'confidence' },
  { value: 'first-seen', label: 'oldest first' },
  { value: 'last-seen', label: 'newest first' },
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

/** The grid's column heads, which assistive technology alone reads; the first is the name of the header's checkbox. */
export const columns = {
  select: 'Select all shown',
  line: 'Line',
  finding: 'Finding',
  votes: 'Votes',
  details: 'Details',
  triage: 'Triage',
} as const

/** The page's title across projects. */
export const titleAcross = 'Findings of every project'

/** The grid's name: the project it lists the findings of, or the organization's projects. */
export function gridLabel(project: string | undefined): string {
  return project === undefined ? 'Findings across projects' : `Findings of ${project}`
}

/** The name of a row's checkbox. */
export function selectFinding(number: number): string {
  return `Select finding ${numbered(number)}`
}

/** What stands before the claim of a finding the panel could not review. */
export const unreviewedPrefix = 'unreviewed: '

/**
 * The small line under a claim: the finding's number, its rule when it has one, the runs that held it and, once it is
 * judged or resolved, what it is (`state`).
 */
export function underClaim({ number, rule, firstRun, run, runs }: Pick<Row, 'number' | 'rule' | 'firstRun' | 'run' | 'runs'>, state?: string): string {
  const seen = runs === 1 ? `run ${numbered(run)}` : `${numbered(firstRun)}–${numbered(run)} in ${plural(runs, 'run')}`
  return [numbered(number), rule, seen, state].filter(part => part !== undefined).join(', ')
}

/** A finding's confidence and its profile in words; the profile alone for one the panel did not keep, which has none. */
export function levelAndProfile(row: Pick<Row, 'list' | 'level' | 'profile'>): string {
  const level = levelWords(row)
  return level === '—' ? row.profile : `${level}, ${row.profile}`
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

/** The bar of a selection: its name, its buttons and what it says of those selected. */
export const bulk = {
  label: 'Selected findings',
  /** The bar's buttons, shorter than a row menu's items: the bar's name says what they act on. */
  actions: { true: 'True', 'not-exploitable': 'Not exploitable', false: 'False', undecided: 'Set undecided', resolve: 'Resolve', reopen: 'Reopen' },
  /** How many are selected and, when the person may not decide them all, how many of them they cannot. */
  selected: (n: number, deciding: number) => {
    if (deciding === n) {
      return `${count(n)} selected`
    }
    return deciding === 0
      ? `${count(n)} selected: you cannot decide ${n === 1 ? 'it' : 'them'}.`
      : `${count(deciding)} of ${count(n)} selected: you cannot decide ${count(n - deciding)} of them.`
  },
  clear: 'Clear',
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
