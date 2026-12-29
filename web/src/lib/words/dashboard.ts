import { shownText } from '~/lib/shown-text'
import { count, duration, plural } from './values'

/** What a figure reads while it is unknown: a project that no run has reached. */
export const noValue = '—'

/** The button that opens the upload of the project. */
export const uploadResult = 'Upload a result'

/** What the page names when the summary it reads did not load. */
export const summaryWhat = 'the summary'

/** What the parts of the page name when the figures they read did not load. */
export const mapWhat = 'the findings by file'
export const foldersWhat = 'the findings by folder'
export const profilesWhat = 'the findings by profile'

/** The words of a project's default branch. */
export function defaultBranch(branch: string): string {
  return `default branch ${branch}`
}

/** The part of an open count that says how many of the open findings are suppressed, which the count holds: nothing at none. */
export function suppressedPart(suppressed: number): string {
  return suppressed > 0 ? ` · ${count(suppressed)} suppressed` : ''
}

/** What a run says of its gaps: `no gap`, `1 gap`, `2 gaps`. */
export function gapWords(gaps: number): string {
  return gaps === 0 ? 'no gap' : plural(gaps, 'gap')
}

/**
 * A line cut in two around the part it holds, so that the page draws the part as a time, a link or a figure and the
 * rest as text. A line that holds no such part is the first half alone.
 */
export function aroundTime(line: string, time: string): [string, string] {
  const at = line.lastIndexOf(time)
  return at < 0 ? [line, ''] : [line.slice(0, at), line.slice(at + time.length)]
}

/** The median time of the week's decisions, or that none was timed. */
export function medianLine(medianMs: number | undefined): string {
  return medianMs === undefined ? 'no decision timed yet' : `median ${duration(medianMs)} to decide`
}

/** What the count of the findings nobody decided for 14 days is of, or that none was shown that long. */
export function staleLine(shown: number): string {
  return shown === 0 ? 'none shown 14 days or more' : `of ${count(shown)} shown 14 days or more`
}

/** A tile that is one link, named by its label, its value, its line and the words of its action: what a screen reader reads of it. */
export function tileName(label: string, value: string, line: string | undefined, action?: string): string {
  return [`${label}: ${value}`, line, action].filter(part => part !== undefined).join(', ')
}

// A count up to twelve is written in letters where it starts the title.
const inLetters = ['One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten', 'Eleven', 'Twelve']

/** The page's title: how many findings wait for a person, or why none does. */
export function waitingTitle({ open, undecided, suppressed }: { open: number, undecided: number, suppressed: number }): string {
  if (open === 0) {
    return 'Nothing is open'
  }
  if (suppressed === open) {
    return 'Every open finding is suppressed'
  }
  if (undecided === 0) {
    return 'Nothing waits for a person'
  }
  return `${inLetters[undecided - 1] ?? count(undecided)} ${undecided === 1 ? 'finding waits' : 'findings wait'} for a person`
}

/** What the panel kept and is still open: nothing when nothing is. */
export function keptSentence(open: number): string | undefined {
  return open === 0 ? undefined : `The panel kept ${count(open)} that ${open === 1 ? 'is' : 'are'} still open.`
}

/** How many of the open findings people have judged: nothing when none. */
export function judgedSentence(judged: number): string | undefined {
  return judged === 0 ? undefined : `People have judged ${count(judged)} of them.`
}

/** A number of whole days ago, as a person says it. */
export function seenWords(days: number): string {
  if (days === 0) {
    return 'today'
  }
  return days === 1 ? 'yesterday' : `${count(days)} days ago`
}

/**
 * The sentence of the finding that has waited longest, around its age, which is a link: what stands before it, and
 * after it who found the finding and the level it was kept at.
 */
export function oldestSentence(profile: string, level: string | undefined): [string, string] {
  return ['The oldest one waiting was first seen ', ` (${shownText(profile)}, ${level ?? 'unreviewed'}).`]
}

/** The button that opens the next finding to judge, for whoever may judge it. */
export const judgeNext = 'Judge the next one'

/** The same button for whoever may only read it. */
export const readNext = 'Read the next one'

/** The words under the number of findings that wait, inside the half circle. */
export function waitCaption(undecided: number, open: number): string {
  return `${undecided === 1 ? 'waits' : 'wait'}, of ${count(open)} open`
}

/** The word under the 0 of a project no run has reached. */
export const findingsCaption = 'findings'

/** The word under the 0 of a project with nothing open: it may have had findings, so it does not say it has none. */
export const openCaption = 'open'

/** What a seat stands for when the findings are too many for one each. */
export function seatScale(per: number): string {
  return `One seat stands for ${count(per)} findings. A judgement with fewer still has a seat.`
}

