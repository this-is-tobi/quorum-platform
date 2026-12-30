import type { RouteLocationNamedRaw } from 'vue-router'
import type { components } from '~/types/api'
import { reasonWords } from './judgement'
import { pageNames } from './shell'
import { clockTime, count, isTime, listed, localDate, numbered, plural, relativeTimeInHours, saidAsDate } from './values'

export type AuditEntry = components['schemas']['AuditEntry']
type Action = AuditEntry['action']
type Subject = components['schemas']['AuditSubject']
type Check = components['schemas']['ChainCheck']

/** The audit log's title and what the page says under it. */
export const auditTitle = pageNames.audit
export const auditLead = 'Who did what, newest first. An entry is never changed or deleted by the platform.'

/** What the load is of, and what a person who cannot open the page is told they cannot do. */
export const auditWhat = 'the audit log'
export const moreAudit = 'more entries'
export const auditAction = 'open the audit log'

/** What a screen reader hears before an entry's number and before its project. */
export const entryWords = { entry: 'Entry', on: 'on' } as const

/** The button that reads the next page. */
export const showMoreEntries = 'Show more entries'

/**
 * The two filters, which the address holds, drawn as one sentence: `Show everything on every project`. `what` and `project`
 * name the two selects to a screen reader.
 */
export const auditFilterLabels = { what: 'What', project: 'Project', show: 'Show', on: 'on', everyProject: 'every project', clear: 'Clear the filters' } as const

/** A filter by what was done: its value in the address, its words, and the actions or the kinds of them it asks the platform for. */
export interface AuditFilter { value: string, label: string, actions: readonly string[] }
export const auditFilters: readonly AuditFilter[] = [
  { value: '', label: 'everything', actions: [] },
  { value: 'roles', label: 'roles and teams', actions: ['member', 'team', 'project.member-role-changed', 'project.team-role-changed'] },
  { value: 'projects', label: 'projects and settings', actions: ['project.created', 'project.changed', 'project.archived', 'project.restored', 'trust-binding', 'rules.changed', 'triage-settings'] },
  { value: 'decisions', label: 'decisions', actions: ['decision', 'rules.applied', 'match'] },
  { value: 'labels', label: 'labels', actions: ['label'] },
  { value: 'runs', label: 'runs', actions: ['run'] },
  { value: 'exports', label: 'exports', actions: ['export'] },
  { value: 'sign-ins', label: 'sign-ins', actions: ['session', 'device-sign-in'] },
]

/** What the page says with no entry, with none the filters keep, and under the last of them. */
export const nothingRecorded = 'Nothing is recorded yet.'
export const nothingMatches = 'Nothing recorded matches.'
export const trailStarts = 'The trail starts here: entry 1. What was decided before it is on each finding\'s page.'

/** The card of the chain: its state and its title. */
export function chainWords(check: Check | undefined): { state: 'holds' | 'broken' | 'unchecked', title: string } {
  if (check === undefined) {
    return { state: 'unchecked', title: 'Not checked yet' }
  }
  return check.holds
    ? { state: 'holds', title: 'The chain holds' }
    : { state: 'broken', title: `The chain is broken at entry ${count(check.brokenAt ?? 0)}` }
}

/** What the card says before the first check, how many entries one read, and what to do of a chain that is broken. */
export const uncheckedWords = 'The platform checks it when it starts, then once a day.'
export const entriesHold = (n: number) => `${count(n)} ${n === 1 ? 'entry' : 'entries'}`

/** How many entries the last check read, before when it ran, which the page draws as a `<time>` of its own: a date takes `on` before it. */
export const checkedWords = (n: number, at: string, now: Date) => `${entriesHold(n)} checked ${saidAsDate(at, now) ? 'on ' : ''}`
/** What a chain that holds says after its check, as drawn: of two entries or more, since one has none before it to seal. */
export const sealedWords = (check: Check) => check.holds && check.entries >= 2 ? 'Each one seals the entry before it.' : ''
export const brokenAdvice = 'Compare the database with a backup: whoever changed it had the database\'s own access.'

export function brokenWords(why: Check['why']): string {
  switch (why) {
    case 'changed': return 'Its content is not what was recorded.'
    case 'unlinked': return 'It does not follow the entry before it.'
    case 'missing': return 'One or more entries are missing here.'
    default: return 'It does not hold.'
  }
}

/** What the entry where the chain breaks says of itself. */
export const chainBreaksHere = 'the chain breaks here'

/** A day's heading: `Today`, `Yesterday`, then the date, as the reader's own calendar counts them. */
export function dayHeading(day: string, now: Date): string {
  if (day === localDate(now)) {
    return 'Today'
  }
  return day === localDate(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1)) ? 'Yesterday' : day
}

