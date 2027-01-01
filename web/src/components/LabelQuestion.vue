<script setup lang="ts">
import type { LabelValue } from '~/lib/words/labels'
import { ref, useId, watch } from 'vue'
import ChoiceRow from '~/components/ChoiceRow.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { RadioGroup } from '~/components/ui/radio-group'
import { labelWords } from '~/lib/words/labels'

/**
 * The question a person who labels a finding answers, before they see the verdict and once after: a choice of answers, the button that
 * sends it and the one that does not. None is chosen for them, so sending none says to choose and moves the focus to the first
 * choice, which the focus alone does not choose, as a finding's page does. A refusal of the platform is shown under the answers,
 * which keep what was chosen. The slot stands between the question and its answers, `after` under the buttons.
 */
const props = defineProps<{
  question: string
  /** The question names the answers for a screen reader alone, the claim over them being what a person reads. */
  unseen?: boolean
  answers: ReadonlyArray<{ value: LabelValue, words: string }>
  /** The button that sends the answer, and the one that leaves without. */
  send: string
  leave: string
  busy: boolean
  refusal: string
}>()
const emit = defineEmits<{ send: [answer: LabelValue], leave: [] }>()

const id = useId()
const chosen = ref<LabelValue>()
const unchosen = ref(false)
watch(chosen, () => {
  unchosen.value = false
})

function choose(next: unknown) {
  const offered = props.answers.find(answer => answer.value === next)
  if (offered !== undefined) {
    chosen.value = offered.value
  }
}

function submit() {
  if (props.busy) {
    return
  }
  unchosen.value = chosen.value === undefined
  if (chosen.value === undefined) {
    document.getElementById(`${id}-${props.answers[0]!.value}`)?.focus()
  } else {
    emit('send', chosen.value)
  }
}
</script>

<template>
  <form class="mt-4.5" @submit.prevent="submit">
    <fieldset>
      <legend :id="`${id}-question`" :class="unseen ? 'sr-only' : 'font-semibold'">
        {{ question }}
      </legend>
      <slot />
      <RadioGroup :model-value="chosen" required :aria-labelledby="`${id}-question`" class="max-w-140 gap-2" :class="!unseen && 'mt-3'" :aria-invalid="unchosen ? 'true' : undefined" :aria-describedby="unchosen || refusal ? `${id}-problem` : undefined" @update:model-value="choose">
        <ChoiceRow v-for="answer in answers" :id="`${id}-${answer.value}`" :key="answer.value" :value="answer.value">
          {{ answer.words }}
        </ChoiceRow>
      </RadioGroup>
      <p v-if="unchosen || refusal" :id="`${id}-problem`" role="alert" class="text-destructive mt-2 text-sm">
        <ShownText :text="unchosen ? labelWords.choose : refusal" />
      </p>
    </fieldset>
    <div class="mt-4.5 flex flex-wrap gap-2.5">
      <Button type="submit" :busy="busy">
        {{ send }}
      </Button>
      <Button type="button" variant="outline" :busy="busy" @click="emit('leave')">
        {{ leave }}
      </Button>
    </div>
    <slot name="after" />
  </form>
</template>
