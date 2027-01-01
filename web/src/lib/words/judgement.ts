import type { components } from '~/types/api'
import { localDate, plural } from './values'

type Decision = components['schemas']['Decision']
type JudgementState = components['schemas']['JudgementState']

/** What a judgement says, whether it is the state of a finding or the value of a decision. */
type Judgement = Pick<Decision, 'reason' | 'locations'> & { value: string, expired?: JudgementState['expired'] }

// A reason a result of the platform's own API names; the words of Decision 34.
const reasons = new Map([
  ['wrong-claim', 'wrong claim'],
  ['checked-elsewhere', 'checked elsewhere'],
  ['not-in-execute-path', 'not in the execute path'],
  ['not-controllable', 'not controllable'],
  ['mitigated', 'mitigated'],
])

/** What gives a finding each judgement: the bar of a selection and a finding's page say the same. */
export const judgementLabels = { true: 'True', 'not-exploitable': 'Not exploitable', false: 'False', undecided: 'Set undecided' } as const

/** The words of a reason, or the code itself of one a later version adds. */
export const reasonWords = (reason: string) => reasons.get(reason) ?? reason

/**
 * A judgement in the words of Decision 34: `undecided`, `true`, `false: wrong claim`,
 * `false: checked elsewhere (<n> location(s))`, `not exploitable: not in the execute path`, and
 * `undecided: not exploitable expired on <date>` for one that expired. A value or a reason a
 * later version adds is worded by its own code, never an error.
 */
export function judgementValueWords(judgement: Judgement): string {
  if (judgement.expired) {
    return `undecided: not exploitable expired on ${localDate(new Date(judgement.expired.on))}`
  }
  const { value, reason } = judgement
  if (value === 'not-exploitable') {
    return reason === undefined ? 'not exploitable' : `not exploitable: ${reasonWords(reason)}`
  }
  if (value === 'false' && reason === 'checked-elsewhere') {
    return `false: checked elsewhere (${plural(judgement.locations?.length ?? 0, 'location')})`
  }
  return reason === undefined ? value : `${value}: ${reasonWords(reason)}`
}

/** What holds on a finding, as a sentence beside its mark: `The finding is false: wrong claim.` */
export function holdsWords(judgement: JudgementState): string {
  return `The finding is ${judgementValueWords(judgement)}.`
}

/**
 * What a finding's `Triage` cell says: its judgement's words, and `, resolved` when its
 * lifecycle is resolved (`open` is not said).
 */
export function judgementWords(state: JudgementState, lifecycle: string): string {
  const words = judgementValueWords(state)
  return lifecycle === 'resolved' ? `${words}, resolved` : words
}

/** What a decision says, in the words of the finding page's `Decisions`: the judgement's, `resolved` or `reopened`, `suppressed` or `suppression lifted`. */
export function decisionWords(decision: Decision): string {
  if (decision.axis === 'lifecycle') {
    return decision.value === 'open' ? 'reopened' : decision.value
  }
  if (decision.axis === 'suppression') {
    return decision.value === 'none' ? 'suppression lifted' : decision.value
  }
  return judgementValueWords(decision)
}

/**
 * What a form or a dialog of one finding that stayed open says when it was decided meanwhile: that decision in the words of
 * the toasts and who made it, a person's name or `the rule`; what it says while the platform has named no decision; and what
 * its button reads once the decision is shown. None of it says that someone else decided: a decision names who made it by a
 * display name alone, and it may be the person's own, made in another tab or by a press whose answer was lost.
 */
export const decidedFirstWords = {
  theirs: (decision: Decision) => `Decided meanwhile: ${decisionWords(decision)}, by ${decision.deciderType === 'rule' ? 'the rule' : decision.decider.name}.`,
  kept: 'What you wrote is kept. Record it over that decision, or cancel.',
  unnamed: 'This finding was decided meanwhile.',
  record: 'Record it over that decision',
} as const

/** The legend over the reasons of both dialogs, and what pressing their button with none chosen says under them. */
export const reasonGroup = {
  legend: 'Reason',
  choose: 'Choose a reason.',
} as const

/** What the finding's `Why false?` dialog says (the design's 5.5), which the queue's batches use as well. */
export const whyFalse = {
  title: 'Why false?',
  reasons: [
    { value: 'wrong-claim', words: 'Wrong claim: the code does not do what the claim says' },
    { value: 'checked-elsewhere', words: 'Checked elsewhere: code the voters were not shown refutes it' },
  ],
  locations: { label: 'Where is that code?', help: 'One location a line: path:start-end, at most 16.', tooMany: 'At most 16 locations.' },
  note: 'Note (optional)',
  cancel: 'Cancel',
  record: 'Record false',
} as const

/** What the finding's `Why not exploitable?` dialog says (the design's 5.5), which the queue's batches use as well. */
export const whyNotExploitable = {
  title: 'Why not exploitable?',
  reasons: [
    { value: 'not-in-execute-path', words: 'Not in the execute path: the code is never run' },
    { value: 'not-controllable', words: 'Not controllable: no input an attacker controls reaches it' },
    { value: 'mitigated', words: 'Mitigated: something else in the system stops it' },
  ],
  note: 'Note (optional)',
  expires: (days: number) => `It expires after ${days} ${days === 1 ? 'day' : 'days'}, then reads undecided again.`,
  /** An admin's checkbox, for a finding's own decision: the judgement then holds until a person decides again. */
  never: 'Never expire',
  /** What the dialog's expiry line says while `never` is checked, in place of the days. */
  neverExpires: 'It never expires.',
  cancel: 'Cancel',
  record: 'Record not exploitable',
} as const
