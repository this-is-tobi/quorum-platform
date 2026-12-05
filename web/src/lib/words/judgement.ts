import type { components } from '~/types/api'
import { plural } from './values'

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

const reasonWords = (reason: string) => reasons.get(reason) ?? reason

/**
 * A judgement in the words of Decision 34: `undecided`, `true`, `false: wrong claim`,
 * `false: checked elsewhere (<n> location(s))`, `not exploitable: not in the execute path`, and
 * `undecided: not exploitable expired on <date>` for one that expired. A value or a reason a
 * later version adds is worded by its own code, never an error.
 */
export function judgementValueWords(judgement: Judgement): string {
  if (judgement.expired) {
    return `undecided: not exploitable expired on ${new Date(judgement.expired.on).toISOString().slice(0, 10)}`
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

/**
 * What a finding's `Triage` cell says: its judgement's words, and `, resolved` when its
 * lifecycle is resolved (`open` is not said).
 */
export function judgementWords(state: JudgementState, lifecycle: string): string {
  const words = judgementValueWords(state)
  return lifecycle === 'resolved' ? `${words}, resolved` : words
}

/** What a decision says, in the words of the finding page's `Decisions`: the judgement's, `resolved` or `reopened`. */
export function decisionWords(decision: Decision): string {
  if (decision.axis === 'lifecycle') {
    return decision.value === 'open' ? 'reopened' : decision.value
  }
  return judgementValueWords(decision)
}
