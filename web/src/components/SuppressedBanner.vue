<script setup lang="ts">
import type { Triage } from '~/composables/useTriage'
import { Loader2Icon } from '@lucide/vue'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { triageLooks } from '~/lib/triage'
import { suppressedWords, triageCard } from '~/lib/words/finding'

/**
 * The banner over the code of a suppressed finding: who took it out of the list, until when, and what ends it before then,
 * with the button that lifts it for a person who may. It draws nothing of a finding that is not suppressed.
 */
const props = defineProps<{ triage: Triage }>()

const words = computed(() => suppressedWords(props.triage.held.suppressionDecision))
</script>

<template>
  <div v-if="triage.held.suppression.value === 'suppressed'" data-slot="suppressed-banner" class="qp-sheet text-card-foreground mb-5 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 py-4 pr-[18px] pl-[26px]">
    <p class="min-w-0 flex-[1_1_380px]">
      <b><ShownText :text="words.lead" /></b>{{ ' ' }}<ShownText v-if="words.rest" :text="words.rest" />
    </p>
    <Button v-if="triage.may" type="button" variant="outline" data-action="lift" :busy="triage.busy" @click="triage.press('lift')">
      <Loader2Icon v-if="triage.recording === 'lift'" class="animate-spin motion-reduce:animate-none" aria-hidden="true" />
      {{ triage.recording === 'lift' ? triageCard.recording : triageLooks.lift.label }}
    </Button>
  </div>
</template>
