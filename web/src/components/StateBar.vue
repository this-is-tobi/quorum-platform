<script setup lang="ts">
import type { JudgedCounts } from '~/lib/seats'
import { computed } from 'vue'
import { judged } from '~/lib/seats'
import { countWords } from '~/lib/words/seats'

/**
 * A group's findings as one bar, as wide as its total over `max`: a piece for each judgement in the paint of the charts'
 * keys, so they differ by pattern as well as colour, forced colours included (`charts.css`). It is one image with the
 * name given, and nothing in it takes the focus. With nothing to show it draws nothing.
 */
const props = defineProps<{ counts: JudgedCounts, max: number, label: string }>()

const pieces = computed(() => judged
  .filter(judgement => props.counts[judgement] > 0)
  .map(judgement => ({ judgement, findings: props.counts[judgement], title: countWords(judgement, props.counts[judgement]) })))

const width = computed(() => {
  const total = pieces.value.reduce((sum, piece) => sum + piece.findings, 0)
  return `${props.max > 0 ? Math.min(total / props.max, 1) * 100 : 0}%`
})
</script>

<template>
  <div v-if="pieces.length > 0" role="img" :aria-label="label" class="qp-state-bar" :style="{ width }">
    <span v-for="piece in pieces" :key="piece.judgement" class="qp-sw" :class="`qp-sw-${piece.judgement}`" :style="{ flexGrow: piece.findings }" :title="piece.title" />
  </div>
</template>
