<script setup lang="ts">
import type { Draft, Replaced, TriageAction } from '~/lib/decision'
import type { components } from '~/types/api'
import { Loader2Icon } from '@lucide/vue'
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import JudgementBadge from '~/components/JudgementBadge.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import WhyFalseDialog from '~/components/WhyFalseDialog.vue'
import WhyNotExploitableDialog from '~/components/WhyNotExploitableDialog.vue'
import { useDecide } from '~/composables/useDecide'
import { usePageToasts } from '~/composables/useToast'
import { draftOf, headDecision, replacedBy } from '~/lib/decision'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { triageLooks } from '~/lib/triage'
import { expiresOn, triageCard } from '~/lib/words/finding'
import { decisionWords } from '~/lib/words/judgement'
import { deniedWords } from '~/lib/words/problems'
import { undo } from '~/lib/words/projects'
import { conflictToast, recorded } from '~/lib/words/queue'

/**
 * The triage card of a finding's page (the design's 5.5): its judgement and its lifecycle, and the buttons that change
 * them, each a button a person presses. `Mark true`, `Set back to undecided` and `Resolve` or `Reopen` decide at once;
 * the two judgements that need a reason open their dialog. While a decision is recorded every button is busy (aria-disabled, which keeps the focus) and
 * the pressed one says `Recording…`. What was recorded is what the card says at once, and the page is told
 * (`decided`) to read what else it changed. A decision lost to one made first shows the one that won, which the
 * platform sent, with no second request. The toast names the decision and holds its `Undo`. A role that cannot decide
 * is told which can, in place of the buttons, and the buttons of an archived project, and of a finding that was merged into another, are not drawn.
 *
 * The page keys the card by the finding, so that a finding that is left takes its recording, its dialog and its answers
 * with it. Focus is never left on `body`: when the button that was pressed is replaced by another (`Mark true` by `Set back
 * to undecided`, `Resolve` by `Reopen`), by a conflict too, or the toast's `Undo` that was pressed is gone, it goes to the
 * button that stands there now.
 */
const props = defineProps<{
  finding: components['schemas']['FindingPage']
  /** The project the finding is of, fixed with the finding: a request never names the route's. */
  project: string
  /** The page has moved on to another finding while this one stays drawn: nothing here records or answers any more. */
  stale?: boolean
  canDecide: boolean
  role: string
  /** The project is archived: it reads as it was and takes no decision. */
  archived?: boolean
  /** The finding was merged into another, which answers for it: the card keeps what it held, and decides nothing. */
  merged?: boolean
}>()
const emit = defineEmits<{
  decided: [decision: components['schemas']['Decision']]
  /** A dialog was closed because the page moved on, and the focus it held is the page's to place. */
  abandoned: []
  /** The platform refused a decision because the finding was merged into another since the page read it: the page is stale, and reads the finding again. */
  merged: []
}>()

type Decision = components['schemas']['Decision']

/** What holds on the finding as the card shows it: the judgement and the lifecycle, and the decision of each axis. */
interface Held {
  judgement: components['schemas']['JudgementState']
  lifecycle: string
  judgementDecision?: Decision
  lifecycleDecision?: Decision
}

// The card's toasts are the finding's: they go when the page moves on to another finding or leaves, with their Undo.
const { say, fail, forget: forgetToasts } = usePageToasts()
const card = useTemplateRef<HTMLElement>('card')

function heldBy(finding: components['schemas']['FindingPage']): Held {
  return {
    judgement: finding.judgement,
    lifecycle: finding.lifecycle,
    judgementDecision: headDecision(finding.decisions, 'judgement'),
    lifecycleDecision: headDecision(finding.decisions, 'lifecycle'),
  }
}

const held = ref<Held>(heldBy(props.finding))
// When the card was shown, which a decision's time is counted from.
let shownAt = Date.now()
watch(() => props.finding, (finding) => {
  held.value = heldBy(finding)
  shownAt = Date.now()
})

const deciding = useDecide({
  project: () => props.project,
  finding: () => props.finding.number,
  shown: () => ({
    run: props.finding.occurrence.run.number,
    judgementDecision: held.value.judgementDecision?.id,
    lifecycleDecision: held.value.lifecycleDecision?.id,
    since: shownAt,
  }),
})

const dialog = ref<'' | 'false' | 'not-exploitable'>('')
// The action a dialog that closes with a decision was opened for: where the focus goes is the card's to say then.
let settling: TriageAction | undefined
// The button the dialog now open, or last open, belongs to.
let opened: TriageAction = 'false'

