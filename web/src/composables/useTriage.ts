import type { EffectScope, ShallowRef } from 'vue'
import type { DecidedFirst, Draft, Replaced, TriageAction } from '~/lib/decision'
import type { components } from '~/types/api'
import { computed, effectScope, getCurrentScope, nextTick, onScopeDispose, reactive, ref, shallowRef, watch } from 'vue'
import { useDecide } from '~/composables/useDecide'
import { useOnDemandDialog } from '~/composables/useOnDemandDialog'
import { usePageToasts } from '~/composables/useToast'
import { draftOf, headDecision, refusedForGood, replacedBy, withoutOffer } from '~/lib/decision'
import { focusLost } from '~/lib/focus'
import { loadSuppressDialog } from '~/lib/suppress-dialog'
import { triageCard } from '~/lib/words/finding'
import { decisionWords } from '~/lib/words/judgement'
import { undo } from '~/lib/words/projects'
import { conflictToast, loadingWhat, recorded } from '~/lib/words/queue'

type Decision = components['schemas']['Decision']
type FindingPage = components['schemas']['FindingPage']

/** What a finding's page tells of the finding it decides, each read when it is needed, and what it is told back. */
export interface TriageSource {
  finding: () => FindingPage
  /** The project the finding is of, fixed with the finding: a request never names the route's. */
  project: () => string
  /** The page has moved on to another finding while this one stays drawn: nothing here records or answers any more. */
  stale: () => boolean
  /** Whether this person may decide this finding: their role can, the project is not archived and the finding was not merged. */
  may: () => boolean
  /** The page, which the focus is looked for in. */
  root: () => HTMLElement | null
  decided: (decision: Decision) => void
  /** The platform refused a decision because the finding was merged into another since the page read it: the page is stale, and reads the finding again. */
  merged: () => void
  /** A conflict named no decision: the page reads the finding again, which says what holds. */
  reread: () => void
  /** A dialog was closed because the page moved on, and the focus it held is the page's to place. */
  abandoned: () => void
}

/** What holds on the finding: the judgement, the lifecycle and the suppression, and the decision of each axis. */
interface Held {
  judgement: components['schemas']['JudgementState']
  lifecycle: string
  suppression: components['schemas']['SuppressionState']
  judgementDecision?: Decision
  lifecycleDecision?: Decision
  suppressionDecision?: Decision
}

function heldBy(finding: FindingPage): Held {
  return {
    judgement: finding.judgement,
    lifecycle: finding.lifecycle,
    suppression: finding.suppression,
    judgementDecision: headDecision(finding.decisions, 'judgement'),
    lifecycleDecision: headDecision(finding.decisions, 'lifecycle'),
    suppressionDecision: headDecision(finding.decisions, 'suppression'),
  }
}

