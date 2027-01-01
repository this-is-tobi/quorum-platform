import type { components } from '~/types/api'

type DecisionBatch = components['schemas']['DecisionBatch']
type DecisionBatchResult = components['schemas']['DecisionBatchResult']
type DecisionInput = components['schemas']['DecisionInput']
type Decision = components['schemas']['Decision']
type FindingPage = components['schemas']['FindingPage']
type FindingRow = components['schemas']['FindingRow']

/** What a finding's page tells of what holds now: its judgement and lifecycle, its decisions and its occurrence's run. */
export type Held = Pick<FindingPage, 'judgement' | 'lifecycle' | 'decisions'> & { occurrence: { run: Pick<FindingPage['occurrence']['run'], 'number'> } }

/** What a person decided, before the page adds what it knows: the axis, the value and what goes with it. */
export interface Draft {
  axis: 'judgement' | 'lifecycle' | 'suppression'
  value: string
  reason?: string
  /** The places of a checked elsewhere judgement. */
  locations?: string[]
  /** What lifts a suppression before its date; none for a suppression that holds until it. */
  recheck?: 'row' | 'file'
  /** An admin's not exploitable judgement that never expires, or suppression that never expires, which needs a re-check. */
  never?: boolean
  note?: string
}

/** What the person was shown when they decided: the occurrence's run, the decisions that held each axis, and when they were shown it. */
export interface Shown {
  run: number
  judgementDecision?: string
  lifecycleDecision?: string
  suppressionDecision?: string
  /** When the page or the row was shown, in milliseconds; none for a decision whose time says nothing, as one made from a queue. */
  since?: number
}

/**
 * A decision that came first, which a form or a dialog of one finding that stayed open says above its button: theirs, none
 * when the platform named none. The next press follows theirs and nothing else, since it is what the person was shown.
 */
export interface DecidedFirst {
  theirs?: Decision
  /** Whether it answers a press of the button, which then keeps the focus or is given it; a finding that was read again moves none. */
  pressed: boolean
  /** Set once the platform refused what followed theirs for good: theirs is still said, and nothing offers to record over it. */
  barred?: boolean
}

/** Whether the button offers to record over theirs: theirs is named, and the platform may still take what is sent. */
export function offersOver(first: DecidedFirst | null | undefined): boolean {
  return first?.theirs !== undefined && first.barred !== true
}

/**
 * What a form or a dialog says of theirs once a refusal that no other press gets past answered a press: `pressed` says whether
 * the press was its own button's, which then keeps the focus; another's moves no focus to it.
 */
export function withoutOffer(first: DecidedFirst | undefined, pressed: boolean): DecidedFirst | undefined {
  return first && { ...first, pressed, barred: true }
}

// The finding, its project or the person's right to decide it is gone.
const forGood = new Set(['authz.denied', 'project.archived', 'project.not-found', 'finding.not-found', 'finding.merged'])

/** Whether a refusal of this code says that the decision cannot be recorded, however often it is pressed. */
export function refusedForGood(code: string | undefined): boolean {
  return code !== undefined && forGood.has(code)
}

/**
 * The request of a decision (PF61): the draft, the run whose occurrence the person was shown, the
 * decision of the axis it replaces, so that a decision made at the same time by someone else
 * is a conflict and never a silent overwrite, and how long they took, never below zero.
 */
export function decisionInput(draft: Draft, shown: Shown, now: number): DecisionInput {
  const follows = { judgement: shown.judgementDecision, lifecycle: shown.lifecycleDecision, suppression: shown.suppressionDecision }[draft.axis]
  const note = draft.note?.trim()
  return {
    axis: draft.axis,
    value: draft.value,
    ...(draft.reason === undefined ? {} : { reason: draft.reason }),
    ...(draft.locations === undefined ? {} : { locations: draft.locations }),
    ...(draft.recheck === undefined ? {} : { recheck: draft.recheck }),
    ...(draft.never === true ? { never: true } : {}),
    ...(note === undefined || note === '' ? {} : { note }),
    ...(follows === undefined ? {} : { follows }),
    run: shown.run,
    ...(shown.since === undefined ? {} : { elapsedMs: Math.max(0, now - shown.since) }),
  }
}

/** The places a person typed, one a line, without blank lines or the white space around each. */
export function locationsOf(text: string): string[] {
  return text.split('\n').map(line => line.trim()).filter(line => line !== '')
}

/** The decision of an axis that no other follows: the one that holds it, none when nobody decided it. */
export function headDecision(decisions: Decision[], axis: Decision['axis']): Decision | undefined {
  return decisions.find(decision => decision.axis === axis && decision.supersededBy === undefined)
}

/** The id of the decision of an axis that holds it, which the next one follows. */
export function headOf(decisions: Decision[], axis: Decision['axis']): string | undefined {
  return headDecision(decisions, axis)?.id
}