/**
 * When an entry listed under `day` was written: how long ago for one of today, else its hour, after its date when the
 * heading over it is another day's.
 */
export function entryWhen(day: string): (at: string | Date, now: Date) => string {
  return (at, now) => {
    if (!isTime(at)) {
      return ''
    }
    const own = localDate(new Date(at))
    if (own === localDate(now)) {
      return relativeTimeInHours(at, now)
    }
    return own === day ? clockTime(at) : `${own} ${clockTime(at)}`
  }
}

const nameOf = (person: Subject | undefined) => person?.name ?? 'a person no longer known'

/** Who acted. */
export function auditActor(actor: Subject): string {
  switch (actor.type) {
    case 'person': return nameOf(actor)
    case 'ci': return actor.name === undefined ? 'a CI job' : `the CI job of the binding ${actor.name}`
    case 'rule': return 'a rule'
    case 'platform': return 'the platform'
    default: return actor.type
  }
}

// What a detail holds under a key. An entry that was altered in the database may hold anything, or nothing, and is drawn all the same.
const text = (entry: AuditEntry, key: string) => typeof entry.detail[key] === 'string' ? entry.detail[key] : ''
const whole = (entry: AuditEntry, key: string) => typeof entry.detail[key] === 'number' ? entry.detail[key] : undefined

// A team by its name of today, or by the slug it had once it is deleted.
const teamOf = (entry: AuditEntry) => `the team ${entry.object.name ?? text(entry, 'team')}`.trimEnd()
const numberOf = (noun: string, n: number | string | undefined) => n === undefined || n === '' ? `a ${noun}` : `${noun} ${numbered(Number(n))}`
const people = (n: number) => `${count(n)} ${n === 1 ? 'person' : 'people'}`

function roleChange(entry: AuditEntry, whom: string): string {
  const [from, to] = [text(entry, 'from'), text(entry, 'to')]
  if (to === 'none' || to === '') {
    return `took ${from === '' ? 'the role' : `the role ${from}`} from ${whom}`
  }
  return `gave ${whom} the role ${to}${from === 'none' || from === '' ? '' : ` (was ${from})`}`
}

const fields = new Map([['name', 'name'], ['repository', 'repository'], ['defaultBranch', 'default branch']])

function projectChange(entry: AuditEntry): string {
  const changed = text(entry, 'fields').split(' ').filter(field => field !== '').map(field => fields.get(field) ?? field)
  return changed.length === 0 ? 'changed the project' : `changed the project's ${listed(changed)}`
}

function ruleChange(entry: AuditEntry): string {
  const [from, to] = [whole(entry, 'resolveAfterRunsFrom'), whole(entry, 'resolveAfterRunsTo')]
  const rule = 'the rule that resolves a finding'
  if (to === undefined) {
    return `turned off ${rule}${from === undefined ? '' : ` (was ${plural(from, 'run')})`}`
  }
  return `set ${rule} to ${plural(to, 'run')} without it${from === undefined ? '' : ` (was ${count(from)})`}`
}

function expiryChange(entry: AuditEntry): string {
  const changed = [['not exploitable', 'notExploitableDays'] as const, ['a suppression', 'suppressionDays'] as const].flatMap(([words, key]) => {
    const [from, to] = [whole(entry, `${key}From`), whole(entry, `${key}To`)]
    return from === undefined || to === undefined ? [] : [{ words, days: `${plural(to, 'day')} (was ${count(from)})` }]
  })
  if (changed.length === 0) {
    return 'changed how long a decision holds'
  }
  return `set ${changed.map(({ words, days }, index) => index === 0 ? `${words} to hold ${days}` : `${words} ${days}`).join(' and ')}`
}

function runReceived(entry: AuditEntry): string {
  const unread = text(entry, 'status') === 'stored-unread' ? ', stored and not read' : ''
  return `${text(entry, 'provenance') === 'ci' ? 'submitted' : 'uploaded'} ${numberOf('run', whole(entry, 'run'))}${unread}`
}

const judged = (value: string) => value === 'not-exploitable' ? 'not exploitable' : value

function decision(entry: AuditEntry): string {
  const finding = numberOf('finding', whole(entry, 'finding'))
  const [from, to, reason] = [text(entry, 'from'), text(entry, 'to'), text(entry, 'reason')]
  switch (text(entry, 'axis')) {
    case 'judgement': {
      const was = from === '' ? '' : ` (was ${judged(from)})`
      return to === 'undecided' ? `set ${finding} back to undecided${was}` : `judged ${finding} ${judged(to)}${reason === '' ? '' : `: ${reasonWords(reason)}`}${was}`
    }
    case 'lifecycle': return `${to === 'open' ? 'reopened' : 'resolved'} ${finding}`
    case 'suppression': return to === 'none' ? `lifted the suppression of ${finding}` : `suppressed ${finding}`
    default: return `decided ${finding}`
  }
}

