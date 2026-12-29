<script setup lang="ts">
import type { JudgedCounts } from '~/lib/seats'
import { computed } from 'vue'
import { judgementsOf } from '~/lib/seats'
import { countsWords } from '~/lib/words/seats'
import StateMark from './marks/StateMark.vue'

/**
 * A group's findings in a row, a mark each, by judgement: one image named by its counts, as the half circle is. It is
 * for a group small enough to have a mark a finding; past that the group is a `StateBar`.
 */
const props = defineProps<{ counts: JudgedCounts }>()

const seats = computed(() => judgementsOf(props.counts))
</script>

<template>
  <div v-if="seats.length > 0" role="img" :aria-label="countsWords(counts)" class="flex flex-wrap gap-1.25">
    <StateMark v-for="(judgement, at) in seats" :key="at" :judgement="judgement" :size="16" />
  </div>
</template>
