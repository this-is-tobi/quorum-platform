<script setup lang="ts">
import type { Column, Mark } from './types'
import { TriangleAlert } from '@lucide/vue'
import { computed, useTemplateRef } from 'vue'
import { shownText } from '~/lib/shown-text'
import ChartTooltip from './ChartTooltip.vue'
import { axis, percent, yOf } from './scale'
import { useChartTip } from './useChartTip'
import { useMarkLink } from './useMarkLink'
import { useShownLabels } from './useShownLabels'

/**
 * The stacked columns (Decision 14): a y axis of `axis()` ticks with a grid line at each, a column on each band
 * with its pieces stacked bottom up, the label under it, and under the label the note and the alert icon of a
 * column that has them. Positions along x are percentages of the plot and along y pixels, so no mark is
 * placed by a measure. A column's hit rect is its whole band, so that a tap on a crowded phone never reaches a
 * neighbour's mark. A label, and a note under it, is drawn when the plot has room for it (`useShownLabels`), the first
 * and the last column's label where they fit.
 */
const props = defineProps<{ columns: Column[], yFormat: (value: number) => string, plotHeight: number }>()

const top = 8
const columnWidth = 12
// What lies under the axis: the labels alone, or the labels with the notes and the alert icons.
const labelsRoom = 22
const labelsAndNotesRoom = 60

const { hrefOf, follow } = useMarkLink()
const chart = useChartTip()
const plot = useTemplateRef<SVGSVGElement>('plot')
const shown = useShownLabels(plot, () => props.columns.map(column => shownText(column.label)), () => props.columns.map(column => column.note === undefined ? undefined : shownText(column.note)))

const scale = computed(() => axis(Math.max(0, ...props.columns.map(column => column.segments.reduce((sum, segment) => sum + segment.value, 0)))))
const bottom = computed(() => props.plotHeight - (props.columns.some(column => column.flag || column.note) ? labelsAndNotesRoom : labelsRoom))
const px = (value: number) => Math.round(value * 100) / 100
const gridLines = computed(() => scale.value.ticks.map(tick => ({ tick, y: px(yOf(tick, scale.value.max, top, bottom.value)) })))

const stacks = computed(() => props.columns.map((column, index) => {
  const live = column.segments.filter(segment => segment.value > 0)
  let below = 0
  return {
    column,
    x: percent(index / props.columns.length),
    width: percent(1 / props.columns.length),
    hidden: !shown.labels.value[index],
    noteHidden: !shown.notes.value[index],
    marks: live.map((segment, position) => {
      const low = yOf(below, scale.value.max, top, bottom.value)
      const high = yOf(below + segment.value, scale.value.max, top, bottom.value)
      below += segment.value
      return { segment, y: px(high), height: px(low - high), last: position === live.length - 1 }
    }),
  }
}))

const shape = (mark: Mark) => ['qp-m', `qp-m-${mark}`]
</script>

<template>
  <div class="qp-cplot">
    <svg class="qp-chart-svg qp-yaxis" width="40" :height="plotHeight" aria-hidden="true">
      <text v-for="line in gridLines" :key="line.tick" class="qp-tick" x="32" :y="line.y + 4" text-anchor="end">{{ shownText(yFormat(line.tick)) }}</text>
    </svg>
    <svg ref="plot" class="qp-chart-svg" width="100%" :height="plotHeight" aria-hidden="true">
      <line v-for="line in gridLines" :key="line.tick" class="qp-grid" x1="0" x2="100%" :y1="line.y + 0.5" :y2="line.y + 0.5" />
      <line class="qp-axis" x1="0" x2="100%" :y1="bottom + 0.5" :y2="bottom + 0.5" />
      <svg v-for="stack in stacks" :key="stack.column.key" class="qp-column" :x="stack.x" :width="stack.width" height="1" overflow="visible">
        <a
          v-for="mark in stack.marks"
          :key="mark.y"
          class="qp-mark"
          :href="hrefOf(mark.segment.to ?? stack.column.to)"
          tabindex="-1"
          @click="follow($event, mark.segment.to ?? stack.column.to)"
          @pointerenter="chart.show($event, mark.segment.tip)"
          @pointerleave="chart.leave"
        >
          <rect class="qp-hit" x="0" :y="mark.y" width="100%" :height="mark.height" />
          <svg x="50%" width="1" height="1" overflow="visible">
            <rect v-if="mark.last" :class="shape(mark.segment.mark)" :x="-columnWidth / 2" :y="px(mark.y + mark.height / 2)" :width="columnWidth" :height="px(mark.height / 2)" />
            <rect :class="shape(mark.segment.mark)" :x="-columnWidth / 2" :y="mark.y" :width="columnWidth" :height="mark.height" :rx="mark.last ? 4 : undefined" />
          </svg>
        </a>
        <svg x="50%" width="1" height="1" overflow="visible">
          <text class="qp-tick qp-label" :class="[stack.hidden && 'qp-alt']" x="0" :y="bottom + 18" text-anchor="middle">{{ shownText(stack.column.label) }}</text>
          <text v-if="stack.column.note" class="qp-tick qp-note" :class="[stack.noteHidden && 'qp-alt']" x="0" :y="bottom + 32" text-anchor="middle">{{ shownText(stack.column.note) }}</text>
          <TriangleAlert v-if="stack.column.flag === 'gap'" class="qp-icon" :size="14" :x="-7" :y="bottom + (stack.column.note ? 38 : 24)" />
        </svg>
      </svg>
    </svg>
    <ChartTooltip :tip="chart.tip.value" :x="chart.x.value" :y="chart.y.value" @hold="chart.hold" @release="chart.leave" @dismiss="chart.dismiss" />
  </div>
</template>
