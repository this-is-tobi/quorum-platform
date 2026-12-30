import type { Fact } from '~/lib/facts'
import { counted } from './values'

/** The platform page's title and what its load is of. */
export const platformTitle = 'What the platform chose'
export const platformWhat = 'the platform\'s choices'
export const platformAction = 'open the platform page'

/** What the platform page says under its title. */
export const platformLead = 'How this deployment runs, read from the platform itself.'

/**
 * The platform page's headings, and the lines that stand under each, by their names, in the order they are drawn. A line of
 * the platform is its name, a colon and what it says. A name that is not here, which a later platform adds, is drawn under
 * `Other`.
 */
export const choiceGroups: readonly { title: string, lines: Readonly<Record<string, string>> }[] = [
  { title: 'Who gets in', lines: { 'sign-in': 'Sign-in', 'first admin': 'First admin', 'step-up': 'Step-up', transport: 'Transport', policy: 'Content security policy' } },
  { title: 'What comes in', lines: { quorum: 'quorum releases', uploads: 'Uploads', ci: 'CI\'s trust', runner: 'Runner' } },
  { title: 'What is kept', lines: { database: 'Database', storage: 'Storage', 'key custody': 'Keys', audit: 'Audit' } },
]

/** The heading of the lines this release does not know. */
export const otherChoice = 'Other'

/**
 * The platform's lines under their headings, each name once with what every line of it says, in the order of `choiceGroups`.
 * A line it does not know is under `Other` with its own name, in the order it came; a heading with no line is not there.
 */
export function choiceParts(lines: readonly string[]): { title: string, facts: Fact[] }[] {
  const said = new Map<string, string[]>()
  for (const line of lines) {
    const colon = line.indexOf(': ')
    const name = colon < 0 ? '' : line.slice(0, colon)
    said.set(name, [...said.get(name) ?? [], colon < 0 ? line : line.slice(colon + 2)])
  }
  const fact = (name: string, label: string): Fact => ({ label, items: said.get(name)!.map(text => ({ text })) })
  const known = choiceGroups.map(group => ({
    title: group.title,
    facts: Object.entries(group.lines).filter(([name]) => said.has(name)).map(([name, label]) => fact(name, label)),
  }))
  const unknown = [...said.keys()].filter(name => !choiceGroups.some(group => Object.hasOwn(group.lines, name)))
  return [...known, { title: otherChoice, facts: unknown.map(name => fact(name, name)) }].filter(part => part.facts.length > 0)
}

/**
 * The platform page's last part (the design's 5.9): the days a decision holds, which an admin sets. Each label reads as a
 * sentence with the field and `days` after it, `day.` after 1; a role that cannot set them is told what they are (`holds`).
 */
export const decisionDays = {
  title: 'How long a decision holds',
  help: 'A decision takes the days set when it is recorded. An admin may decide that one never expires.',
  notExploitable: 'Not exploitable holds for',
  suppression: 'A suppression holds for',
  // The unit follows what the field holds.
  days: (held: number) => held === 1 ? 'day.' : 'days.',
  range: 'Each is 1 to 3,650 days.',
  save: 'Save',
  saved: 'Saved.',
  action: 'set how long a decision holds',
  holds: (notExploitable: number, suppression: number) => `A not exploitable judgement holds ${counted(notExploitable, 'day')}; a suppression ${counted(suppression, 'day')}.`,
} as const
