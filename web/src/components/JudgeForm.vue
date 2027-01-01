<script setup lang="ts">
import type ReasonFields from '~/components/ReasonFields.vue'
import type { Triage } from '~/composables/useTriage'
import type { Draft } from '~/lib/decision'
import { Loader2Icon } from '@lucide/vue'
import { computed, ref, useId, useTemplateRef, watch } from 'vue'
import DecidedFirstNotice from '~/components/DecidedFirstNotice.vue'
import StateMark from '~/components/marks/StateMark.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useNow } from '~/composables/useNow'
import { useOnDemand } from '~/composables/useOnDemand'
import { offersOver } from '~/lib/decision'
import { loadReasonFields } from '~/lib/reason-fields'
import { expiredVerdictWords, expiryWords, judgedBy, judgeWords, triageCard, verdictWords } from '~/lib/words/finding'
import { decidedFirstWords, whyFalse, whyNotExploitable } from '~/lib/words/judgement'

/**
 * What holds on a finding, under its claim, or the form that judges it. An undecided finding has the form: `True`,
 * `Not exploitable` and `False` as radios drawn as pills, the reasons of the last two under them, and one button that
 * records. The button is never disabled: pressed with nothing chosen it says so and the focus goes to the first choice. What
 * was chosen and typed stays when the platform refuses, the refusal under it, and when someone else decided first, theirs said
 * over the button, which then records over it (`Cancel` leaves theirs). The reasons are loaded when a judgement that
 * needs one is first chosen: most visits to a finding decide nothing, and the page's budget has no room for their code. A judged finding reads what holds, who judged it
 * and when, and `Judge it again` opens the form with nothing chosen. A role that cannot decide reads which can, in the
 * form's place.
 */
const props = defineProps<{
  triage: Triage
  may: boolean
  /** Why this person cannot decide; none when nothing keeps them, or when nothing about their role does. */
  denied?: string
}>()

type Choice = '' | 'true' | 'not-exploitable' | 'false'

const id = useId()
// The clock the judgement's time is counted from, which its words before it read too.
const now = useNow()
const held = computed(() => props.triage.held)
const undecided = computed(() => held.value.judgement.value === 'undecided')
const expired = computed(() => held.value.judgement.expired)
const open = computed(() => props.may && (undecided.value || props.triage.again || props.triage.formKept))
// A judgement that expired says so in its sentence: it needs no `Undecided` under it.
const verdict = computed(() => !open.value && (!undecided.value || expired.value === undefined))
const decision = computed(() => undecided.value ? undefined : held.value.judgementDecision)

const { loaded: reasons, error: reasonsError, slow: reasonsSlow, words: reasonsWords, ask: loadReasons } = useOnDemand(judgeWords.reasons, loadReasonFields)
const choice = ref<Choice>('')
const draft = ref<Draft>({ axis: 'judgement', value: '' })
const unchosen = ref(false)
const fields = useTemplateRef<InstanceType<typeof ReasonFields>>('fields')
const choices = useTemplateRef<HTMLElement>('choices')
watch(choice, (now) => {
  draft.value = { axis: 'judgement', value: now }
  unchosen.value = false
  props.triage.clearRefusal()
  props.triage.setChosen(now !== '')
  if (now === 'false' || now === 'not-exploitable') {
    void loadReasons()
  }
})
// A form that leaves takes what was chosen in it, so that it is opened again with nothing chosen.
watch(open, (now) => {
  if (!now) {
    choice.value = ''
    unchosen.value = false
  }
})

const recording = computed(() => ['true', 'not-exploitable', 'false'].includes(props.triage.recording))
const describedBy = computed(() => [unchosen.value ? `${id}-choose` : '', props.triage.formRefusal ? `${id}-refusal` : ''].filter(part => part !== '').join(' '))

function record() {
  if (props.triage.busy) {
    return
  }
  if (choice.value === '') {
    unchosen.value = true
    choices.value?.querySelector('input')?.focus()
  } else if (choice.value === 'true') {
    props.triage.judge({ axis: 'judgement', value: 'true' })
  } else if (!fields.value) {
    // The reasons are not there: a read that failed is made again, and one on its way is waited for.
    void loadReasons()
  } else {
    const taken = fields.value.take()
    if (taken !== undefined) {
      props.triage.judge(taken)
    }
  }
}

// What was chosen goes with a Cancel, whether or not the form goes: over a finding that was set back to undecided it stays.
function cancel() {
  choice.value = ''
  props.triage.cancelJudging()
}

// The `Reload` goes with the failure it stands under, and the focus it holds goes to the choice that asked for the reasons.
function reloadReasons() {
  choices.value?.querySelector<HTMLInputElement>('input:checked')?.focus()
  void loadReasons()
}
</script>

