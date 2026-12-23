import type { Draft, Replaced, Shown, TriageAction } from '~/lib/decision'
import type { components } from '~/types/api'
import { getCurrentScope, onScopeDispose, ref } from 'vue'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { decisionInput } from '~/lib/decision'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { triageCard } from '~/lib/words/finding'
import { failureWords, problemTitle } from '~/lib/words/problems'

type Decision = components['schemas']['Decision']

/** What a finding's page tells `useDecide` about the finding it decides, read when a decision is made. */
interface Target {
  project: () => string
  finding: () => number
  /** What the person was shown of it: its run, the decision that held each axis and since when. */
  shown: () => Shown
}

/** What became of a decision: recorded, lost to a decision that came first (with the one that holds), refused (in the platform's words, and by its code when it gave one), or none because one is under way or the finding was left. */
export type Outcome
  = | { kind: 'recorded', decision: Decision }
    | { kind: 'conflict', current: Decision | undefined }
    | { kind: 'refused', words: string, code?: string }
    | { kind: 'busy' }
    | { kind: 'left' }

/**
 * The decisions of a person on the finding a page shows (the design's 5.5), made from its buttons: one at a time, the
 * pressed button's action named in `recording` for as long as the platform takes, so that the page disables every button
 * and the pressed one says `Recording…`. A decision sends the run the person was shown, the decision it replaces and how
 * long they took, so that two people deciding at once get a conflict (PF61), which answers with the decision that won,
 * and the loser is shown it. The sidebar's count is read again after each one. A finding the page has left (the scope
 * ends) is told no answer: nothing it records or refuses is the page's any more.
 */
export function useDecide(target: Target) {
  const { role } = useSession()
  const projects = useProjects()
  const recording = ref<TriageAction | 'undo' | ''>('')
  const refusal = ref('')
  let left = false
  if (getCurrentScope()) {
    onScopeDispose(() => {
      left = true
    })
  }

  async function post(action: TriageAction | 'undo', input: components['schemas']['DecisionInput']): Promise<Outcome> {
    if (left) {
      return { kind: 'left' }
    }
    if (recording.value !== '') {
      return { kind: 'busy' }
    }
    recording.value = action
    refusal.value = ''
    try {
      const { data } = await api.POST('/v1/projects/{project}/findings/{finding}/decisions', {
        params: { path: { project: target.project(), finding: target.finding() } },
        body: input,
      })
      if (data === undefined) {
        throw new Error('the platform answered the decision with nothing')
      }
      void projects.refresh()
      return left ? { kind: 'left' } : { kind: 'recorded', decision: data }
    } catch (error) {
      if (left) {
        return { kind: 'left' }
      }
      if (error instanceof ApiProblem && error.code === 'decision.conflict') {
        return { kind: 'conflict', current: error.current }
      }
      const denied = { role: role(target.project()), action: triageCard.action, can: rolesWith('decisions.write') }
      refusal.value = shownText(error instanceof ApiProblem ? problemTitle(error, denied) : failureWords('The decision did not reach the platform', error))
      return { kind: 'refused', words: refusal.value, ...(error instanceof ApiProblem ? { code: error.code } : {}) }
    } finally {
      recording.value = ''
    }
  }

  return {
    /** The action of the button pressed while its decision is being recorded, `undo` for a decision taken back; none otherwise. */
    recording,
    /** Why the platform refused the last decision, in its words, for the dialog that asked it to show under its field. */
    refusal,
    /** Records a decision, which `action` names for the button that asked. */
    decide: (action: TriageAction, draft: Draft) => post(action, decisionInput(draft, target.shown(), Date.now())),
    /** Takes a decision back by recording what it replaced (`undecided`, or `open`, for none), following it. It keeps no time. */
    undo: (made: Decision, replaced: Replaced | undefined, run: number) => {
      const value = replaced?.value ?? (made.axis === 'judgement' ? 'undecided' : 'open')
      const follows = made.axis === 'judgement' ? { judgementDecision: made.id } : { lifecycleDecision: made.id }
      const draft = { axis: made.axis, value, ...(replaced?.reason === undefined ? {} : { reason: replaced.reason }), ...(replaced?.locations === undefined ? {} : { locations: replaced.locations }) }
      return post('undo', decisionInput(draft, { run, ...follows }, 0))
    },
  }
}
