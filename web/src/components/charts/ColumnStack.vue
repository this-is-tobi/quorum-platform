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
 * and the last column's label where they fit. Two charts that share their x axis are told so: the first is `unlabelled`,
 * and takes the `scale` its parent drew (a duration's axis, not a count's). A column with nothing to draw may say
 * why in a word written up the plot (`absent`). A piece too small to be seen is drawn `least` pixels high where that
 * is given, and those above it stand on it.
 */
const props = defineProps<{ columns: Column[], yFormat: (value: number) => string, plotHeight: number, scale?: { max: number, ticks: number[] }, unlabelled?: boolean, least?: number }>()

const top = 8
const columnWidth = 12
// What lies under the axis: the labels alone, or the labels with the notes and the alert icons.
const labelsRoom = 22
const labelsAndNotesRoom = 60
const unlabelledRoom = 4
// The word of an absent column stands this far above the axis, and this far right of the centre of its band.
const absentLift = 4
const absentShift = 4

const { hrefOf, follow } = useMarkLink()
const chart = useChartTip()
const plot = useTemplateRef<SVGSVGElement>('plot')
const shown = useShownLabels(plot, () => props.columns.map(column => shownText(column.label)), () => props.columns.map(column => column.note === undefined ? undefined : shownText(column.note)))

const scale = computed(() => props.scale ?? axis(Math.max(0, ...props.columns.map(column => column.segments.reduce((sum, segment) => sum + segment.value, 0)))))
const bottom = computed(() => props.plotHeight - (props.unlabelled ? unlabelledRoom : props.columns.some(column => column.flag || column.note) ? labelsAndNotesRoom : labelsRoom))
const px = (value: number) => Math.round(value * 100) / 100
const gridLines = computed(() => scale.value.ticks.map(tick => ({ tick, y: px(yOf(tick, scale.value.max, top, bottom.value)) })))

const stacks = computed(() => props.columns.map((column, index) => {
  const live = column.segments.filter(segment => segment.value > 0)
  let below = 0
  let floor = yOf(0, scale.value.max, top, bottom.value)
  return {
    column,
    x: percent(index / props.columns.length),
    width: percent(1 / props.columns.length),
    hidden: !shown.labels.value[index],
    noteHidden: !shown.notes.value[index],
    marks: live.map((segment, position) => {
      below += segment.value
      const low = floor
      floor = Math.min(yOf(below, scale.value.max, top, bottom.value), low - (props.least ?? 0))
      return { segment, y: px(floor), height: px(low - floor), last: position === live.length - 1 }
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
            <rect :class="shape(mark.segment.mark)" :x="-columnWidth / 2" :y="mark.y" :width="columnWidth" :height="mark.height" :rx="mark.last ? 4 : undefined" />
            <rect v-if="mark.last" class="qp-square-foot" :class="shape(mark.segment.mark)" :x="-columnWidth / 2" :y="mark.y" :width="columnWidth" :height="mark.height" />
          </svg>
        </a>
        <svg x="50%" width="1" height="1" overflow="visible">
          <text v-if="stack.column.absent" class="qp-tick qp-absent" :transform="`translate(${absentShift} ${bottom - absentLift}) rotate(-90)`" x="0" y="0">{{ shownText(stack.column.absent) }}</text>
          <template v-if="!unlabelled">
            <text class="qp-tick qp-label" :class="[stack.hidden && 'qp-alt']" x="0" :y="bottom + 18" text-anchor="middle">{{ shownText(stack.column.label) }}</text>
            <text v-if="stack.column.note" class="qp-tick qp-note" :class="[stack.noteHidden && 'qp-alt']" x="0" :y="bottom + 32" text-anchor="middle">{{ shownText(stack.column.note) }}</text>
            <TriangleAlert v-if="stack.column.flag === 'gap'" class="qp-icon" :size="14" :x="-7" :y="bottom + (stack.column.note ? 38 : 24)" />
          </template>
        </svg>
      </svg>
    </svg>
    <ChartTooltip :tip="chart.tip.value" :x="chart.x.value" :y="chart.y.value" @hold="chart.hold" @release="chart.leave" @dismiss="chart.dismiss" />
  </div>
</template>