/** The title of a project no result has reached. */
export const firstRunTitle = 'Waiting for a first run'

/** The sentence under it; it names CI's step to a role that can add it, with the link that leads to the settings card where CI's trust is set. */
export function emptyDescription(project: string, withCi: boolean): string {
  return `No result has reached ${project} yet. Run quorum with -f json and upload the file${withCi ? ', or add one step to its CI' : ''}.`
}

export const addCiStep = 'Add one step to its CI'

/** The headings of the page's parts that no other part of the app names. */
export const partTitles = {
  where: 'Where they are',
  profiles: 'By profile',
  last: 'The last run',
  judging: 'How the judging goes',
} as const

/** A folder as a path says it is one; the root of the repository is `.` to the platform. */
export function folderWords(folder: string): string {
  return folder === '.' ? './' : `${folder}/`
}

/** What the map writes of a finding: the line the panel cited, or the finding's number when it cites none. */
export function linePill(line: number, number: number): string {
  return line > 0 ? String(line) : `#${number}`
}

/** The name of a finding's link in the map, which starts with what the link shows. */
export function findingWords(number: number, file: string, line: number, judgement: string): string {
  return line > 0 ? `${line} in ${file}: finding #${number}, ${judgement}` : `#${number} in ${file}, ${judgement}`
}

/** What the map of the findings by file says of its numbers. */
export const mapNote = 'Each number is a line the panel cited.'

/** What stands for the map when every open finding is suppressed. */
export const suppressedUnlisted = 'Every open finding is suppressed, so none is listed here.'

/** How many of a folder's or a profile's open findings wait for a person, and how many are suppressed, which have no seat. */
export function waitingOf(undecided: number, open: number, suppressed = 0): string {
  const waiting = `${count(undecided)} of ${count(open)} ${undecided === 1 ? 'waits' : 'wait'}`
  return suppressed > 0 ? `${waiting}, ${count(suppressed)} suppressed` : waiting
}

/** The name of a profile's link to what waits: what the link shows, then the profile, which the link alone does not say. */
export function waitingIn(waiting: string, profile: string): string {
  return `${waiting}, profile ${shownText(profile)}`
}

/** Which folders the list of folders holds, of those with an open finding. */
export function foldersNote(shown: number, folders: number): string {
  const which = shown < folders
    ? `The ${shown} folders of ${count(folders)} with the most to judge.`
    : 'The folders with the most to judge come first.'
  return `${which} A folder opens its findings.`
}

/** What the last run read, between its number and its time; `commit` is its commit as the page writes it, when it has one. */
export function lastRunRead(commit: string | undefined): string {
  return commit === undefined ? ' came ' : ` read ${commit}, `
}

/** What the last run's result is, after its time: everything, or what a public view holds. */
export function lastRunResult(view: 'full' | 'public'): string {
  return `: a ${view === 'public' ? 'public view' : 'full result'}.`
}

/** What the last run kept, up to its gaps, which are a link. How many are new is left out while it is not known. */
export function lastRunKept(kept: number, found: number | undefined): string {
  if (kept === 0) {
    return 'It kept no finding and had '
  }
  if (kept === 1) {
    return `It kept 1 finding${found === undefined ? '' : found === 0 ? ', seen before,' : ', a new one,'} and had `
  }
  const of = found === undefined ? '' : `, ${found === 0 ? 'none' : count(found)} of them new,`
  return `It kept ${count(kept)} findings${of} and had `
}

// A duration as a sentence says it, in the first unit whose rounded count does not reach the next one: 59.5 seconds is
// 1 minute, never 60 seconds. Under half a second there is nothing to count.
function spelled(ms: number): string {
  if (ms < 500) {
    return 'under a second'
  }
  const units = [['second', 1000, 60], ['minute', 60_000, 60], ['hour', 3_600_000, 24], ['day', 86_400_000, Number.POSITIVE_INFINITY]] as const
  const [unit, size] = units.find(([, size, next]) => Math.round(ms / size) < next)!
  return plural(Math.round(ms / size), unit)
}

/** How many findings were judged in the last 7 days, and how long a decision took at the median. */
export function judgedWeek(judged: number, medianMs: number | undefined): string {
  if (judged === 0) {
    return 'None judged in the last 7 days.'
  }
  const median = medianMs === undefined ? 'no decision timed yet' : `${spelled(medianMs)} each at the median`
  return `${count(judged)} judged in the last 7 days, ${median}.`
}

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

/** Why the summary did not load when the platform answered a project with none. */
export const noSummary = 'the platform sent no summary for the project.'
