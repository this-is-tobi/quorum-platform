<script setup lang="ts">
import type { LabelValue } from '~/lib/words/labels'
import { ref, useId, watch } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { FieldLegend, FieldSet } from '~/components/ui/field'
import { Label } from '~/components/ui/label'
import { RadioGroup, RadioGroupItem } from '~/components/ui/radio-group'
import { labelWords } from '~/lib/words/labels'

/**
 * The question a person who labels a finding answers, before they see the verdict and once after: a choice of answers, the button that
 * sends it and the one that does not. None is chosen for them, so sending none says to choose. A refusal of the platform is shown
 * under the answers, which keep what was chosen.
 */
const props = defineProps<{
  question: string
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

function submit() {
  if (props.busy) {
    return
  }
  unchosen.value = chosen.value === undefined
  if (chosen.value !== undefined) {
    emit('send', chosen.value)
  }
}
</script>

<template>
  <form class="grid gap-4" @submit.prevent="submit">
    <FieldSet class="gap-3">
      <FieldLegend :id="`${id}-question`" variant="label" class="font-semibold">
        {{ question }}
      </FieldLegend>
      <slot />
      <RadioGroup v-model="chosen" required :aria-labelledby="`${id}-question`" class="gap-2" :aria-invalid="unchosen ? 'true' : undefined" :aria-describedby="unchosen || refusal ? `${id}-problem` : undefined">
        <Label v-for="answer in answers" :key="answer.value" :for="`${id}-${answer.value}`" class="hover:bg-muted/60 has-[[data-state=checked]]:border-foreground has-[[data-state=checked]]:bg-muted cursor-pointer items-start gap-2.5 rounded-lg border px-3 py-2.5 leading-5 font-normal transition-colors">
          <RadioGroupItem :id="`${id}-${answer.value}`" :value="answer.value" class="size-6" />
          <span class="pt-0.5">{{ answer.words }}</span>
        </Label>
      </RadioGroup>
      <p v-if="unchosen || refusal" :id="`${id}-problem`" role="alert" class="text-destructive text-sm">
        <ShownText :text="unchosen ? labelWords.choose : refusal" />
      </p>
    </FieldSet>
    <div class="flex flex-wrap gap-2">
      <Button type="submit" :busy="busy">
        {{ send }}
      </Button>
      <Button type="button" variant="outline" :busy="busy" @click="emit('leave')">
        {{ leave }}
      </Button>
    </div>
  </form>
</template>
