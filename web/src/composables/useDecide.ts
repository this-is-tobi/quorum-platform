import type { Draft, Shown } from '~/lib/decision'
import type { components } from '~/types/api'
import { computed, ref } from 'vue'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { decisionInput } from '~/lib/decision'
import { overlayOpen } from '~/lib/keys'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { judgementValueWords } from '~/lib/words/judgement'
import { deniedWords, problemTitle } from '~/lib/words/problems'

type Decision = components['schemas']['Decision']

/** What a page tells `useDecide` about the finding its keys act on. */
interface Target {
  project: () => string
  /** The finding's number, none while no finding is selected. */
  number: () => number | undefined
  /** What the person was shown of it: its run, the decisions that held each axis and since when. */
  shown: () => Shown | undefined
  /** The finding's lifecycle now, which `r` turns the other way. */
  lifecycle: () => string | undefined
  /** Called after a decision was recorded, and after a conflict, with the finding it was made on, so that the page shows what holds now. */
  done: (outcome: 'recorded' | 'conflict', finding: number) => Promise<void> | void
}

/** What the toast says of a decision: what was recorded and, but for an undecided judgement, the key that takes it back. */
function recordedWords(draft: Draft, data: Decision | undefined): string {
  if (data === undefined) {
    return 'Recorded.'
  }
  if (draft.axis === 'judgement') {
    return data.value === 'undecided' ? 'Recorded: undecided.' : `Recorded: ${judgementValueWords(data)}. u sets it back to undecided.`
  }
  return data.value === 'resolved' ? 'Recorded: resolved. r reopens it.' : 'Recorded: reopened. r resolves it.'
}

/** Which chooser is open: none, the reason of a false judgement, or of a not exploitable one. */
type Chooser = '' | 'false' | 'not-exploitable'

export type Deciding = ReturnType<typeof useDecide>

/**
 * The decisions of a person on the finding a page has selected (Decisions 33 and 34): one key each,
 * the choosers for the two judgements that need a reason, and the answers: a toast that says what was
 * recorded and how to undo it, or why the platform refused. A decision sends the run the person was
 * shown and the decision it replaces, so that two people deciding at once get a conflict, and the
 * loser is shown the winner's decision (PF61). A key acts only when no dialog or chooser is open, and a
 * decision made in a chooser is recorded on the finding it was opened for, in its project, with what was
 * shown of it then.
 */
export function useDecide(target: Target) {
  const { me, can } = useSession()
  const { say } = useToast()
  const chooser = ref<Chooser>('')
  const busy = ref(false)
  const refusal = ref('')
  // The finding a chooser was opened for, its project, and what was shown of it, which its decision keeps whatever is selected since.
  let opened: { project: string, finding: number | undefined, shown: Shown | undefined } | undefined

  const denied = computed(() => ({ role: me.value?.role ?? '', action: 'decide', can: rolesWith('decisions.write') }))
  const canDecide = computed(() => can('decisions.write'))

  async function decide(draft: Draft): Promise<void> {
    const pinned = chooser.value === '' ? undefined : opened
    const project = pinned ? pinned.project : target.project()
    const finding = pinned ? pinned.finding : target.number()
    const shown = pinned ? pinned.shown : target.shown()
    if (finding === undefined || shown === undefined || busy.value) {
      return
    }
    busy.value = true
    refusal.value = ''
    try {
      const { data } = await api.POST('/v1/projects/{project}/findings/{finding}/decisions', {
        params: { path: { project, finding } },
        body: decisionInput(draft, shown, Date.now()),
      })
      say(recordedWords(draft, data))
      chooser.value = ''
      await target.done('recorded', finding)
    } catch (error) {
      if (error instanceof ApiProblem && error.code === 'decision.conflict') {
        say('Someone else decided this finding since you opened it: the page now shows their decision.')
        chooser.value = ''
        await target.done('conflict', finding)
      } else {
        refusal.value = shownText(error instanceof ApiProblem ? problemTitle(error, denied.value) : `The decision did not reach the platform: ${error instanceof Error ? error.message : String(error)}. Try again.`)
        if (chooser.value === '') {
          say(refusal.value)
        }
      }
    } finally {
      busy.value = false
    }
  }

  // A key waits for an open dialog or chooser, whose keys are its own, and a viewer's says why it does nothing.
  function act(action: () => void): () => void {
    return () => {
      if (overlayOpen() || busy.value || target.number() === undefined) {
        return
      }
      if (!canDecide.value) {
        say(deniedWords(denied.value))
        return
      }
      action()
    }
  }

  /** Opens a chooser, or closes the one that is open with none, forgetting what the platform refused last. */
  function setChooser(kind: Chooser) {
    refusal.value = ''
    opened = kind === '' ? undefined : { project: target.project(), finding: target.number(), shown: target.shown() }
    chooser.value = kind
  }

  const keys = {
    t: act(() => void decide({ axis: 'judgement', value: 'true' })),
    f: act(() => setChooser('false')),
    n: act(() => setChooser('not-exploitable')),
    u: act(() => void decide({ axis: 'judgement', value: 'undecided' })),
    r: act(() => void decide({ axis: 'lifecycle', value: target.lifecycle() === 'resolved' ? 'open' : 'resolved' })),
  }

  return {
    /** The chooser that is open, if one is. */
    chooser,
    /** Whether a decision is being recorded. */
    busy,
    /** Why the platform refused the last decision, in its words, while a chooser is open. */
    refusal,
    /** Whether the person's role can decide. */
    canDecide,
    /** What a role that cannot decide is told, in place of the buttons. */
    deniedWords: computed(() => deniedWords(denied.value)),
    /** Opens a chooser or, with none, closes it. */
    setChooser,
    /** Records a decision. */
    decide,
    /** The keys of Decision 33 that decide, each held back while a dialog or a chooser is open. */
    keys,
  }
}
