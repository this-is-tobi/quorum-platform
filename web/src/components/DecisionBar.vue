<script setup lang="ts">
import type { Deciding } from '~/composables/useDecide'
import type { Draft } from '~/lib/decision'
import Chooser from '~/components/Chooser.vue'
import { Button } from '~/components/ui/button'

/**
 * The actions of Decision 33 as buttons, the keys' twins, for the finding selected: `t` true, `f`
 * false and `n` not exploitable, which open their choosers, `u` undecided and `r` resolve or reopen.
 * A person whose role cannot decide is told which roles can, in their place.
 */
const props = defineProps<{
  deciding: Deciding
  /** Whether a finding is selected for the buttons to act on. */
  enabled: boolean
  /** Whether the finding is resolved, which turns `r` into reopen. */
  resolved: boolean
  /** Where the focus goes when a chooser closes, in place of its button. */
  restoreFocus?: () => void
}>()

function setChooser(kind: 'false' | 'not-exploitable', open: boolean) {
  props.deciding.setChooser(open ? kind : '')
}

function choose(draft: Draft) {
  void props.deciding.decide(draft)
}
</script>

<template>
  <p v-if="!props.deciding.canDecide.value" class="text-sm">
    {{ props.deciding.deniedWords.value }}
  </p>
  <div v-else role="group" aria-label="Decide" class="flex flex-wrap gap-2">
    <Button variant="outline" :disabled="!props.enabled" aria-keyshortcuts="t" @click="props.deciding.keys.t()">
      t&nbsp;true
    </Button>
    <Chooser
      kind="false"
      :open="props.deciding.chooser.value === 'false'"
      :busy="props.deciding.busy.value"
      :refusal="props.deciding.refusal.value"
      :disabled="!props.enabled"
      :restore-focus="props.restoreFocus"
      @update:open="setChooser('false', $event)"
      @choose="choose"
    />
    <Chooser
      kind="not-exploitable"
      :open="props.deciding.chooser.value === 'not-exploitable'"
      :busy="props.deciding.busy.value"
      :refusal="props.deciding.refusal.value"
      :disabled="!props.enabled"
      :restore-focus="props.restoreFocus"
      @update:open="setChooser('not-exploitable', $event)"
      @choose="choose"
    />
    <Button variant="outline" :disabled="!props.enabled" aria-keyshortcuts="u" @click="props.deciding.keys.u()">
      u&nbsp;undecided
    </Button>
    <Button variant="outline" :disabled="!props.enabled" aria-keyshortcuts="r" @click="props.deciding.keys.r()">
      r&nbsp;{{ props.resolved ? 'reopen' : 'resolve' }}
    </Button>
  </div>
</template>
