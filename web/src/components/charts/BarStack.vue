<script setup lang="ts">
import type { BarRow, Mark } from './types'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { shownText } from '~/lib/shown-text'
import { count } from '~/lib/words/values'
import ChartTooltip from './ChartTooltip.vue'
import { percent } from './scale'
import { useChartTip } from './useChartTip'
import { useMarkLink } from './useMarkLink'

/**
 * The horizontal stacked bars (Decision 14), one row for each group: the label beside a track whose bar is as wide
 * as the group's total over `max`, its pieces in the order given, a 2-pixel gap of the card's colour between them
 * and a count inside each piece wide enough to hold one, then the words after the bar.
 */
const props = defineProps<{ rows: BarRow[], max: number }>()

const barHeight = 24
// A piece writes its count from this share of the axis; narrower, the table is where the count is read.
const countFrom = 0.06

const { hrefOf, follow } = useMarkLink()
const chart = useChartTip()

const bars = computed(() => props.rows.map((row) => {
  const live = row.segments.filter(segment => segment.value > 0)
  const total = live.reduce((sum, segment) => sum + segment.value, 0)
  let before = 0
  return {
    row,
    total,
    width: percent(props.max > 0 ? Math.min(total / props.max, 1) : 0),
    marks: live.map((segment, index) => {
      const mark = { segment, x: percent(before / total), width: percent(segment.value / total), first: index === 0, last: index === live.length - 1, counted: props.max > 0 && segment.value / props.max >= countFrom }
      before += segment.value
      return mark
    }),
  }
}))

const shape = (mark: Mark) => ['qp-m', `qp-m-${mark}`]
</script>

<template>
  <div class="qp-bars grid gap-3.5">
    <div v-for="bar in bars" :key="bar.row.key" class="qp-bar">
      <RouterLink v-if="bar.row.to" :to="bar.row.to" class="qp-bar-label">
        <ShownText :text="bar.row.label" />
      </RouterLink>
      <span v-else class="qp-bar-label"><ShownText :text="bar.row.label" /></span>
      <div class="qp-bar-track">
        <svg v-if="bar.total > 0" class="qp-chart-svg" :width="bar.width" :height="barHeight" aria-hidden="true">
          <a
            v-for="mark in bar.marks"
            :key="mark.x"
            class="qp-mark"
            :href="hrefOf(mark.segment.to)"
            tabindex="-1"
            @click="follow($event, mark.segment.to)"
            @pointerenter="chart.show($event, mark.segment.tip)"
            @pointerleave="chart.leave"
          >
            <svg :x="mark.x" :width="mark.width" :height="barHeight">
              <rect :class="shape(mark.segment.mark)" width="100%" :height="barHeight" :rx="mark.last ? 4 : undefined" />
              <rect v-if="mark.last" class="qp-square-start" :class="shape(mark.segment.mark)" width="100%" :height="barHeight" />
              <rect v-if="!mark.first" class="qp-gap" width="2" :height="barHeight" />
              <text v-if="mark.counted" class="qp-seg" :class="[`qp-on-${mark.segment.mark}`]" x="50%" y="16" text-anchor="middle">{{ shownText(mark.segment.label ?? count(mark.segment.value)) }}</text>
            </svg>
          </a>
        </svg>
        <span
          class="qp-bar-end"
          @pointerenter="bar.row.endTip && chart.show($event, bar.row.endTip)"
          @pointerleave="chart.leave"
        >
          <ShownText :text="bar.row.end" />
        </span>
      </div>
    </div>
    <ChartTooltip :tip="chart.tip.value" :x="chart.x.value" :y="chart.y.value" @hold="chart.hold" @release="chart.leave" @dismiss="chart.dismiss" />
  </div>
</template>
