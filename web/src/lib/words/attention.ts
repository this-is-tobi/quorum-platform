import { gapWords, storedReason } from './unread'
import { count, plural } from './values'

/** The part's heading. */
export const attentionTitle = 'What else needs a person'

/** What the page names when the part did not load. */
export const attentionWhat = 'what needs attention'

/** The link of a line about findings, for whoever may only read them. */
export const openFindings = 'Open the findings'

/** The link of a line about findings nobody judged, for whoever may judge them. */
export const judgeThem = 'Judge them'

/** The link of the line about possible matches, for whoever may answer them. */
export const compareThem = 'Compare them'

/** The link of a line about a run. */
export function openRun(run: number): string {
  return `Open run #${run}`
}

/** The findings nobody decided for 14 days, of all those shown that long: the line a project's dashboard puts first, from its summary. */
export function staleFindings(findings: number, shown: number): string {
  return `${count(findings)} ${findings === 1 ? 'has' : 'have'} had no decision for 14 days, of ${count(shown)} shown that long`
}

// A line names its project across projects, where it stands among several, and not on the project's own dashboard.
const of = (project: string | undefined) => project === undefined ? '' : ` of ${project}`

/** Findings nobody decided in over 30 days: `12 undecided findings older than 30 days in acme-payments`. */
export function undecidedOld(findings: number, project?: string): string {
  return `${count(findings)} undecided ${findings === 1 ? 'finding' : 'findings'} older than 30 days${project === undefined ? '' : ` in ${project}`}`
}

/** The proposals that wait for a person's answer: `3 possible matches to confirm in acme-payments`. */
export function possibleMatches(proposals: number, project?: string): string {
  return `${count(proposals)} possible ${proposals === 1 ? 'match' : 'matches'} to confirm${project === undefined ? '' : ` in ${project}`}`
}

/** The line of the matches that wait across projects, then how people answered the others. */
export function matchesLine(waiting: number, answered?: string): string {
  return answered === undefined ? possibleMatches(waiting) : `${possibleMatches(waiting)}. ${answered}`
}

/** What the part names when how people answered the matches did not load. */
export const matchesWhat = 'how people answered the possible matches'

/** The findings a run found first that nobody judged. */
export function newNotJudged(findings: number, run: number, project?: string): string {
  return `${count(findings)} new in run #${run}${of(project)}, not judged yet`
}

/** A run stored and not read, with why, as `storedReason` words it. */
export function storedUnread(run: number, project: string | undefined, version: string, newer: boolean, notReleased: boolean | undefined): string {
  return `Run #${run}${of(project)} is stored, not read: quorum ${version} ${storedReason(newer, notReleased)}.`
}

/** A run refused when it was read, with the title of its refusal. */
export function refused(run: number, project: string | undefined, title: string): string {
  return `Run #${run}${of(project)} was refused when read: ${title}`
}

/** A run whose result lists gaps, with the first one's reason in quorum's words. */
export function gaps(run: number, project: string | undefined, listed: number, reason: string): string {
  return `Run #${run}${of(project)} had ${plural(listed, 'gap')}: ${gapWords(reason)}.`
}