function triageOf(source: TriageSource) {
  // The toasts are the finding's: they go when the page moves on to another finding or leaves, with their Undo.
  const { say, fail, partly, dismiss: dismissToast, forget: forgetToasts } = usePageToasts()

  const held = ref<Held>(heldBy(source.finding()))
  // When the finding was shown, which a decision's time is counted from.
  let shownAt = Date.now()

  const suppressing = ref(false)
  // What someone else decided first, under what the person chose in the form or in the suppression's dialog: it stays open and says
  // theirs.
  const formFirst = shallowRef<DecidedFirst>()
  const dialogFirst = shallowRef<DecidedFirst>()
  // Whether the form holds a choice, which a judgement made meanwhile does not take away, and whether the form's decision is on its
  // way, whose answer says what became of it.
  let chosen = false
  const sending = ref(false)
  // The decision the suppression's dialog follows: the one that held when it opened, or the one it has shown as made first since.
  let suppressionShown: string | undefined
  // The judgement a decision follows: over one made first, the one that was shown, never one that only holds.
  const judgementFollowed = () => formFirst.value?.theirs?.id ?? held.value.judgementDecision?.id
  const deciding = useDecide({
    project: source.project,
    finding: () => source.finding().number,
    shown: () => ({
      run: source.finding().occurrence.run.number,
      judgementDecision: judgementFollowed(),
      lifecycleDecision: held.value.lifecycleDecision?.id,
      suppressionDecision: suppressing.value ? suppressionShown : held.value.suppressionDecision?.id,
      since: shownAt,
    }),
  })

  // The person asked to judge again a finding that already has a judgement, so the form stands where the verdict was.
  const again = ref(false)
  // Why the platform refused what the form sent, which stays under the form with what was chosen.
  const formRefusal = ref('')
  // The action a dialog that closes with a decision was opened for: where the focus goes is named then.
  let settling: TriageAction | undefined
  // The dialog is loaded when a suppression is first asked for, and stays after it: most visits to a finding decide nothing that
  // needs a re-check, and the page's budget has no room for its code. It is drawn closed first and then opened, so that a first ask
  // opens it as every later ask does.
  const suppressDialog = useOnDemandDialog(loadingWhat.dialog, loadSuppressDialog, { fail, partly, dismiss: dismissToast })

  // What a decision made holds now, whoever made it.
  function apply(decision: Decision) {
    const before = held.value
    if (decision.axis === 'lifecycle') {
      held.value = { ...before, lifecycle: decision.value === 'resolved' ? 'resolved' : 'open', lifecycleDecision: decision }
    } else if (decision.axis === 'suppression') {
      held.value = { ...before, suppression: { value: decision.value === 'suppressed' ? 'suppressed' : 'none' }, suppressionDecision: decision }
    } else {
      held.value = { ...before, judgement: { value: decision.value as Held['judgement']['value'], ...(decision.reason === undefined ? {} : { reason: decision.reason }), ...(decision.locations === undefined ? {} : { locations: decision.locations }) }, judgementDecision: decision }
    }
  }

  // A decision of this person's: a judgement answers the form that asked for one, and what was said over it.
  function recordedHere(decision: Decision) {
    apply(decision)
    if (decision.axis === 'judgement') {
      again.value = false
      formRefusal.value = ''
      formFirst.value = undefined
    }
  }

  // Another judgement holds than the one the page showed: a form that holds a choice stays and says theirs, one that holds none
  // closes, so that who made it is read before anything is recorded over it.
  function judgedMeanwhile(theirs: Decision | undefined) {
    formRefusal.value = ''
    if (chosen) {
      formFirst.value = { theirs, pressed: false }
    } else {
      again.value = false
    }
  }

  function dialogShows(theirs: Decision | undefined, pressed = false) {
    suppressionShown = theirs?.id ?? suppressionShown
    dialogFirst.value = { theirs, pressed }
  }

  // Someone decided first what the form or the dialog asked, and what was typed is still there: it stays and says theirs. A
  // conflict that names no decision reads the finding again, which says what holds.
  function keep(theirs: Decision | undefined, fromForm: boolean) {
    if (theirs === undefined) {
      source.reread()
    } else {
      apply(theirs)
      source.decided(theirs)
    }
    if (fromForm) {
      formFirst.value = { theirs, pressed: true }
    } else {
      dialogShows(theirs, true)
    }
  }

  // Where a judgement is made from: `Judge it again` for one that holds, the first choice of the form when none does.
  const judging = () => held.value.judgement.value === 'undecided' ? 'choose' : 'again'

  // What stands where the pressed control was: `judging` for a judgement, the other of `Resolve` and `Reopen`, the other of
  // `Suppress` and the banner's `Lift`.
  function successor(action: TriageAction): string {
    if (action === 'resolve' || action === 'reopen') {
      return action === 'resolve' ? 'reopen' : 'resolve'
    }
    if (action === 'suppress' || action === 'lift') {
      return action === 'suppress' ? 'lift' : 'suppress'
    }
    return judging()
  }

  const find = (name: string) => source.root()?.querySelector<HTMLElement>(`[data-action="${name}"]`)

  // The focus goes to the control that was pressed while it is there (after an `Undo`), else to the one that took its place, else to the claim.
  async function settleFocus(action: TriageAction) {
    await nextTick()
    if (!focusLost()) {
      return
    }
    const target = find(action) ?? find(successor(action)) ?? source.root()?.querySelector<HTMLElement>('#f-claim') ?? document.getElementById('main')
    target?.focus()
  }

  // The finding read again. Another judgement made meanwhile closes the form `Judge it again` opened, so that who made it is
  // read before anything is recorded over it.
  watch(source.finding, (finding) => {
    const before = held.value.judgementDecision?.id
    const inForm = find('record')?.closest('form')?.contains(document.activeElement) === true
    held.value = heldBy(finding)
    shownAt = Date.now()
    if (held.value.judgementDecision?.id !== before && !sending.value) {
      judgedMeanwhile(held.value.judgementDecision)
      if (inForm) {
        void nextTick(() => {
          if (focusLost()) {
            find(judging())?.focus()
          }
        })
      }
    }
    // A dialog that already says someone decided first says the newest it knows of; one that does not follows what it opened on,
    // so that its press meets a conflict.
    const suppression = held.value.suppressionDecision
    if (suppressing.value && dialogFirst.value !== undefined && deciding.recording.value !== 'suppress' && suppression?.id !== suppressionShown) {
      dialogShows(suppression)
    }
  })

  function closeDialog(action: TriageAction) {
    if (!suppressing.value) {
      void settleFocus(action)
      return
    }
    settling = action
    suppressing.value = false
  }

  // The page moved on to another finding: what is per-finding here ends. An open dialog closes (it is portalled out of the page's
  // part that is inert, so it would stay usable), and a refusal shown for it goes.
  watch(source.stale, (now) => {
    if (now) {
      suppressDialog.cancel()
      settling = undefined
      deciding.refusal.value = ''
      formRefusal.value = ''
      formFirst.value = undefined
      dialogFirst.value = undefined
      suppressing.value = false
      forgetToasts()
    }
  })

  // The acts go from a finding this person may no longer decide, and their dialog, which stands outside them, goes too.
  watch(source.may, (may) => {
    if (!may) {
      suppressDialog.cancel()
      deciding.refusal.value = ''
      formFirst.value = undefined
      dialogFirst.value = undefined
      suppressing.value = false
    }
  })

  // A dialog that closed with a decision names where the focus goes, its button being the one that may have gone.
  function closeAutoFocus(event: Event) {
    if (source.stale()) {
      // The buttons are inert and cannot take the focus: the page's walk places it.
      event.preventDefault()
      source.abandoned()
    } else if (settling !== undefined) {
      event.preventDefault()
      const action = settling
      settling = undefined
      void settleFocus(action)
    } else {
      // A dialog that closed with nothing recorded gives the focus back to what held it before, which Safari never gave to the
      // button that opened it: when the focus is not on a control, it goes to that button.
      void settleFocus('suppress')
    }
  }

  // A decision lost to one made first, which holds nothing the person typed: a toast says so, and the page shows theirs. Where the
  // form holds a choice over that judgement, the form says it above its button, and no toast says that the page shows theirs.
  function saidFirst(theirs: Decision | undefined) {
    if (theirs?.axis !== 'judgement' || !chosen) {
      fail(conflictToast)
    }
    if (theirs === undefined) {
      return
    }
    apply(theirs)
    if (theirs.axis === 'judgement') {
      judgedMeanwhile(theirs)
    }
    source.decided(theirs)
  }

  async function takeBack(made: Decision, replaced: Replaced | undefined, action: TriageAction) {
    if (source.stale()) {
      return
    }
    const outcome = await deciding.undo(made, replaced, source.finding().occurrence.run.number)
    // The page moved on to another finding while the platform answered: the answer is no longer this finding's to show.
    if (source.stale()) {
      return
    }
    if (outcome.kind === 'recorded') {
      recordedHere(outcome.decision)
      say(recorded(decisionWords(outcome.decision)))
      source.decided(outcome.decision)
    } else if (outcome.kind === 'conflict') {
      saidFirst(outcome.current)
    } else if (outcome.kind === 'refused') {
      fail(outcome.words)
    } else if (outcome.kind === 'busy') {
      fail(triageCard.notUndone)
    }
    if (outcome.kind !== 'busy' && outcome.kind !== 'left') {
      void settleFocus(action)
    }
  }

  async function record(action: TriageAction, draft: Draft, fromForm = false) {
    if (source.stale()) {
      return
    }
    const replaced = draft.axis === 'suppression' ? undefined : replacedBy(held.value, draft.axis)
    const followed = judgementFollowed()
    formRefusal.value = ''
    if (fromForm) {
      sending.value = true
    }
    const outcome = await deciding.decide(action, draft)
    if (fromForm) {
      sending.value = false
    }
    if (source.stale()) {
      deciding.refusal.value = ''
      return
    }
    if (outcome.kind === 'refused') {
      // A judgement read while the form's decision was on its way was left to its answer, which says nothing of it: it is said
      // now, or the next press would follow it unread.
      if (fromForm && held.value.judgementDecision?.id !== followed) {
        judgedMeanwhile(held.value.judgementDecision)
      }
      if (refusedForGood(outcome.code)) {
        formFirst.value = withoutOffer(formFirst.value, fromForm)
        dialogFirst.value = withoutOffer(dialogFirst.value, action === 'suppress')
      }
    }
    if (outcome.kind === 'recorded') {
      const { decision } = outcome
      recordedHere(decision)
      say(recorded(decisionWords(decision)), draft.axis === 'suppression' ? undefined : { label: undo, run: () => void takeBack(decision, replaced, action) })
      source.decided(decision)
      closeDialog(action)
    } else if (outcome.kind === 'conflict' && (fromForm || (action === 'suppress' && suppressing.value))) {
      keep(outcome.current, fromForm)
    } else if (outcome.kind === 'conflict') {
      saidFirst(outcome.current)
      closeDialog(action)
    } else if (outcome.kind === 'refused' && outcome.code === 'finding.merged') {
      // Nothing the person typed can be recorded here any more, so neither the form nor a dialog stays to try again: the page reads the finding, and its banner takes their place.
      fail(outcome.words)
      source.merged()
      closeDialog(action)
    } else if (outcome.kind === 'refused' && fromForm) {
      formRefusal.value = outcome.words
    } else if (outcome.kind === 'refused' && !suppressing.value) {
      // A refusal that neither a form nor a dialog is there to show is a toast.
      fail(outcome.words)
      void settleFocus(action)
    }
  }

  function press(action: TriageAction) {
    if (source.stale()) {
      return
    }
    if (action === 'suppress') {
      void suppressDialog.ask(() => {
        deciding.refusal.value = ''
        dialogFirst.value = undefined
        suppressionShown = held.value.suppressionDecision?.id
        suppressing.value = true
      }, () => void settleFocus('suppress'))
      return
    }
    const draft = draftOf(action)
    if (draft !== undefined) {
      void record(action, draft)
    }
  }

  return reactive({
    project: computed(source.project),
    number: computed(() => source.finding().number),
    may: computed(source.may),
    held,
    /** The action whose decision is being recorded, `undo` for one taken back; none otherwise. */
    recording: deciding.recording,
    busy: computed(() => deciding.recording.value !== ''),
    again,
    formRefusal,
    /** Whether the form stays whatever holds now: its decision is on its way, or someone else decided first. */
    formKept: computed(() => sending.value || formFirst.value !== undefined),
    /** What the form says of a decision made first. */
    decidedFirst: formFirst,
    /** Whether a judgement is chosen in the form, which a judgement made meanwhile then does not close. */
    setChosen(value: boolean) {
      chosen = value
    },
    /** Records the judgement the form holds. */
    judge(draft: Draft) {
      void record(draft.value as TriageAction, draft, true)
    },
    /** Opens the form over a judgement that holds, the focus on its first choice. */
    judgeAgain() {
      again.value = true
      void nextTick(() => find('choose')?.focus())
    },
    /** Closes the form over a judgement that holds, which is theirs after a conflict; nothing is recorded. */
    cancelJudging() {
      again.value = false
      formFirst.value = undefined
      formRefusal.value = ''
      void nextTick(() => find(judging())?.focus())
    },
    /** What was refused is no longer what the form holds. */
    clearRefusal() {
      formRefusal.value = ''
    },
    press,
    /** The suppress dialog, once it was read. */
    suppressDialog: suppressDialog.loaded,
    suppressing,
    /** What the suppression's dialog says of a decision made first. */
    suppressionDecidedFirst: dialogFirst,
    refusal: deciding.refusal,
    setSuppressing(open: boolean) {
      suppressing.value = open
    },
    suppress(draft: Draft) {
      void record('suppress', draft)
    },
    closeAutoFocus,
  })
}

