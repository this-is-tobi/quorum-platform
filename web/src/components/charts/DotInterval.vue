<script setup lang="ts">
import type { DotRow } from './types'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { heldAxis } from '~/lib/words/charts'
import ChartTooltip from './ChartTooltip.vue'
import { percent } from './scale'
import { useChartTip } from './useChartTip'

/**
 * The dots with intervals (Decision 14), one row for each group: a dot at the share of the findings judged that
 * held, a whisker across the interval that share likely lies in, both in the text colour, and the words beside
 * them. The axis reads from none to all, never in percentages. A row with no interval draws no dot. A pointer over a
 * row reads its tip.
 */
const props = defineProps<{ rows: DotRow[] }>()

const gridAt = [0, 0.25, 0.5, 0.75, 1]
const chart = useChartTip()

const drawn = computed(() => props.rows.map(row => ({
  row,
  low: row.interval && percent(row.interval.low),
  high: row.interval && percent(row.interval.high),
  dot: row.interval && row.judged > 0 ? percent(row.held / row.judged) : undefined,
})))

const anchor = (index: number) => index === 0 ? 'start' : index === heldAxis.length - 1 ? 'end' : 'middle'
</script>

<template>
  <div class="qp-dirows">
    <div
      v-for="item in drawn"
      :key="item.row.key"
      class="qp-dirow"
      @pointerenter="item.row.tip && chart.show($event, item.row.tip)"
      @pointerleave="chart.leave"
    >
      <span class="qp-dirow-label"><ShownText :text="item.row.label" /></span>
      <svg class="qp-chart-svg" width="100%" height="32" aria-hidden="true">
        <line v-for="at in gridAt" :key="at" class="qp-grid" :x1="percent(at)" :x2="percent(at)" y1="4" y2="28" />
        <g v-if="item.low !== undefined && item.high !== undefined">
          <line class="qp-whisker" :x1="item.low" :x2="item.high" y1="16" y2="16" />
          <line class="qp-whisker" :x1="item.low" :x2="item.low" y1="11" y2="21" />
          <line class="qp-whisker" :x1="item.high" :x2="item.high" y1="11" y2="21" />
          <circle v-if="item.dot" class="qp-dot" :cx="item.dot" cy="16" r="6" />
        </g>
      </svg>
      <span class="qp-dirow-val" :class="[item.dot === undefined && 'text-muted-foreground']"><ShownText :text="item.row.text" /></span>
    </div>
    <div class="qp-dirow-axis" aria-hidden="true">
      <span />
      <svg class="qp-chart-svg" width="100%" height="20" aria-hidden="true">
        <text v-for="(word, index) in heldAxis" :key="word" class="qp-tick" :x="percent(index / (heldAxis.length - 1))" y="14" :text-anchor="anchor(index)">{{ word }}</text>
      </svg>
      <span />
    </div>
    <ChartTooltip :tip="chart.tip.value" :x="chart.x.value" :y="chart.y.value" @hold="chart.hold" @release="chart.leave" @dismiss="chart.dismiss" />
  </div>
</template>
