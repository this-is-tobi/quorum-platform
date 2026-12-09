import type { Draft, Replaced } from '~/lib/decision'
import type { components } from '~/types/api'
import { ref } from 'vue'
import { api } from '~/lib/api'
import { decisionInput } from '~/lib/decision'

type FindingRow = components['schemas']['FindingRow']
type Decision = components['schemas']['Decision']
type DecisionInput = components['schemas']['DecisionInput']

/**
 * A decision on one finding of the queue, made from its row's menu (PF61): what the row showed is the run it sends and the
 * decision of the axis it follows, so that a decision made at the same time by someone else is a conflict (409), thrown
 * for the page to word. A decision made from a queue keeps no time. `project` is a project's queue's own, which a row of
 * that queue does not carry; a row across projects names its own.
 */
export function useRowDecide(project: () => string | undefined = () => undefined) {
  const recording = ref(false)

  async function post(row: FindingRow, input: DecisionInput, named?: string): Promise<Decision> {
    const slug = named ?? row.project?.slug ?? project()
    if (slug === undefined) {
      throw new Error(`the finding #${row.number} has no project`)
    }
    recording.value = true
    try {
      const { data } = await api.POST('/v1/projects/{project}/findings/{finding}/decisions', {
        params: { path: { project: slug, finding: row.number } },
        body: input,
      })
      if (data === undefined) {
        throw new Error('the platform answered the decision with nothing')
      }
      return data
    } finally {
      recording.value = false
    }
  }

  return {
    /** Whether a decision is being recorded. */
    recording,
    decide: (row: FindingRow, choice: Draft) => post(row, decisionInput(choice, { run: row.run, judgementDecision: row.judgementDecision, lifecycleDecision: row.lifecycleDecision }, 0)),
    /** Takes a decision back by recording what it replaced (`undecided`, or `open`, for none), following it. `project` is the one the decision was made in, which the address may no longer name. */
    undo: (row: FindingRow, made: Decision, replaced: Replaced | undefined, project: string) => {
      const value = replaced?.value ?? (made.axis === 'judgement' ? 'undecided' : 'open')
      const follows = { run: row.run, ...(made.axis === 'judgement' ? { judgementDecision: made.id } : { lifecycleDecision: made.id }) }
      return post(row, decisionInput({ axis: made.axis, value, ...(replaced?.reason === undefined ? {} : { reason: replaced.reason }), ...(replaced?.locations === undefined ? {} : { locations: replaced.locations }) }, follows, 0), project)
    },
  }
}