export type Triage = ReturnType<typeof triageOf>

/**
 * What a finding's page does to its finding, made once for each finding so that the form, the quiet acts and the banner of a
 * suppression record one decision at a time between them, whichever asked. None while no finding is shown. A finding that is left
 * takes its recording, its dialog, its toasts and its answers with it.
 *
 * `True`, `Not exploitable` and `False` are recorded from the form (`judge`); `Set undecided`, `Resolve` or `Reopen` and the
 * lifting of a suppression at once (`press`); `Suppress` opens its dialog, which is loaded when it is first asked for. While a
 * decision is recorded every button is busy (aria-disabled, which keeps the focus) and the pressed one says `Recording…`. What was
 * recorded is what the page says at once, and the page is told (`decided`) to read what else it changed. A decision lost to one
 * made first shows the one that won, which the platform sent, with no second request. Where it was asked in the form or in the
 * suppression's dialog, what was typed stays there, with theirs said above the button, whose next press records over theirs and
 * over nothing the person was not shown; an act, which holds nothing typed, says so in a toast. The finding read again with another
 * judgement does the same to a form that holds a choice, and so does the end of a press that failed, for a judgement read while it
 * was out. After a refusal that no press gets past, theirs is still said and nothing offers to record over it. The toast names the
 * decision and holds its `Undo`; a suppression has none, its banner being its way back. A refusal of the form stays under it; one of another act is a
 * toast. The words of a load that takes 300 ms and of one that failed are a toast, with a `Reload` for the failure
 * (`useOnDemandDialog`).
 *
 * Focus is never left on `body`: when the control that was pressed is replaced by another (`Resolve` by `Reopen`, the form by the
 * verdict), by a conflict too, or the toast's `Undo` that was pressed is gone, it goes to what stands there now.
 */
export function useTriage(key: () => string | undefined, source: TriageSource): ShallowRef<Triage | undefined> {
  const made = shallowRef<Triage>()
  let scope: EffectScope | undefined
  watch(key, (now) => {
    scope?.stop()
    scope = now === undefined ? undefined : effectScope()
    made.value = scope?.run(() => triageOf(source))
  }, { immediate: true })
  if (getCurrentScope()) {
    onScopeDispose(() => scope?.stop())
  }
  return made
}
