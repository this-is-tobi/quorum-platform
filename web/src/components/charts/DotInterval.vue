<script setup lang="ts">
import type { DotRow } from './types'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { heldAxis } from '~/lib/words/charts'
import ChartTooltip from './ChartTooltip.vue'
import { percent } from './scale'
import { useChartTip } from './useChartTip'

/**
 * The dots with intervals (Decision 14), one row for each group: the words, then the range from never to always, with
 * a band where the share that held likely lies and a dot at the share that did, never in percentages. A row with no
 * interval draws neither. A pointer over a row reads its tip.
 */
const props = defineProps<{ rows: DotRow[] }>()

const chart = useChartTip()

const drawn = computed(() => props.rows.map(row => ({
  row,
  low: row.interval && percent(row.interval.low),
  high: row.interval && percent(row.interval.high),
  dot: row.interval && row.judged > 0 ? percent(row.held / row.judged) : undefined,
})))
</script>

<template>
  <div>
    <div
      v-for="item in drawn"
      :key="item.row.key"
      class="qp-dirow mb-3 flex flex-wrap items-baseline justify-between gap-x-3 text-sm"
      @pointerenter="item.row.tip && chart.show($event, item.row.tip)"
      @pointerleave="chart.leave"
    >
      <span class="qp-dirow-label min-w-0 wrap-anywhere"><ShownText :text="item.row.label" /></span>
      <span class="qp-dirow-val ml-auto" :class="[item.dot === undefined && 'text-muted-foreground']"><ShownText :text="item.row.text" /></span>
      <!-- The dot of a share of none or all lies half past the end of its range: the room beside the range takes it. -->
      <span class="block w-full px-2">
        <svg class="qp-chart-svg" width="100%" height="16" aria-hidden="true">
          <line class="qp-grid" x1="0%" x2="100%" y1="8" y2="8" />
          <template v-if="item.low !== undefined && item.high !== undefined">
            <line class="qp-band-likely" :x1="item.low" :x2="item.high" y1="8" y2="8" />
            <circle v-if="item.dot" class="qp-dot" :cx="item.dot" cy="8" r="7" />
          </template>
        </svg>
      </span>
    </div>
    <div class="qp-dirow-axis flex justify-between px-2 text-sm text-muted-foreground" aria-hidden="true">
      <span v-for="end in heldAxis" :key="end">{{ end }}</span>
    </div>
    <ChartTooltip :tip="chart.tip.value" :x="chart.x.value" :y="chart.y.value" @hold="chart.hold" @release="chart.leave" @dismiss="chart.dismiss" />
  </div>
</template>