const busy = computed(() => deciding.recording.value !== '')
const buttons = computed<TriageAction[]>(() => [
  ...(['true', 'false', 'not-exploitable', 'undecided'] as const).filter(action => action !== held.value.judgement.value),
  held.value.lifecycle === 'resolved' ? 'reopen' : 'resolve',
])
const expires = computed(() => {
  const decision = held.value.judgementDecision
  return held.value.judgement.value === 'not-exploitable' && decision?.expiresAt !== undefined ? triageCard.expires(expiresOn(decision.expiresAt)) : ''
})
const denied = computed(() => deniedWords({ role: props.role, action: triageCard.action, can: rolesWith('decisions.write') }))

// What a decision made holds now on the card, whoever made it.
function apply(decision: Decision) {
  const { judgement, lifecycle, judgementDecision, lifecycleDecision } = held.value
  held.value = decision.axis === 'lifecycle'
    ? { judgement, lifecycle: decision.value === 'resolved' ? 'resolved' : 'open', judgementDecision, lifecycleDecision: decision }
    : { judgement: { value: decision.value as Held['judgement']['value'], ...(decision.reason === undefined ? {} : { reason: decision.reason }), ...(decision.locations === undefined ? {} : { locations: decision.locations }) }, lifecycle, judgementDecision: decision, lifecycleDecision }
}

// The button the pressed one gives way to: `Set back to undecided` for a judgement that now holds, `Mark true` when none does, the other of `Resolve` and `Reopen`.
function successor(action: TriageAction): TriageAction {
  if (action === 'resolve' || action === 'reopen') {
    return action === 'resolve' ? 'reopen' : 'resolve'
  }
  return held.value.judgement.value === 'undecided' ? 'true' : 'undecided'
}

// The focus goes to the button that was pressed while it is there (after an `Undo`), else to the one that took its place, else to the page.
async function settleFocus(action: TriageAction) {
  await nextTick()
  if (!focusLost()) {
    return
  }
  const find = (name: string) => card.value?.querySelector<HTMLElement>(`[data-action="${name}"]`)
  const target = find(action) ?? find(successor(action)) ?? card.value?.querySelector<HTMLElement>('button:not(:disabled)') ?? document.getElementById('main')
  target?.focus()
}

function closeDialog(action: TriageAction) {
  if (dialog.value === '') {
    void settleFocus(action)
    return
  }
  settling = action
  dialog.value = ''
}

// The page moved on to another finding: what is per-finding here ends. An open dialog closes (it is portalled out of the card,
// which is inert, so it would stay usable), and a refusal shown for it goes.
watch(() => props.stale, (now) => {
  if (now) {
    settling = undefined
    deciding.refusal.value = ''
    dialog.value = ''
    forgetToasts()
  }
})

// A dialog that closed with a decision names where the focus goes, its button being the one that may have gone.
function closeAutoFocus(event: Event) {
  if (props.stale) {
    // The card is inert and its buttons cannot take the focus: the page's walk places it.
    event.preventDefault()
    emit('abandoned')
  } else if (settling !== undefined) {
    event.preventDefault()
    const action = settling
    settling = undefined
    void settleFocus(action)
  } else {
    // A dialog that closed with nothing recorded gives the focus back to what held it before, which Safari never gave to the
    // button that opened it: when the focus is not on a control, it goes to that button.
    void settleFocus(opened)
  }
}

async function takeBack(made: Decision, replaced: Replaced | undefined, action: TriageAction) {
  if (props.stale) {
    return
  }
  const outcome = await deciding.undo(made, replaced, props.finding.occurrence.run.number)
  // The page moved on to another finding while the platform answered: the answer is no longer this card's to show.
  if (props.stale) {
    return
  }
  if (outcome.kind === 'recorded') {
    apply(outcome.decision)
    say(recorded(decisionWords(outcome.decision)))
    emit('decided', outcome.decision)
  } else if (outcome.kind === 'conflict') {
    fail(conflictToast)
    if (outcome.current !== undefined) {
      apply(outcome.current)
      emit('decided', outcome.current)
    }
  } else if (outcome.kind === 'refused') {
    fail(outcome.words)
  } else if (outcome.kind === 'busy') {
    fail(triageCard.notUndone)
  }
  if (outcome.kind !== 'busy' && outcome.kind !== 'left') {
    void settleFocus(action)
  }
}

