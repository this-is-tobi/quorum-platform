<script setup lang="ts">
import type { Column, LegendEntry, TableColumn, TableRow } from '../types'
import { computed } from 'vue'
import { useCardState } from '~/composables/useCardState'
import { useStats } from '~/composables/useStats'
import { graphCaptions, graphEmpty, graphTitles, graphWhat, keptColumns, keptDescription, keptLegend, keptTip, keptWords, shortDate } from '~/lib/words/graphs'
import { compactCount, count, numbered } from '~/lib/words/values'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'
import ColumnStack from '../ColumnStack.vue'

/**
 * G2, the findings each run kept (the design's 6): the last 20 runs that were read, a column for each, oldest
 * first, its new findings at the base and the ones seen before above. A run with a gap is flagged and a public view
 * noted; a column opens its run. The table adds what each run did not see, and whether it read the file whole.
 */
const props = defineProps<{ project: string }>()

const stats = useStats('/v1/stats/runs', () => ({ project: props.project }))
const runs = computed(() => stats.data.value?.runs ?? [])
const { state, failure } = useCardState(stats, graphWhat.kept, () => runs.value.length === 0)

const legend: LegendEntry[] = [{ mark: 'ramp-3', label: keptLegend.new }, { mark: 'ramp-1', label: keptLegend.seen }]

const columns = computed<Column[]>(() => runs.value.map((run) => {
  const tip = keptTip(run.kept, run.new, run.seenBefore, run.number, shortDate(new Date(run.receivedAt)), run.gaps, run.view === 'public')
  return {
    key: String(run.number),
    label: numbered(run.number),
    flag: run.gaps > 0 ? 'gap' : undefined,
    note: run.view === 'public' ? keptWords.publicView : undefined,
    to: { name: 'run', params: { project: props.project, run: run.number } },
    segments: [{ mark: 'ramp-3', value: run.new, tip }, { mark: 'ramp-1', value: run.seenBefore, tip }],
  }
}))

const description = computed(() => {
  const last = runs.value.at(-1)
  return last === undefined ? '' : keptDescription(last.number, last.kept, last.new)
})

const tableColumns: TableColumn[] = [
  { key: 'run', label: keptColumns.run },
  { key: 'received', label: keptColumns.received },
  { key: 'kept', label: keptColumns.kept, numeric: true },
  { key: 'new', label: keptColumns.new, numeric: true },
  { key: 'seen', label: keptColumns.seen, numeric: true },
  { key: 'wholeAbsent', label: keptColumns.wholeAbsent, numeric: true },
  { key: 'noEvidence', label: keptColumns.noEvidence, numeric: true },
  { key: 'gaps', label: keptColumns.gaps, numeric: true },
]
const rows = computed<TableRow[]>(() => runs.value.toReversed().map(run => ({
  key: String(run.number),
  cells: {
    run: { text: numbered(run.number), to: { name: 'run', params: { project: props.project, run: run.number } } },
    received: { text: shortDate(new Date(run.receivedAt)) },
    kept: { text: count(run.kept) },
    new: { text: count(run.new) },
    seen: { text: count(run.seenBefore) },
    wholeAbsent: { text: count(run.notSeenReviewedWhole) },
    noEvidence: { text: count(run.notSeenNoEvidence) },
    gaps: { text: run.gaps === 0 ? keptWords.noGaps : count(run.gaps) },
  },
})))
</script>

<template>
  <ChartFrame
    :title="graphTitles.kept"
    :description="description"
    :caption="graphCaptions.kept"
    :as-of="stats.data.value?.asOf ?? ''"
    :legend="legend"
    :state="state"
    :error="failure"
    :empty="graphEmpty.kept"
    :plot-height="228"
    @reload="stats.reload()"
  >
    <template #chart>
      <ColumnStack :columns="columns" :y-format="compactCount" :plot-height="228" :label-every="2" />
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.kept" :columns="tableColumns" :rows="rows" />
    </template>
  </ChartFrame>
</template>
