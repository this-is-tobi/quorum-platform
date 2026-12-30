<script setup lang="ts">
import type { LinePoint, TableColumn, TableRow } from '../types'
import { computed } from 'vue'
import { useGraphCard } from '~/composables/useGraphCard'
import { useNoRunYet } from '~/composables/useNoRunYet'
import { graphCaptions, graphEmpty, graphEmptyAcross, graphTitles, graphWhat, judgementColumns, judgementDescription, judgementDotNote, judgementLead, judgementTimeTip, shortDate, weekRow } from '~/lib/words/graphs'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'
import LineSeries from '../LineSeries.vue'

/**
 * G4, the time to a first judgement by week (the design's 6): the median of each of the last weeks, with a line up to
 * the slowest tenth. A week with fewer than the minimum judged draws a hollow dot, and a week with none draws nothing;
 * the table keeps every week's count beside its times.
 */
const props = defineProps<{ project?: string }>()

const { stats, rows: weeks, state, failure } = useGraphCard('/v1/stats/judgement-time', () => ({ project: props.project }), graphWhat.judgement, answer => answer.weeks, weeks => weeks.every(week => week.judged === 0))
const minimum = computed(() => stats.data.value?.minimum ?? 5)

// Drawn for every project, the card never says "this project": it says no run came, or that nobody judged, of them all.
const noRunYet = useNoRunYet()
const empty = computed(() => props.project !== undefined ? graphEmpty.judgement : noRunYet.noRun.value ? noRunYet.empty.value : graphEmptyAcross.judgement)

const points = computed<LinePoint[]>(() => weeks.value.map(week => ({
  key: week.weekStart,
  label: shortDate(week.weekStart),
  median: week.medianMs,
  p90: week.p90Ms,
  hollow: week.belowMinimum,
  tip: judgementTimeTip(week, minimum.value),
})))

const description = computed(() => judgementDescription(weeks.value.findLast(week => !week.belowMinimum)?.medianMs, minimum.value))

const tableColumns: TableColumn[] = [
  { key: 'week', label: judgementColumns.week },
  { key: 'judged', label: judgementColumns.judged, numeric: true },
  { key: 'median', label: judgementColumns.median, numeric: true },
  { key: 'p90', label: judgementColumns.p90, numeric: true },
]
const rows = computed<TableRow[]>(() => weeks.value.toReversed().map((week) => {
  const cells = weekRow(week, minimum.value)
  return { key: week.weekStart, cells: { week: { text: cells.week }, judged: { text: cells.judged }, median: { text: cells.median }, p90: { text: cells.p90 } } }
}))
</script>

<template>
  <ChartFrame
    :title="graphTitles.judgement"
    :description="description"
    :caption="graphCaptions.judgement"
    :as-of="stats.data.value?.asOf ?? ''"
    :state="state"
    :error="failure"
    :empty="empty"
    :plot-height="156"
    @reload="stats.reload()"
  >
    <template v-if="state === 'ready'" #lead>
      <p class="mb-3 text-sm text-muted-foreground">
        {{ judgementLead }}
      </p>
    </template>
    <template #chart>
      <LineSeries :points="points" :plot-height="156" />
      <p v-if="points.some(point => point.hollow && point.median !== undefined)" class="mt-2 text-sm text-muted-foreground">
        {{ judgementDotNote(minimum) }}
      </p>
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.judgement" :columns="tableColumns" :rows="rows" />
    </template>
  </ChartFrame>
</template>
