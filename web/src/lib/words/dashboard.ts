import { shownText } from '~/lib/shown-text'
import { commitWords, count, duration, plural } from './values'

/** What a tile reads while its figure is unknown: a project that no run has reached. */
export const noValue = '—'

/** The head's button that opens the upload of the project. */
export const uploadResult = 'Upload a result'

/** The head's button that opens the project's settings. */
export const settingsLabel = 'Settings'

/** The tiles' labels, which are also the first words of each one's name as a link. */
export const tileLabels = {
  open: 'Open',
  lastRun: 'Last run',
  judged: 'Judged, last 7 days',
  oldest: 'Oldest undecided',
  stale: 'No decision after 14 days',
} as const

/** What the page names when the summary it reads did not load. */
export const summaryWhat = 'the summary'

/** The head's words of the project's default branch. */
export function defaultBranch(branch: string): string {
  return `default branch ${branch}`
}

/**
 * The head's words of the last run: `last run #16 of 7b2e4d0 (2h ago, a full result)` or, of a result that
 * holds nothing of a public view, `(…, a public view)`. A run with no head says none. `time` is the words of
 * the run's time, which the page draws as a time (`aroundTime`).
 */
export function lastRunLine(run: number, head: string | undefined, time: string, view: 'full' | 'public'): string {
  const of = head === undefined ? '' : ` of ${commitWords(head)}`
  return `last run #${run}${of} (${time}, ${view === 'public' ? 'a public view' : 'a full result'})`
}

/** The part of an open count that says how many of the open findings are suppressed, which the count holds: nothing at none. */
export function suppressedPart(suppressed: number): string {
  return suppressed > 0 ? ` · ${count(suppressed)} suppressed` : ''
}

/** The open tile's line: the undecided findings, then the unreviewed ones and the suppressed ones when there are any. */
export function openLine(undecided: number, unreviewed: number, suppressed = 0): string {
  return `${count(undecided)} undecided${unreviewed > 0 ? ` · ${count(unreviewed)} unreviewed` : ''}${suppressedPart(suppressed)}`
}

/** What a run says of its gaps: `no gap`, `1 gap`, `2 gaps`. */
export function gapWords(gaps: number): string {
  return gaps === 0 ? 'no gap' : plural(gaps, 'gap')
}

/** What the last run tile says after the time: its kept findings and whether its result lists a gap. */
export function lastRunAfterTime(kept: number, gaps: number): string {
  return ` · ${count(kept)} kept · ${gapWords(gaps)}`
}

/** The last run tile's line: `2h ago · 4 kept · no gap`, or `· 2 gaps`. */
export function lastRunTile(time: string, kept: number, gaps: number): string {
  return `${time}${lastRunAfterTime(kept, gaps)}`
}

/**
 * A line cut in two around the time it holds, so that the page draws the time as a time and the rest as
 * text. A line that holds no such time is the first half alone.
 */
export function aroundTime(line: string, time: string): [string, string] {
  const at = line.lastIndexOf(time)
  return at < 0 ? [line, ''] : [line.slice(0, at), line.slice(at + time.length)]
}

/** The judged tile's line: the median time of the week's decisions, or that none was timed. */
export function medianLine(medianMs: number | undefined): string {
  return medianMs === undefined ? 'no decision timed yet' : `median ${duration(medianMs)} to decide`
}

/** The oldest tile's value: the whole days the oldest undecided finding has waited. */
export function oldestValue(days: number): string {
  return plural(days, 'day')
}

/** The oldest tile's line: the finding's profile and level, and that no due date exists. */
export function oldestLine(profile: string, level: string | undefined): string {
  return `${profile}, ${level ?? 'unreviewed'} · no due dates set`
}

/** The oldest tile's line when no finding is undecided. */
export const nothingUndecided = 'nothing undecided'

/** The stale tile's line: what its count is of, or that none was shown that long. */
export function staleLine(shown: number): string {
  return shown === 0 ? 'none shown 14 days or more' : `of ${count(shown)} shown 14 days or more`
}

/** A tile that is one link, named by its label, its value, its line and the words of its action: what a screen reader reads of it. */
export function tileName(label: string, value: string, line: string | undefined, action?: string): string {
  return [`${label}: ${value}`, line, action].filter(part => part !== undefined).join(', ')
}

/** The title of what replaces the charts of a project no result has reached. */
export const emptyTitle = 'Awaiting first run'

/** The sentence under it; it names CI's step to a role that can add it, with the link that leads to the settings card where CI's trust is set. */
export function emptyDescription(project: string, withCi: boolean): string {
  return `No result has reached ${project} yet. Run quorum with -f json and upload the file${withCi ? ', or add one step to its CI' : ''}.`
}

export const addCiStep = 'Add one step to its CI'

/** What a project's page says of a project in its address that the list does not hold: the slug is the address's, so shown text. */
export function unknownProject(slug: string): string {
  return `No such project: ${shownText(slug)} is not one you can read.`
}

/** What a project's page says while the list is read again, which may hold a project the address names. */
export function lookingForProject(slug: string): string {
  return `Looking for ${shownText(slug)}…`
}

/** What a project's page says when the list that would tell whether the address's project exists did not load: it says nothing of the project. */
export function projectUnchecked(slug: string): string {
  return `Whether ${shownText(slug)} is a project you can read is not known: the list of projects did not load. Reload to try again.`
}

/** What joins the parts of the head's line: the repository, the default branch and the last run. */
export const headJoin = ' · '

/** Why the summary did not load when the platform answered a project with none. */
export const noSummary = 'the platform sent no summary for the project.'
