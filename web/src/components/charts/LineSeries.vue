<script setup lang="ts">
import type { LinePoint } from './types'
import { computed, useTemplateRef } from 'vue'
import { shownText } from '~/lib/shown-text'
import ChartTooltip from './ChartTooltip.vue'
import { bandCentre, durationAxis, percent, yOf } from './scale'
import { useChartTip } from './useChartTip'
import { useShownLabels } from './useShownLabels'

/**
 * The two lines of the time to a first judgement (Decision 14): the median solid and the 90th percentile dashed, a
 * point of radius 4 for each week with a value, hollow where too few were judged. A line joins two neighbouring
 * weeks only when both have a value and neither is hollow; a week with no value draws nothing. A week's label is
 * drawn when the plot has room for it (`useShownLabels`), the first and the last week's where they fit.
 */
const props = defineProps<{
  points: LinePoint[]
  /** Writes a tick of the duration axis: its value in ms and the unit the axis is in. */
  yFormat: (ms: number, unit: 'm' | 'h' | 'd') => string
  plotHeight: number
}>()

const top = 8
const labelsRoom = 22

const chart = useChartTip()
const plot = useTemplateRef<SVGSVGElement>('plot')
const shown = useShownLabels(plot, () => props.points.map(point => shownText(point.label)))

const scale = computed(() => durationAxis(Math.max(0, ...props.points.flatMap(point => [point.median ?? 0, point.p90 ?? 0]))))
const bottom = computed(() => props.plotHeight - labelsRoom)
const px = (value: number) => Math.round(value * 100) / 100
const y = (value: number) => px(yOf(value, scale.value.max, top, bottom.value))
const ticks = computed(() => scale.value.ticks.map(tick => ({ tick, y: y(tick) })))

type Series = 'median' | 'p90'
const series: Series[] = ['p90', 'median']

const drawn = computed(() => props.points.map((point, index) => ({
  point,
  x: percent(bandCentre(index, props.points.length) / 100),
  band: percent(index / props.points.length),
  hidden: !shown.labels.value[index],
})))

const joins = computed(() => series.flatMap(name => props.points.slice(1).flatMap((point, index) => {
  const before = props.points[index]!
  const from = before[name]
  const to = point[name]
  if (from === undefined || to === undefined || before.hollow || point.hollow) {
    return []
  }
  return [{ name, key: `${name}-${before.key}-${point.key}`, x1: drawn.value[index]!.x, x2: drawn.value[index + 1]!.x, y1: y(from), y2: y(to) }]
})))

const dots = computed(() => drawn.value.flatMap(({ point, x }) => series.flatMap((name) => {
  const value = point[name]
  return value === undefined ? [] : [{ name, key: `${name}-${point.key}`, x, y: y(value), hollow: point.hollow }]
})))
</script>

<template>
  <div class="qp-cplot">
    <svg class="qp-chart-svg qp-yaxis" width="40" :height="plotHeight" aria-hidden="true">
      <text v-for="line in ticks" :key="line.tick" class="qp-tick" x="32" :y="line.y + 4" text-anchor="end">{{ shownText(yFormat(line.tick, scale.unit)) }}</text>
    </svg>
    <svg ref="plot" class="qp-chart-svg" width="100%" :height="plotHeight" aria-hidden="true">
      <line v-for="line in ticks" :key="line.tick" class="qp-grid" x1="0" x2="100%" :y1="line.y + 0.5" :y2="line.y + 0.5" />
      <line class="qp-axis" x1="0" x2="100%" :y1="bottom + 0.5" :y2="bottom + 0.5" />
      <line
        v-for="join in joins"
        :key="join.key"
        class="qp-line" :class="[`qp-${join.name}`]"
        :x1="join.x1"
        :x2="join.x2"
        :y1="join.y1"
        :y2="join.y2"
        :stroke-dasharray="join.name === 'p90' ? '5 4' : undefined"
      />
      <circle
        v-for="dot in dots"
        :key="dot.key"
        :class="dot.hollow ? ['qp-pt-hollow', `qp-${dot.name}`] : ['qp-pt', `qp-pt-${dot.name}`]"
        :cx="dot.x"
        :cy="dot.y"
        r="4"
      />
      <svg
        v-for="week in drawn"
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
      <text
        v-for="week in drawn"
        :key="week.point.key"
        class="qp-tick qp-label" :class="[week.hidden && 'qp-alt']"
        :x="week.x"
        :y="bottom + 20"
        text-anchor="middle"
      >{{ shownText(week.point.label) }}</text>
    </svg>
    <ChartTooltip :tip="chart.tip.value" :x="chart.x.value" :y="chart.y.value" @hold="chart.hold" @release="chart.leave" @dismiss="chart.dismiss" />
  </div>
</template>
