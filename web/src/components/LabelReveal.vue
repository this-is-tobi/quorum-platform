<script setup lang="ts">
import type { Draft } from '~/lib/decision'
import type { LabelValue } from '~/lib/words/labels'
import type { components } from '~/types/api'
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { RouterLink } from 'vue-router'
import LabelQuestion from '~/components/LabelQuestion.vue'
import StateMark from '~/components/marks/StateMark.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useDecide } from '~/composables/useDecide'
import { useOnDemandDialog } from '~/composables/useOnDemandDialog'
import { usePageToasts } from '~/composables/useToast'
import { draftOf } from '~/lib/decision'
import { focusLost } from '~/lib/focus'
import { loadReasonDialogs } from '~/lib/reason-dialogs'
import { decisionWords, holdsWords } from '~/lib/words/judgement'
import { labelWords, verdictWords } from '~/lib/words/labels'
import { conflictToast, loadingWhat, recorded } from '~/lib/words/queue'

/**
 * What a person is shown under the claim once their answer is kept, in the question's place: what they said beside what the panel did,
 * and what holds the finding's judgement. The panel's votes stand beside the code, where the page draws them. They may change their mind
 * once (`change`, which the page sends), and record what they say as the judgement, which an answer never is by itself: `true` at once,
 * the two others through the dialog that asks for their reason, loaded when it is first asked for. The decision is of the run whose claim
 * they read, and follows the judgement shown here (`held`, which the page reads too, for the colour of its rules), so that one made since
 * by someone else is a conflict, which shows theirs. The page makes the card anew for each finding.
 */
const props = defineProps<{
  project: string
  /** The answer as the platform kept it, the revised one once there is one. */
  answer: components['schemas']['LabelAnswer']
  /** What the person said, first and then after. */
  said: readonly LabelValue[]
  busy: boolean
  refusal: string
}>()
const emit = defineEmits<{ change: [answer: LabelValue], next: [], forget: [] }>()
const held = defineModel<Pick<components['schemas']['LabelAnswer'], 'judgement' | 'judgementDecision'>>('held', { required: true })

const toasts = usePageToasts()
const card = useTemplateRef<HTMLElement>('card')
const sentence = useTemplateRef<HTMLElement>('sentence')

const now = computed(() => props.said.at(-1)!)

// The sentence takes the focus as the card is drawn and again once a change is kept: the form that held it is gone.
const changing = ref(false)
watch([sentence, () => props.answer], async () => {
  changing.value = false
  await nextTick()
  sentence.value?.focus({ preventScroll: true })
}, { flush: 'post' })

const others = computed(() => labelWords.answers.filter(answer => answer.value !== props.said[0]))

const control = (name: string) => card.value?.querySelector<HTMLElement>(`[data-action="${name}"]`)

async function change() {
  emit('forget')
  changing.value = true
  await nextTick()
  card.value?.querySelector<HTMLElement>('form [role="radio"]')?.focus()
}

async function keep() {
  changing.value = false
  await nextTick()
  control('change')?.focus()
}

const deciding = useDecide({
  project: () => props.project,
  finding: () => props.answer.number,
  shown: () => ({ run: props.answer.run, judgementDecision: held.value.judgementDecision }),
})
const recording = computed(() => deciding.recording.value !== '')
const mayRecord = computed(() => now.value !== 'unsure' && now.value !== held.value.judgement.value)

const reasonDialogs = useOnDemandDialog(loadingWhat.dialog, loadReasonDialogs, toasts)
const dialog = ref<'' | 'false' | 'not-exploitable'>('')

async function placeFocus() {
  await nextTick()
  if (focusLost()) {
    (control('record') ?? control('next'))?.focus()
  }
}