/** What a person is shown by a finding's page: its occurrence's run, the decision of each axis, and since when. */
export function shownOf(held: Held, since: number): Shown {
  return { run: held.occurrence.run.number, judgementDecision: headOf(held.decisions, 'judgement'), lifecycleDecision: headOf(held.decisions, 'lifecycle'), suppressionDecision: headOf(held.decisions, 'suppression'), since }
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

/** What the queue's menus and its bulk bar offer to do to a finding, and what a finding's page adds: to suppress it and to lift its suppression. */
export type TriageAction = 'true' | 'false' | 'not-exploitable' | 'undecided' | 'resolve' | 'reopen' | 'suppress' | 'lift'

/** The decision an action records at once; none for `false`, `not-exploitable` and `suppress`, which ask their reason or their re-check first. */
export function draftOf(action: TriageAction): Draft | undefined {
  switch (action) {
    case 'true':
    case 'undecided':
      return { axis: 'judgement', value: action }
    case 'resolve':
      return { axis: 'lifecycle', value: 'resolved' }
    case 'reopen':
      return { axis: 'lifecycle', value: 'open' }
    case 'lift':
      return { axis: 'suppression', value: 'none' }
    default:
      return undefined
  }
}

/** The most findings a batch decides, which the platform allows. */
export const maxBatch = 100

/** The most characters a decision's note holds (the API's limit). */
export const maxNote = 2000

/** A finding as a queue across projects names it: its project and its number. */
export function itemKey(project: string, finding: number): string {
  return `${project}/${finding}`
}

/**
 * The request of a batch (Decision 20): the draft for each row, with the decision of the axis the row showed, which a
 * decision made since is a conflict against, and the run whose occurrence it showed. A row of a project's own queue
 * names no project, which the queue gives. A batch decides the judgement and the lifecycle alone, as the platform's does.
 */
export function batchInput(rows: FindingRow[], draft: Draft, project?: string): DecisionBatch {
  if (draft.axis === 'suppression') {
    throw new Error('a batch decides the judgement and the lifecycle, never a suppression')
  }
  const note = draft.note?.trim()
  return {
    axis: draft.axis,
    value: draft.value,
    ...(draft.reason === undefined ? {} : { reason: draft.reason }),
    ...(draft.locations === undefined ? {} : { locations: draft.locations }),
    ...(note === undefined || note === '' ? {} : { note }),
    items: rows.map((row) => {
      const slug = row.project?.slug ?? project
      if (slug === undefined) {
        throw new Error(`the finding #${row.number} has no project`)
      }
      const follows = draft.axis === 'judgement' ? row.judgementDecision : row.lifecycleDecision
      return { project: slug, finding: row.number, ...(follows === undefined ? {} : { follows }), run: row.run }
    }),
  }
}

/** The queue's row of a finding once a decision of an axis holds: what the decision says, and the decision the next one follows. */
export function rowWith(row: FindingRow, decision: Decision): FindingRow {
  if (decision.axis === 'lifecycle') {
    return { ...row, lifecycle: decision.value === 'resolved' ? 'resolved' : 'open', lifecycleDecision: decision.id }
  }
  const { reason, locations } = decision
  return {
    ...row,
    judgement: { value: decision.value as FindingRow['judgement']['value'], ...(reason === undefined ? {} : { reason }), ...(locations === undefined ? {} : { locations }) },
    judgementDecision: decision.id,
  }
}

/** What a decision replaces, which its undo records again: the value, and the reason and the places that go with it. */
export type Replaced = Pick<Decision, 'value' | 'reason' | 'locations'>

/** What a row of the queue or a finding's card holds of its two axes: the state of each, and the decision that put it there, if any. */
interface Holding {
  judgement: FindingRow['judgement']
  lifecycle: string
  judgementDecision?: unknown
  lifecycleDecision?: unknown
}

/** What the finding held on an axis, none when nobody decided the axis. */
export function replacedBy(held: Holding, axis: Decision['axis']): Replaced | undefined {
  if (axis === 'lifecycle') {
    return held.lifecycleDecision === undefined ? undefined : { value: held.lifecycle }
  }
  const { value, reason, locations } = held.judgement
  return held.judgementDecision === undefined ? undefined : { value, ...(reason === undefined ? {} : { reason }), ...(locations === undefined ? {} : { locations }) }
}

/**
 * The batches that undo a batch (Decision 20): for each group of recorded findings whose replaced decision had the same
 * value, reason and places, one batch that follows the new decisions and records that value, `undecided` (a lifecycle's
 * `open`) for a finding that had none. What was not recorded is left alone.
 */
export function undoBatches(result: DecisionBatchResult, replaced: Map<string, Replaced | undefined>): DecisionBatch[] {
  const groups = new Map<string, DecisionBatch>()
  for (const outcome of result.outcomes) {
    const { decision } = outcome
    // A batch records no suppression: there is nothing of one to take back.
    if (outcome.outcome !== 'recorded' || decision === undefined || decision.axis === 'suppression') {
      continue
    }
    const held = replaced.get(itemKey(outcome.project, outcome.finding))
    const value = held?.value ?? (decision.axis === 'judgement' ? 'undecided' : 'open')
    const reason = held?.reason
    const locations = held?.locations
    const key = JSON.stringify([decision.axis, value, reason, locations])
    const item = { project: outcome.project, finding: outcome.finding, follows: decision.id }
    const group = groups.get(key)
    if (group === undefined) {
      groups.set(key, {
        axis: decision.axis,
        value,
        ...(reason === undefined ? {} : { reason }),
        ...(locations === undefined ? {} : { locations }),
        items: [item],
      })
    } else {
      group.items?.push(item)
    }
  }
  return [...groups.values()]
}