<template>
  <div>
    <p v-if="expired" class="text-foreground mt-4.5">
      {{ expiredVerdictWords(expired.on) }}
    </p>
    <form v-if="open" novalidate @submit.prevent="record">
      <fieldset ref="choices" class="mt-4.5 flex flex-wrap gap-2" :aria-describedby="describedBy || undefined">
        <legend class="sr-only">
          {{ judgeWords.legend }}
        </legend>
        <label
          v-for="(option, at) in judgeWords.choices"
          :key="option.value"
          class="border-input hover:border-foreground has-[:checked]:border-foreground has-[:checked]:bg-foreground has-[:checked]:text-card has-[:focus-visible]:outline-ring relative flex cursor-pointer items-center gap-2.25 rounded-full border-[1.5px] py-2.25 pr-4 pl-3 font-semibold has-[:checked]:[&_svg]:text-card forced-colors:has-[:checked]:bg-[Canvas] forced-colors:has-[:checked]:text-[CanvasText] forced-colors:has-[:checked]:[&_svg]:text-[CanvasText] has-[:focus-visible]:outline-3 has-[:focus-visible]:outline-offset-2 forced-colors:has-[:checked]:border-[Highlight]"
        >
          <input v-model="choice" type="radio" :name="`${id}-judgement`" :value="option.value" :data-action="at === 0 ? 'choose' : undefined" class="absolute inset-0 m-0 cursor-pointer appearance-none rounded-full opacity-0">
          <StateMark :judgement="option.value" :size="20" />
          {{ option.label }}
        </label>
      </fieldset>
      <p v-if="unchosen" :id="`${id}-choose`" role="alert" class="text-destructive mt-2 text-sm">
        {{ judgeWords.choose }}
      </p>
      <div v-if="choice === 'not-exploitable' || choice === 'false'" class="mt-4 grid max-w-140 gap-4">
        <component :is="reasons" v-if="reasons" :key="choice" ref="fields" v-model="draft" :words="choice === 'false' ? whyFalse : whyNotExploitable" :project="triage.project" />
        <ProblemNotice v-else-if="reasonsError" bare :message="reasonsWords" @reload="reloadReasons()" />
        <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
        <p v-else role="status" class="text-muted-foreground min-h-5 text-sm">
          <ShownText v-if="reasonsSlow" :text="reasonsWords" />
        </p>
      </div>
      <p v-if="triage.formRefusal" :id="`${id}-refusal`" role="alert" class="text-destructive mt-3 text-sm">
        <ShownText :text="triage.formRefusal" />
      </p>
      <DecidedFirstNotice v-if="triage.decidedFirst" :first="triage.decidedFirst" class="mt-4 max-w-140" />
      <p class="mt-5 flex flex-wrap gap-2">
        <Button type="submit" data-action="record" :busy="triage.busy">
          <Loader2Icon v-if="recording" class="animate-spin motion-reduce:animate-none" aria-hidden="true" />
          {{ recording ? triageCard.recording : offersOver(triage.decidedFirst) ? decidedFirstWords.record : judgeWords.record(choice) }}
        </Button>
        <Button v-if="triage.again || triage.decidedFirst" type="button" variant="outline" data-action="cancel" :busy="triage.busy" @click="cancel">
          {{ judgeWords.cancel }}
        </Button>
      </p>
    </form>
    <template v-else-if="verdict">
      <div data-verdict class="mt-5.5 grid grid-cols-[1.75rem_minmax(0,1fr)] gap-3.5 border-t pt-5">
        <StateMark :judgement="held.judgement.value" :size="28" />
        <div class="min-w-0">
          <p class="text-[1.1875rem]/[1.35] font-[640] font-stretch-[108%] text-pretty">
            {{ verdictWords(held.judgement) }}
          </p>
          <p v-if="decision" class="text-muted-foreground mt-0.5">
            <ShownText :text="judgedBy(decision.decider.name, decision.createdAt, now)" /><RelativeTime :at="decision.createdAt" :now="now" />.<template v-if="held.judgement.value === 'not-exploitable'">
              {{ ' ' }}{{ expiryWords(decision.expiresAt) }}
            </template>
          </p>
          <blockquote v-if="decision?.note" class="mt-3 max-w-[62ch] wrap-anywhere">
            <ShownText :text="decision.note" />
          </blockquote>
          <ul v-if="held.judgement.locations?.length" class="text-muted-foreground mt-2 font-mono text-sm wrap-anywhere">
            <li v-for="place in held.judgement.locations" :key="place">
              <ShownText :text="place" />
            </li>
          </ul>
        </div>
      </div>
      <p v-if="may" class="mt-5">
        <Button type="button" variant="outline" data-action="again" :busy="triage.busy" @click="triage.judgeAgain()">
          {{ judgeWords.again }}
        </Button>
      </p>
    </template>
    <p v-if="denied" class="mt-4.5">
      <ShownText :text="denied" />
    </p>
  </div>
</template>
