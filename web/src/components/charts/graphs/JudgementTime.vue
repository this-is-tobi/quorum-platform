<script setup lang="ts">
import type { LegendEntry, LinePoint, TableColumn, TableRow } from '../types'
import { computed } from 'vue'
import { useCardState } from '~/composables/useCardState'
import { useNoRunYet } from '~/composables/useNoRunYet'
import { useStats } from '~/composables/useStats'
import { graphCaptions, graphEmpty, graphEmptyAcross, graphTitles, graphWhat, judgementColumns, judgementDescription, judgementLegend, judgementTimeTip, shortDate, weekRow } from '~/lib/words/graphs'
import { durationTick } from '~/lib/words/values'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'
import LineSeries from '../LineSeries.vue'

/**
 * G4, the time to a first judgement by week (the design's 6): the median of each of the last weeks solid and the
 * 90th percentile dashed. A week with fewer than the minimum judged draws hollow points at its values and joins
 * no line, and a week with none draws nothing; the table keeps every week's count beside its times.
 */
const props = defineProps<{ project?: string }>()

const stats = useStats('/v1/stats/judgement-time', () => ({ project: props.project }))
const weeks = computed(() => stats.data.value?.weeks ?? [])
const minimum = computed(() => stats.data.value?.minimum ?? 5)
const { state, failure } = useCardState(stats, graphWhat.judgement, () => weeks.value.every(week => week.judged === 0))

// Drawn for every project, the card never says "this project": it says no run came, or that nobody judged, of them all.
const noRunYet = useNoRunYet()
const empty = computed(() => props.project !== undefined ? graphEmpty.judgement : noRunYet.noRun.value ? noRunYet.empty.value : graphEmptyAcross.judgement)

const legend = computed<LegendEntry[]>(() => {
  const words = judgementLegend(minimum.value)
  return [{ mark: 'median', label: words.median }, { mark: 'p90', label: words.p90 }, { mark: 'hollow', label: words.hollow }]
})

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
    :legend="legend"
    :state="state"
    :error="failure"
    :empty="empty"
    :plot-height="190"
    @reload="stats.reload()"
  >
    <template #chart>
      <LineSeries :points="points" :y-format="durationTick" :plot-height="190" :label-every="2" />
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.judgement" :columns="tableColumns" :rows="rows" />
    </template>
  </ChartFrame>
</template>
