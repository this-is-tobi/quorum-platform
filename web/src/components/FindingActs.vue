<script setup lang="ts">
import type { Triage } from '~/composables/useTriage'
import type { TriageAction } from '~/lib/decision'
import { Loader2Icon } from '@lucide/vue'
import { computed } from 'vue'
import { Button } from '~/components/ui/button'
import { triageLooks } from '~/lib/triage'
import { triageCard, acts as words } from '~/lib/words/finding'

/**
 * What can be done to a finding besides judging it, under its facts: its judgement set back, when one holds, its lifecycle
 * and its suppression, each recorded at once but the last, which opens its dialog. The banner of a suppressed finding lifts it.
 * It is drawn whether or not this person may decide, the buttons only when they may, so that a dialog that is open has
 * somewhere to close from when that changes.
 */
const props = defineProps<{ triage: Triage }>()

const offered = computed<TriageAction[]>(() => [
  ...(props.triage.held.judgement.value === 'undecided' ? [] : ['undecided' as const]),
  props.triage.held.lifecycle === 'resolved' ? 'reopen' : 'resolve',
  ...(props.triage.held.suppression.value === 'suppressed' ? [] : ['suppress' as const]),
])
const labelOf = (action: TriageAction) => action === 'undecided' ? words.undecided : triageLooks[action].label
</script>

<template>
  <div v-if="triage.may" data-acts role="group" :aria-label="words.label" class="mt-4 flex flex-wrap gap-2">
    <Button
      v-for="action in offered"
      :key="action"
      type="button"
      variant="outline"
      size="sm"
      class="border-input hover:border-foreground"
      :data-action="action"
      :busy="triage.busy"
      @click="triage.press(action)"
    >
      <Loader2Icon v-if="triage.recording === action" class="animate-spin motion-reduce:animate-none" aria-hidden="true" />
      {{ triage.recording === action ? triageCard.recording : labelOf(action) }}
    </Button>
  </div>
  <component
    :is="triage.suppressDialog"
    v-if="triage.suppressDialog"
    :open="triage.suppressing"
    :project="triage.project"
    :number="triage.number"
    :busy="triage.busy"
    :refusal="triage.refusal"
    :decided-first="triage.suppressionDecidedFirst"
    @update:open="triage.setSuppressing"
    @record="triage.suppress"
    @close-auto-focus="triage.closeAutoFocus"
  />
</template>
