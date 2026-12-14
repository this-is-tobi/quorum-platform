import { gapWords } from './quorum'
import { storedReason } from './run'
import { count, plural } from './values'

/** The card's title. */
export const attentionTitle = 'Needs attention'

/** What the page names when the card did not load. */
export const attentionWhat = 'what needs attention'

/** The card's line when nothing needs a person. */
export const attentionEmpty = 'Nothing needs attention: every last run was read whole, its new findings are judged, and no undecided finding is older than 30 days.'

/** The card's line on an archived project, whose findings take no decision, once its runs ask for nothing. */
export function attentionArchived(project: string): string {
  return `Nothing needs attention: ${project} is archived.`
}

/** The link of a line about findings. */
export const openFindings = 'Open the findings'

/** The link of a line about a run. */
export function openRun(run: number): string {
  return `Open run #${run}`
}

// A line names its project on the overview, where it stands among several, and not on the project's own dashboard.
const of = (project: string | undefined) => project === undefined ? '' : ` of ${project}`

/** Findings nobody decided in over 30 days: `12 undecided findings older than 30 days in acme-payments`. */
export function undecidedOld(findings: number, project?: string): string {
  return `${count(findings)} undecided ${findings === 1 ? 'finding' : 'findings'} older than 30 days${project === undefined ? '' : ` in ${project}`}`
}

/** The proposals that wait for a person's answer: `3 possible matches to confirm in acme-payments`. */
export function possibleMatches(proposals: number, project?: string): string {
  return `${count(proposals)} possible ${proposals === 1 ? 'match' : 'matches'} to confirm${project === undefined ? '' : ` in ${project}`}`
}

/** The findings a run found first that nobody judged. */
export function newNotJudged(findings: number, run: number, project?: string): string {
  return `${count(findings)} new in run #${run}${of(project)}, not judged yet`
}

/** A run stored and not read, with why: its release is newer than the platform's, or one it does not hold. */
export function storedUnread(run: number, project: string | undefined, version: string, newer: boolean): string {
  return `Run #${run}${of(project)} is stored, not read: quorum ${version} ${storedReason(newer)}.`
}

/** A run refused when it was read, with the title of its refusal. */
export function refused(run: number, project: string | undefined, title: string): string {
  return `Run #${run}${of(project)} was refused when read: ${title}`
}

/** A run whose result lists gaps, with the first one's reason in quorum's words. */
export function gaps(run: number, project: string | undefined, listed: number, reason: string): string {
  return `Run #${run}${of(project)} had ${plural(listed, 'gap')}: ${gapWords(reason)}.`
}
