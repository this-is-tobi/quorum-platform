<script setup lang="ts">
import type { DecidedFirst, Draft } from '~/lib/decision'
import type { whyFalse, whyNotExploitable } from '~/lib/words/judgement'
import { computed, ref, useTemplateRef, watch } from 'vue'
import DecidedFirstNotice from '~/components/DecidedFirstNotice.vue'
import ReasonFields from '~/components/ReasonFields.vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { offersOver } from '~/lib/decision'
import { decidedFirstWords } from '~/lib/words/judgement'
import { batchTitle } from '~/lib/words/queue'

/**
 * The dialog of a judgement that needs its reason (the design's 5.5), which `WhyFalseDialog` and `WhyNotExploitableDialog`
 * word, over `ReasonFields`. The button that records is never disabled for want of a reason: pressed with none chosen it records
 * nothing and the fields say so. It records nothing and closes by itself on nothing: the page that asked records the decision,
 * and closes it once it is recorded, so that a refusal stays here, under its field. For a batch, `count` puts the findings it
 * decides in the title. Where the focus goes when it closes is the page's to say (`closeAutoFocus`) when what opened it is gone.
 */
const props = defineProps<{
  value: 'false' | 'not-exploitable'
  words: typeof whyFalse | typeof whyNotExploitable
  /** The finding's project, whose admin may choose that the decision never expires; none for a batch, which has no such choice. */
  project?: string
  /** How many findings a batch decides; none for a finding's own decision. */
  count?: number
  /** Whether a decision is being recorded: the dialog waits. */
  busy?: boolean
  /** Why the platform refused the decision, in its own words, to show under the field it is about. */
  refusal?: string
  /** What someone else decided first, of a finding's own decision: it stands over the button, which records over it. */
  decidedFirst?: DecidedFirst
}>()
const emit = defineEmits<{ record: [draft: Draft], closeAutoFocus: [event: Event] }>()
const open = defineModel<boolean>('open', { default: false })

const blank = (): Draft => ({ axis: 'judgement', value: props.value })
const draft = ref<Draft>(blank())
const fields = useTemplateRef<InstanceType<typeof ReasonFields>>('fields')

const title = computed(() => props.count === undefined ? props.words.title : batchTitle(props.words.title, props.count))

// Each time the dialog opens its fields begin again, with a draft of their own: a dialog opened again before it had closed keeps none of it.
const opening = ref(0)
watch(open, (now) => {
  if (now) {
    draft.value = blank()
    opening.value += 1
  }
})

function record() {
  if (props.busy) {
    return
  }
  const chosen = fields.value?.take()
  if (chosen !== undefined) {
    emit('record', chosen)
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent :aria-describedby="undefined" @close-auto-focus="emit('closeAutoFocus', $event)">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
      </DialogHeader>
      <form class="grid gap-4" @submit.prevent="record">
        <ReasonFields :key="opening" ref="fields" v-model="draft" :words="words" :project="project" :refusal="refusal" :batch="count !== undefined" />
        <DecidedFirstNotice v-if="decidedFirst" :first="decidedFirst" />
        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">
            {{ words.cancel }}
          </Button>
          <Button type="submit" :busy="busy" :disabled="fields?.tooMany">
            {{ offersOver(decidedFirst) ? decidedFirstWords.record : words.record }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
