<script setup lang="ts">
import type { DecidedFirst, Draft } from '~/lib/decision'
import ReasonDialog from '~/components/ReasonDialog.vue'
import { whyFalse } from '~/lib/words/judgement'

/**
 * The dialog that asks why a finding is false (the design's 5.5), for one finding of a list and, titled with how many findings
 * it decides, for a batch of the queue. See `ReasonDialog`.
 */
defineProps<{ project?: string, count?: number, busy?: boolean, refusal?: string, decidedFirst?: DecidedFirst }>()
const emit = defineEmits<{ record: [draft: Draft], closeAutoFocus: [event: Event] }>()
const open = defineModel<boolean>('open', { default: false })
</script>

<template>
  <ReasonDialog
    v-model:open="open"
    value="false"
    :words="whyFalse"
    :project="project"
    :count="count"
    :busy="busy"
    :refusal="refusal"
    :decided-first="decidedFirst"
    @record="emit('record', $event)"
    @close-auto-focus="emit('closeAutoFocus', $event)"
  />
</template>
