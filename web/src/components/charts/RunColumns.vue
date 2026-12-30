<script setup lang="ts">
import type { RunColumn } from './types'
import { TriangleAlert } from '@lucide/vue'
import { computed, useTemplateRef } from 'vue'
import { RouterLink } from 'vue-router'
import { shownText } from '~/lib/shown-text'
import { count } from '~/lib/words/values'
import ChartTooltip from './ChartTooltip.vue'
import { drawsRunSeats } from './scale'
import { useChartTip } from './useChartTip'
import { useShownLabels } from './useShownLabels'

/**
 * The findings each run kept, a column a run, oldest first, the new ones on top and filled. While no run kept more
 * than 14 (`drawsRunSeats`) a finding is a seat, which is counted by eye; past that a column is a bar, and the last one
 * says its total. The drawing is hidden from a reader and its links are out of the tab order: the table says the same
 * and is the keyboard's way in.
 */
const props = defineProps<{ columns: RunColumn[] }>()

const chart = useChartTip()
const plot = useTemplateRef<HTMLElement>('plot')
const shown = useShownLabels(plot, () => props.columns.map(column => shownText(column.label)), () => props.columns.map(column => column.note === undefined ? undefined : shownText(column.note)), true)

const most = computed(() => Math.max(0, ...props.columns.map(column => column.found + column.seen)))
const bars = computed(() => !drawsRunSeats(props.columns))
const share = (findings: number) => ({ height: `${findings / most.value * 100}%` })
</script>

<template>
  <div>
    <!-- The tip is outside what is hidden: it is drawn on the screen, so it is there for whatever reads the screen. -->
    <div ref="plot" class="flex items-end" aria-hidden="true">
      <RouterLink
        v-for="(column, at) in columns"
        :key="column.key"
        :to="column.to"
        tabindex="-1"
        class="flex min-w-0 flex-1 flex-col items-center gap-1 text-muted-foreground hover:no-underline"
        @pointerenter="chart.show($event, column.tip)"
        @pointerleave="chart.leave"
      >
        <span v-if="bars && at === columns.length - 1" class="qp-run-total text-[0.8125rem] font-semibold text-foreground">{{ count(column.found + column.seen) }}</span>
        <span v-if="bars" class="flex h-47.5 w-[min(1.375rem,100%-0.125rem)] flex-col justify-end gap-0.5">
          <span v-if="column.found > 0" class="qp-run-new min-h-1.5 rounded-[3px]" :style="share(column.found)" />
          <span v-if="column.seen > 0" class="qp-run-seen min-h-1.5 rounded-[3px]" :style="share(column.seen)" />
        </span>
        <span v-else class="flex flex-col items-center gap-1">
          <span v-for="seat in column.found" :key="`new-${seat}`" class="qp-run-new size-3 rounded-full" />
          <span v-for="seat in column.seen" :key="`seen-${seat}`" class="qp-run-seen size-3 rounded-full" />
        </span>
        <span class="qp-run-label text-[0.8125rem] leading-5" :class="!shown.labels.value[at] && 'invisible'">{{ shownText(column.label) }}</span>
        <span v-if="columns.some(other => other.note || other.gap)" class="flex h-8 flex-col items-center gap-0.5 text-xs leading-4">
          <span v-if="column.note" :class="!shown.notes.value[at] && 'invisible'">{{ shownText(column.note) }}</span>
          <TriangleAlert v-if="column.gap" class="qp-icon size-3.5" />
        </span>
      </RouterLink>
    </div>
    <ChartTooltip :tip="chart.tip.value" :x="chart.x.value" :y="chart.y.value" @hold="chart.hold" @release="chart.leave" @dismiss="chart.dismiss" />
  </div>
</template>
