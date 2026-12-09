<script setup lang="ts">
import type { components } from '~/types/api'
import { SignalHigh, SignalLow, SignalMedium } from '@lucide/vue'
import { computed } from 'vue'
import { levelWords } from '~/lib/words/finding'

/**
 * A level as the queue and the finding page draw it (the design's 3.2): a signal icon in the text colour beside the word,
 * since a level is the panel's confidence and wears no severity colour; a finding the panel did not keep has none, and
 * reads a dash in secondary text.
 */
const props = defineProps<Pick<components['schemas']['FindingRow'], 'list' | 'level'>>()

const words = computed(() => levelWords(props))
const icon = computed(() => ({ high: SignalHigh, medium: SignalMedium, low: SignalLow })[words.value as 'high'])
</script>

<template>
  <span class="inline-flex items-center gap-1.5 whitespace-nowrap" :class="icon === undefined && 'text-muted-foreground'">
    <component :is="icon" v-if="icon" class="size-4" aria-hidden="true" />
    {{ words }}
  </span>
</template>
