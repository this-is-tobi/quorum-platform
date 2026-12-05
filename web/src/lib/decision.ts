import type { components } from '~/types/api'

type DecisionInput = components['schemas']['DecisionInput']
type Decision = components['schemas']['Decision']
type FindingPage = components['schemas']['FindingPage']
type FindingRow = components['schemas']['FindingRow']

/** What a finding's page tells of what holds now: its judgement and lifecycle, its decisions and its occurrence's run. */
export type Held = Pick<FindingPage, 'judgement' | 'lifecycle' | 'decisions'> & { occurrence: { run: Pick<FindingPage['occurrence']['run'], 'number'> } }

/** What a person decided, before the page adds what it knows: the axis, the value and what goes with it. */
export interface Draft {
  axis: 'judgement' | 'lifecycle'
  value: string
  reason?: string
  /** The places of a checked elsewhere judgement. */
  locations?: string[]
  note?: string
}

/** What the person was shown when they decided: the occurrence's run, the decisions that held each axis, and when they were shown it. */
export interface Shown {
  run: number
  judgementDecision?: string
  lifecycleDecision?: string
  /** When the page or the row was shown, in milliseconds. */
  since: number
}

/**
 * The request of a decision (PF61): the draft, the run whose occurrence the person was shown, the
 * decision of the axis it replaces, so that a decision made at the same time by someone else
 * is a conflict and never a silent overwrite, and how long they took, never below zero.
 */
export function decisionInput(draft: Draft, shown: Shown, now: number): DecisionInput {
  const follows = draft.axis === 'judgement' ? shown.judgementDecision : shown.lifecycleDecision
  const note = draft.note?.trim()
  return {
    axis: draft.axis,
    value: draft.value,
    ...(draft.reason === undefined ? {} : { reason: draft.reason }),
    ...(draft.locations === undefined ? {} : { locations: draft.locations }),
    ...(note === undefined || note === '' ? {} : { note }),
    ...(follows === undefined ? {} : { follows }),
    run: shown.run,
    elapsedMs: Math.max(0, now - shown.since),
  }
}

/** The places a person typed, one a line, without blank lines or the white space around each. */
export function locationsOf(text: string): string[] {
  return text.split('\n').map(line => line.trim()).filter(line => line !== '')
}

/** The decision of an axis that no other follows: the one that holds it, none when nobody decided it. */
export function headOf(decisions: Decision[], axis: Decision['axis']): string | undefined {
  return decisions.find(decision => decision.axis === axis && decision.supersededBy === undefined)?.id
}

/** What a person is shown by a finding's page: its occurrence's run, the decision of each axis, and since when. */
export function shownOf(held: Held, since: number): Shown {
  return { run: held.occurrence.run.number, judgementDecision: headOf(held.decisions, 'judgement'), lifecycleDecision: headOf(held.decisions, 'lifecycle'), since }
}

/**
 * The queue's row of a finding as its page reads now, after a decision, or a conflict: the judgement and the
 * lifecycle that hold, the run its page shows and the decision of each axis, which the next decision follows
 * (PF61). An axis nobody decided has no decision to follow.
 */
export function rowAfter(row: FindingRow, held: Held): FindingRow {
  const { judgementDecision: _judgement, lifecycleDecision: _lifecycle, ...rest } = row
  const shown = shownOf(held, 0)
  return {
    ...rest,
    judgement: held.judgement,
    lifecycle: held.lifecycle,
    run: shown.run,
    ...(shown.judgementDecision === undefined ? {} : { judgementDecision: shown.judgementDecision }),
    ...(shown.lifecycleDecision === undefined ? {} : { lifecycleDecision: shown.lifecycleDecision }),
  }
}
