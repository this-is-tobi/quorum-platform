import type { components } from '~/types/api'
import { count, plural } from './values'

type Role = components['schemas']['Member']['role']

/** The members page's title and its item's words in the bar. */
export const membersTitle = 'Members'

/** The members page's count: `4 people · 1 admin`, and `1 person` in the singular. */
export function peopleLine(people: number, admins: number): string {
  const noun = people === 1 ? 'person' : 'people'
  return `${count(people)} ${noun} · ${plural(admins, 'admin')}`
}

/** What the members page says under its title: how people come to be listed, and what a role given here reaches. */
export const membersLead = 'People appear here after their first sign-in. A role here holds on every project. To give a role on one project, open its settings.'

/** The members' search field. */
export const searchPeople = 'Search people'

/** What the members' search says when it holds nobody, and its button that empties it. */
export const noPersonMatches = 'No person matches this search.'
export const clearPeopleSearch = 'Clear the search'

/** The members table's name, which only a screen reader hears, and its columns. */
export const membersTable = 'Members'
export const memberColumns = { name: 'Name', identity: 'Identity', role: 'Role', lastSeen: 'Last seen' } as const

/** The host a person signed in without an identity provider has: the one-time code of this machine. */
const thisMachine = 'this machine'

/** A person's identity: the host of the issuer they signed in through, and their subject there. */
export function identity(host: string, subject: string): string {
  return `${host === '' ? thisMachine : host} · ${subject}`
}

/** The copy button's visible word, which is the start of every accessible name it has (WCAG 2.5.3). */
export const copyLabel = 'Copy'

/** The members' copy button's name. */
export function copyIdentity(name: string): string {
  return `Copy ${name}'s identity`
}

/** The no-role page's copy button's name. */
export const copyYourIdentity = 'Copy your identity'

/** What a copy that worked says, once to a screen reader and for two seconds beside the button. */
export const copied = 'Copied.'

/** What the members' and the no-role pages copy, as the words of a copy that did not work name it. */
export const theIdentity = 'the identity'

/** What a copy that did not work says, naming what was to be copied (with its article): it is selectable whole, so a person copies it themselves. */
export function notCopied(what: string): string {
  return `Not copied: select ${what} and copy it.`
}

/** A role a select offers: the word it is said with, and the API's. */
export interface RoleOption {
  word: string
  role: Role
}

/** The roles a person can hold, as the page says them: the API's `none` is `no role`. */
export const roleOptions: readonly RoleOption[] = [
  { word: 'viewer', role: 'viewer' },
  { word: 'triager', role: 'triager' },
  { word: 'admin', role: 'admin' },
  { word: 'no role', role: 'none' },
]

/** A role as the page says it. */
export function roleWord(role: Role): string {
  return roleOptions.find(option => option.role === role)?.word ?? role
}

/** The name of a person's role select. */
export function roleOf(name: string, role: Role): string {
  return `Role of ${name}: ${roleWord(role)}`
}

/** The toast of a role set: a role taken away is said as the person having none now. */
export function isNow(name: string, role: Role): string {
  return role === 'none' ? `${name} has no role now.` : `${name} is now ${roleWord(role)}.`
}

/** What a role that did not reach the platform says first. */
export const roleNotSent = 'The role did not reach the platform'

/** What the one person of an organization is told under the table. */
export const inviteColleagues = 'Invite colleagues: they appear here after their first sign-in.'

/** What the members' load is of, and what a person who cannot read them is told they cannot do. */
export const membersWhat = 'the members'
export const membersAction = 'open the members page'
export const roleAction = 'set a role'

/** The platform page's title and what its load is of. */
export const platformTitle = 'What the platform chose'
export const platformWhat = 'the platform\'s choices'
export const platformAction = 'open the platform page'

/**
 * The cards of the platform page, each the title of the lines whose name it takes: a line of the platform is its name,
 * a colon and what it says, and the name decides the card. A name that is not here, which a later platform adds, is a
 * card of its own, titled by the name.
 */
export const choiceCards: Readonly<Record<string, string>> = {
  'sign-in': 'Sign-in',
  'step-up': 'Step-up',
  transport: 'Transport',
  database: 'Database',
  storage: 'Storage',
  runner: 'Runner',
  'key custody': 'Keys',
  audit: 'Audit',
  quorum: 'quorum releases',
  policy: 'Content security policy',
  uploads: 'Uploads',
  ci: 'CI\'s trust',
  'first admin': 'First admin',
}

/** The title of the card of a line that holds no name. */
export const otherChoice = 'Other'

/** What the read of the organization's expiries is of, which the Triage card and the reason dialog say when it is slow or failed. */
export const expiriesWhat = 'the expiries'

/** How many days, as a sentence says them: 1 day, 180 days. */
function dayCount(days: number): string {
  return `${days} ${days === 1 ? 'day' : 'days'}`
}

/**
 * The platform page's Triage card (the design's 5.9): the days a decision holds, which an admin sets. The two labels read as a
 * sentence with the field and `days` after them; a role that cannot set them is told what they are (`holds`).
 */
export const triageCard = {
  title: 'Triage',
  help: 'A decision takes the days set when it is recorded. An admin may decide that one never expires.',
  notExploitable: 'Not exploitable holds for',
  suppression: 'A suppression holds for',
  days: 'days',
  range: 'Each is 1 to 3,650 days.',
  save: 'Save',
  saved: 'Saved.',
  action: 'set how long a decision holds',
  holds: (notExploitable: number, suppression: number) => `A not exploitable judgement holds ${dayCount(notExploitable)}; a suppression ${dayCount(suppression)}.`,
} as const