async function record(draft: Draft) {
  const outcome = await deciding.decide(draft.value as 'true' | 'false' | 'not-exploitable', draft)
  const made = outcome.kind === 'recorded' ? outcome.decision : outcome.kind === 'conflict' ? outcome.current : undefined
  if (made !== undefined) {
    const { value, reason, locations } = made
    held.value = {
      judgement: { value: value as typeof held.value.judgement.value, ...(reason === undefined ? {} : { reason }), ...(locations === undefined ? {} : { locations }) },
      judgementDecision: made.id,
    }
  }
  if (outcome.kind === 'recorded') {
    toasts.say(recorded(decisionWords(outcome.decision)))
  } else if (outcome.kind === 'conflict') {
    toasts.fail(conflictToast)
  } else if (outcome.kind === 'refused' && dialog.value === '') {
    toasts.fail(outcome.words)
  }
  // A refusal under an open dialog is shown in it, and what was typed stays.
  if (outcome.kind === 'recorded' || outcome.kind === 'conflict') {
    dialog.value = ''
  }
  void placeFocus()
}

function ask() {
  const action = now.value
  if (action === 'unsure') {
    return
  }
  const draft = draftOf(action)
  if (draft !== undefined) {
    void record(draft)
    return
  }
  void reasonDialogs.ask(() => {
    deciding.refusal.value = ''
    dialog.value = action === 'false' ? 'false' : 'not-exploitable'
  }, () => void placeFocus())
}

// The button that opened the dialog may be gone once it closes: the focus then goes to the next one.
function closeAutoFocus(event: Event) {
  event.preventDefault()
  void placeFocus()
}
</script>

<template>
  <div ref="card">
    <h3 id="label-verdict" ref="sentence" tabindex="-1" class="mt-[18px] text-[19px]/[1.35] font-[640] font-stretch-[108%] text-pretty">
      {{ verdictWords(said, answer.verdict) }}
    </h3>
    <div class="mt-2.5 flex flex-wrap items-center gap-x-[18px] gap-y-1">
      <p class="flex items-center gap-2">
        <StateMark :judgement="held.judgement.value" />
        {{ holdsWords(held.judgement) }}
      </p>
      <RouterLink :to="{ name: 'finding', params: { project, finding: answer.number } }" class="text-link inline-flex min-h-6 items-center font-semibold underline underline-offset-3">
        <ShownText :text="labelWords.open(answer.number)" />
      </RouterLink>
    </div>

    <LabelQuestion
      v-if="changing"
      :question="labelWords.changeQuestion"
      :answers="others"
      :send="labelWords.changeIt"
      :leave="labelWords.cancel"
      :busy="busy"
      :refusal="refusal"
      @send="emit('change', $event)"
      @leave="keep"
    >
      <p class="text-muted-foreground mt-1 text-sm">
        {{ labelWords.changeNote }}
      </p>
    </LabelQuestion>
    <div v-else class="mt-[18px] flex flex-wrap gap-2.5">
      <Button type="button" data-action="next" :busy="busy" @click="emit('next')">
        {{ labelWords.next }}
      </Button>
      <Button v-if="mayRecord" type="button" variant="outline" data-action="record" :busy="recording" @click="ask">
        {{ labelWords.record }}
      </Button>
      <Button v-if="said.length === 1" type="button" variant="outline" data-action="change" :busy="recording" @click="change">
        {{ labelWords.change }}
      </Button>
    </div>

    <template v-if="reasonDialogs.loaded.value">
      <component
        :is="reasonDialogs.loaded.value.whyFalse"
        :open="dialog === 'false'"
        :project="project"
        :busy="recording"
        :refusal="deciding.refusal.value"
        @update:open="dialog = $event ? 'false' : ''"
        @record="record"
        @close-auto-focus="closeAutoFocus"
      />
      <component
        :is="reasonDialogs.loaded.value.whyNotExploitable"
        :open="dialog === 'not-exploitable'"
        :project="project"
        :busy="recording"
        :refusal="deciding.refusal.value"
        @update:open="dialog = $event ? 'not-exploitable' : ''"
        @record="record"
        @close-auto-focus="closeAutoFocus"
      />
    </template>
  </div>
</template>