function rulesApplied(entry: AuditEntry): string {
  const [resolved = 0, reopened = 0, unsuppressed = 0] = ['resolved', 'reopened', 'unsuppressed'].map(key => whole(entry, key))
  const did = [
    resolved > 0 ? `resolved ${plural(resolved, 'finding')}` : '',
    reopened > 0 ? `reopened ${plural(reopened, 'finding')}` : '',
    unsuppressed > 0 ? `lifted ${plural(unsuppressed, 'suppression')}` : '',
  ].filter(part => part !== '')
  return `${did.length === 0 ? 'decided' : listed(did)} after ${numberOf('run', whole(entry, 'run'))}`
}

const formats = new Map([['sarif', 'SARIF']])

function exported(entry: AuditEntry): string {
  const [results, format] = [whole(entry, 'results'), text(entry, 'format')]
  if (format === 'bench-cases') {
    const cases = results === undefined ? 'cases' : plural(results, 'case')
    return `exported ${cases} for quorum bench, ${text(entry, 'split') === 'held-out' ? 'held out' : 'to tune with'}`
  }
  const as = format === '' ? '' : ` as ${formats.get(format) ?? format}`
  return `exported ${results === undefined ? 'findings' : plural(results, 'finding')}${as}${entry.detail.suppressed === true ? ', with those set aside' : ''}`
}

const match = (entry: AuditEntry, is: string) => `said ${numberOf('finding', whole(entry, 'finding'))} ${is} ${numberOf('finding', whole(entry, 'other'))}`

/** What each action did, in words that follow who acted. */
const words: Readonly<Record<Action, (entry: AuditEntry) => string>> = {
  'session.began': entry => entry.detail.stepUp === true ? 'signed in again, to confirm it was them' : 'signed in',
  'session.ended': () => 'signed out',
  'member.role-changed': entry => entry.detail.bootstrap === true ? `made ${nameOf(entry.object)} the first admin` : roleChange(entry, nameOf(entry.object)),
  'team.created': entry => `made ${teamOf(entry)}`,
  'team.renamed': entry => `renamed ${teamOf(entry)}`,
  'team.deleted': entry => `deleted ${teamOf(entry)}, with ${people(whole(entry, 'people') ?? 0)} and ${plural(whole(entry, 'projects') ?? 0, 'project')}`,
  'team.member-added': entry => `put ${nameOf(entry.person)} in ${teamOf(entry)}`,
  'team.member-removed': entry => `took ${nameOf(entry.person)} out of ${teamOf(entry)}`,
  'project.member-role-changed': entry => roleChange(entry, nameOf(entry.object)),
  'project.team-role-changed': entry => roleChange(entry, teamOf(entry)),
  'project.created': () => 'added the project',
  'project.changed': projectChange,
  'project.archived': () => 'archived the project',
  'project.restored': () => 'restored the project',
  'trust-binding.saved': entry => `saved the trust binding ${text(entry, 'binding')}`.trimEnd(),
  'trust-binding.removed': entry => `removed the trust binding ${text(entry, 'binding')}`.trimEnd(),
  'rules.changed': ruleChange,
  'triage-settings.changed': expiryChange,
  'run.received': runReceived,
  'device-sign-in.allowed': () => 'allowed the sign-in of a terminal',
  'device-sign-in.denied': () => 'denied the sign-in of a terminal',
  'decision.recorded': decision,
  'rules.applied': rulesApplied,
  'match.confirmed': entry => match(entry, 'is'),
  'match.split': entry => match(entry, 'is not'),
  'label.answered': entry => text(entry, 'stage') === 'revised'
    ? `changed their label of ${numberOf('finding', whole(entry, 'finding'))}`
    : `labelled ${numberOf('finding', whole(entry, 'finding'))} blind`,
  'export.made': exported,
}

/** Every action the page has words for. */
export const auditActions = Object.keys(words) as Action[]

/** An entry in words: what was done, after who did it, and what it was done on. An action of a later platform is said by its code. */
export function auditLine(entry: AuditEntry): { what: string, on: string } {
  return {
    what: Object.hasOwn(words, entry.action) ? words[entry.action](entry) : entry.action,
    on: entry.project === undefined ? 'the organization' : entry.project.name ?? entry.project.slug ?? 'a project no longer known',
  }
}

/** The page of the run or the finding an entry is about, when it names one of a project the platform still holds. */
export function auditTarget({ object, project }: AuditEntry): RouteLocationNamedRaw | undefined {
  if (project?.slug === undefined || object.id === undefined || !/^\d+$/.test(object.id) || (object.type !== 'run' && object.type !== 'finding')) {
    return undefined
  }
  return { name: object.type, params: { project: project.slug, [object.type]: object.id } }
}