async function record(action: TriageAction, draft: Draft) {
  if (props.stale) {
    return
  }
  const replaced = replacedBy(held.value, draft.axis)
  const outcome = await deciding.decide(action, draft)
  if (props.stale) {
    deciding.refusal.value = ''
    return
  }
  if (outcome.kind === 'recorded') {
    const { decision } = outcome
    apply(decision)
    say(recorded(decisionWords(decision)), { label: undo, run: () => void takeBack(decision, replaced, action) })
    emit('decided', decision)
    closeDialog(action)
  } else if (outcome.kind === 'conflict') {
    fail(conflictToast)
    if (outcome.current !== undefined) {
      apply(outcome.current)
      emit('decided', outcome.current)
    }
    closeDialog(action)
  } else if (outcome.kind === 'refused' && outcome.code === 'finding.merged') {
    // Nothing the person typed can be recorded here any more, so a dialog does not stay open to try again: the page reads the finding, and its banner takes the buttons' place.
    fail(outcome.words)
    emit('merged')
    closeDialog(action)
  } else if (outcome.kind === 'refused' && dialog.value === '') {
    // A refusal that no dialog is open to show under its field is a toast.
    fail(outcome.words)
    void settleFocus(action)
  }
}

function press(action: TriageAction) {
  if (props.stale) {
    return
  }
  const draft = draftOf(action)
  if (draft === undefined) {
    deciding.refusal.value = ''
    dialog.value = action as 'false' | 'not-exploitable'
    opened = action
  } else {
    void record(action, draft)
  }
}

function setDialog(kind: 'false' | 'not-exploitable', open: boolean) {
  dialog.value = open ? kind : dialog.value === kind ? '' : dialog.value
}
</script>

<template>
  <section id="triage" ref="card" aria-labelledby="triage-title" class="rounded-xl border bg-card p-5 text-card-foreground shadow-xs">
    <h2 id="triage-title" class="mb-4 text-sm/5 font-semibold">
      {{ triageCard.title }}
    </h2>
    <dl class="grid grid-cols-1 items-center gap-x-3 gap-y-0.5 text-sm sm:grid-cols-[6rem_minmax(0,1fr)] sm:gap-y-2.5 max-sm:[&>dd+dt]:mt-2.5">
      <dt class="text-muted-foreground">
        {{ triageCard.judgement }}
      </dt>
      <dd class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <!-- The lifecycle has its own line below: the badge's own `, resolved` would say it twice. -->
        <JudgementBadge :judgement="held.judgement" lifecycle="open" />
        <!-- The space is for a reader that reads the line whole: the flex gap is only for the eye. -->
        <span v-if="expires" class="text-muted-foreground">{{ ' ' }}{{ expires }}</span>
      </dd>
      <dt class="text-muted-foreground">
        {{ triageCard.lifecycle }}
      </dt>
      <dd>{{ held.lifecycle === 'resolved' ? triageCard.resolved : triageCard.open }}</dd>
    </dl>

    <p v-if="!canDecide && !archived && !merged" class="mt-4 text-sm">
      <ShownText :text="denied" />
    </p>
    <div v-else-if="canDecide && !archived && !merged" role="group" :aria-label="triageCard.title" class="mt-4 flex flex-wrap gap-2 xl:flex-col">
      <Button
        v-for="action in buttons"
        :key="action"
        type="button"
        variant="outline"
        :data-action="action"
        :busy="busy"
        class="xl:w-full xl:justify-start"
        @click="press(action)"
      >
        <Loader2Icon v-if="deciding.recording.value === action" class="animate-spin motion-reduce:animate-none" aria-hidden="true" />
        <component :is="triageLooks[action].icon" v-else :class="triageLooks[action].tone" aria-hidden="true" />
        {{ deciding.recording.value === action ? triageCard.recording : triageLooks[action].label }}
      </Button>
    </div>

    <WhyFalseDialog
      :open="dialog === 'false'"
      :busy="busy"
      :refusal="deciding.refusal.value"
      @update:open="setDialog('false', $event)"
      @record="record('false', $event)"
      @close-auto-focus="closeAutoFocus"
    />
    <WhyNotExploitableDialog
      :open="dialog === 'not-exploitable'"
      :busy="busy"
      :refusal="deciding.refusal.value"
      @update:open="setDialog('not-exploitable', $event)"
      @record="record('not-exploitable', $event)"
      @close-auto-focus="closeAutoFocus"
    />
  </section>
</template>
