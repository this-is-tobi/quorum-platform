import type { components } from '~/types/api'
import { count, localDate, numbered } from './values'

type FindingPage = components['schemas']['FindingPage']
type MergedRef = components['schemas']['MergedRef']
type Proposal = components['schemas']['Proposal']
type ProposalStats = components['schemas']['ProposalStats']

/** The numbers of findings, as a sentence lists them, each apart: `#130, #131 and #140`. */
function listedParts(numbers: number[]): IdentityPart[] {
  return numbers.flatMap((finding, index) => index === 0 ? [{ finding }] : [{ text: index === numbers.length - 1 ? ' and ' : ', ' }, { finding }])
}

/** A part of what is said of a finding's identity: words, or a finding they name, which a page draws as a link to it. */
export type IdentityPart = { text: string } | { finding: number }

/**
 * What a finding's facts say of its identity: `possibly the same as #123` while a proposal waits (the number is the other side's,
 * whichever side the page is), `exact, with #130 merged` for a finding that others were merged into, and `exact` otherwise.
 */
export function identityParts(page: Pick<FindingPage, 'aliases' | 'proposal'>): IdentityPart[] {
  if (page.proposal !== undefined) {
    return [{ text: 'possibly the same as ' }, { finding: page.proposal.other }]
  }
  return page.aliases.length === 0 ? [{ text: 'exact' }] : [{ text: 'exact, with ' }, ...listedParts(page.aliases), { text: ' merged' }]
}

type Numbers = Pick<Proposal, 'finding' | 'candidate'>

// The two findings of a proposal as a person says them: the new one, which a confirm merges, and the older one, which it keeps.
const named = (proposal: Numbers) => ({ finding: numbered(proposal.finding.number), candidate: numbered(proposal.candidate.number) })

/**
 * The card's lead, on the page of one side of the proposal: on the new finding `This finding may be #123 after an edit`, on the older
 * `#130 may be this finding after an edit`, then what both share and what the two answers do. The function's name stands apart, as
 * `code`, to be drawn as code. It is a result's text: whoever draws the sentence draws it through `ShownText`.
 */
export function proposalLead(proposal: Pick<Proposal, 'finding' | 'candidate' | 'function'>, side: 'new' | 'candidate'): { before: string, code: string, after: string } {
  const { finding, candidate } = named(proposal)
  const may = side === 'new' ? `This finding may be ${candidate}` : `${finding} may be this finding`
  return {
    before: `${may} after an edit: the same profile, file, category and function, `,
    code: proposal.function,
    after: `. Confirm to make them one finding, keeping ${candidate}'s history and triage; split to keep them apart.`,
  }
}

/** The proposal card (the finding page's `Possibly the same finding`): its title, its two blocks of evidence, its buttons and what they did. */
export const proposalCard = {
  title: 'Possibly the same finding',
  fresh: (proposal: Pick<Proposal, 'finding' | 'run'>) => `${numbered(proposal.finding.number)}, new in run ${numbered(proposal.run)}`,
  older: (proposal: Pick<Proposal, 'candidate'>) => `${numbered(proposal.candidate.number)}, last seen in run ${numbered(proposal.candidate.lastRun)}`,
  confirm: 'Confirm: one finding',
  split: 'Split: two findings',
  /** What the toast says of a confirm: the new finding is the one that was merged. */
  merged: (proposal: Numbers) => `${named(proposal).finding} merged into ${named(proposal).candidate}.`,
  /** What the toast says of a split. */
  kept: (proposal: Numbers) => `${named(proposal).finding} and ${named(proposal).candidate} kept apart.`,
  /** What the page calls what the card loads. */
  loading: 'the proposal',
  /** What a role that cannot answer attempted, for `Your role, <role>, cannot confirm or split: <the roles that can> can.` */
  action: 'confirm or split',
  /** The question a confirm asks first: a merge cannot be taken back from the page. */
  dialog: {
    title: (proposal: Numbers) => `Make ${named(proposal).finding} part of ${named(proposal).candidate}?`,
    description: (proposal: Numbers) => `${named(proposal).finding}'s runs join ${named(proposal).candidate}'s history; ${named(proposal).candidate}'s triage holds. This cannot be taken back from the page.`,
    confirm: 'Make them one',
    cancel: 'Cancel',
  },
} as const

/** What an alias's page says under its head: which finding answers for it, who made it so and when, in the browser's zone. The name is a person's text. */
export function mergedBanner(merged: MergedRef): string {
  const by = merged.by.name === '' ? '' : ` by ${merged.by.name}`
  return `Merged into ${numbered(merged.number)}${by} on ${localDate(new Date(merged.at))}.`
}

/** The link of an alias's banner that opens the finding that answers for it. */
export function openCanonical(number: number): string {
  return `Open ${numbered(number)}`
}

/**
 * How people answered the possible matches, after the line of those that still wait, or alone where none does, which
 * then names what was decided: never a bare percentage. Nothing while none is decided.
 */
export function matchesAnswered({ confirmed, split }: Pick<ProposalStats, 'confirmed' | 'split'>, alone = false): string | undefined {
  const decided = confirmed + split
  if (decided === 0) {
    return undefined
  }
  if (decided === 1) {
    // After the line of the matches that wait, the one decided is another one, and says so.
    return `The one ${alone ? 'possible match people' : 'already'} decided was ${confirmed === 1 ? 'one finding' : 'two'}.`
  }
  const matches = alone ? ' possible matches' : ''
  const were = (n: number) => `${count(n)} ${n === 1 ? 'was' : 'were'}`
  return `Of the ${count(decided)}${matches} people decided, ${were(confirmed)} one finding and ${were(split)} two.`
}
