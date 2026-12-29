<script setup lang="ts">
import type { LinePoint } from './types'
import { computed } from 'vue'
import { shownText } from '~/lib/shown-text'
import { thisWeek } from '~/lib/words/graphs'
import ChartTooltip from './ChartTooltip.vue'
import { bandCentre, logDurationAxis, percent } from './scale'
import { useChartTip } from './useChartTip'

/**
 * The time to a first judgement, a week a place along the axis (Decision 14): a dot at the week's median, hollow
 * where too few were judged, and a line from it up to the 90th percentile, the slowest tenth. The heights are on a
 * log axis, since a median of an hour and a slowest tenth of weeks are both to be told apart. The axis names its
 * first week and this one; the table holds every week.
 */
const props = defineProps<{ points: LinePoint[], plotHeight: number }>()

const top = 8
const labelRoom = 22

const chart = useChartTip()

const axis = computed(() => logDurationAxis(Math.max(0, ...props.points.flatMap(point => [point.median ?? 0, point.p90 ?? 0]))))
const bottom = computed(() => props.plotHeight - labelRoom)
const y = (ms: number) => Math.round(axis.value.y(ms, top, bottom.value) * 100) / 100
const lines = computed(() => axis.value.lines.map(line => ({ ...line, y: y(line.ms) })))

const weeks = computed(() => props.points.map((point, index) => ({
  point,
  x: percent(bandCentre(index, props.points.length) / 100),
  band: percent(index / props.points.length),
})))

const dots = computed(() => weeks.value.flatMap(({ point, x }) => point.median === undefined
  ? []
  : [{ key: point.key, x, y: y(point.median), top: point.p90 === undefined ? undefined : y(point.p90), hollow: point.hollow }]))

const first = computed(() => props.points.length > 1 ? props.points[0]?.label : undefined)
</script>

<template>
  <div class="grid grid-cols-[3.25rem_minmax(0,1fr)]">
    <svg class="qp-chart-svg qp-yaxis" width="52" :height="plotHeight" aria-hidden="true">
      <text v-for="line in lines" :key="line.ms" class="qp-tick" x="0" :y="line.y + 4">{{ shownText(line.label) }}</text>
    </svg>
    <svg class="qp-chart-svg" width="100%" :height="plotHeight" aria-hidden="true">
      <line v-for="line in lines" :key="line.ms" class="qp-grid" x1="0" x2="100%" :y1="line.y + 0.5" :y2="line.y + 0.5" />
      <template v-for="dot in dots" :key="dot.key">
        <line v-if="dot.top !== undefined && dot.top < dot.y" class="qp-reach" :x1="dot.x" :x2="dot.x" :y1="dot.y" :y2="dot.top" />
      </template>
      <circle v-for="dot in dots" :key="dot.key" :class="dot.hollow ? 'qp-week-hollow' : 'qp-week'" :cx="dot.x" :cy="dot.y" r="5" />
      <svg
        v-for="week in weeks"
        :key="week.point.key"
        class="qp-band"
        :x="week.band"
        :width="percent(1 / points.length)"
        :height="bottom"
        @pointerenter="chart.show($event, week.point.tip)"
        @pointerleave="chart.leave"
      >
        <rect class="qp-hit" width="100%" :height="bottom" />
      </svg>
      <text v-if="first !== undefined" class="qp-tick qp-label" x="0" :y="bottom + 18">{{ shownText(first) }}</text>
      <text v-if="points.length > 0" class="qp-tick qp-label" x="100%" :y="bottom + 18" text-anchor="end">{{ shownText(thisWeek) }}</text>
    </svg>
    <ChartTooltip :tip="chart.tip.value" :x="chart.x.value" :y="chart.y.value" @hold="chart.hold" @release="chart.leave" @dismiss="chart.dismiss" />
  </div>
</template>
