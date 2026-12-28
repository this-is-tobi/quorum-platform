<script setup lang="ts">
import type { LegendEntry } from './types'
import StateMark from '~/components/marks/StateMark.vue'
import ShownText from '~/components/ShownText.vue'

/**
 * A legend (Decision 14): a key and the words, one entry for each mark. A judgement is keyed by the mark it wears
 * everywhere, and under forced colours, where the bars are told apart by pattern, by the swatch of its bars. The other
 * marks are swatches; the median is a solid line, the 90th percentile a dashed one and a week of too few judgements a
 * hollow point.
 */
defineProps<{ entries: LegendEntry[] }>()

const keys = { median: 'qp-key-line', p90: 'qp-key-dash', hollow: 'qp-key-hollow' } as const

const judgements = new Set<LegendEntry['mark']>(['undecided', 'true', 'not-exploitable', 'false'])

function swatch(mark: LegendEntry['mark']): string[] {
  return mark === 'median' || mark === 'p90' || mark === 'hollow' ? [keys[mark]] : ['qp-sw', `qp-sw-${mark}`]
}
</script>

<template>
  <ul class="qp-legend mb-3.5 flex flex-wrap gap-x-4 gap-y-1.5 text-xs/4 text-muted-foreground">
    <li v-for="entry in entries" :key="`${entry.mark}-${entry.label}`" class="inline-flex items-center gap-1.5">
      <StateMark v-if="judgements.has(entry.mark)" :judgement="entry.mark" :size="12" class="forced-colors:hidden" />
      <span :class="[swatch(entry.mark), judgements.has(entry.mark) && 'hidden forced-colors:inline-block']" aria-hidden="true" />
      <ShownText :text="entry.label" />
    </li>
  </ul>
</template>
