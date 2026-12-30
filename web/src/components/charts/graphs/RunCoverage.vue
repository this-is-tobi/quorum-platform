<script setup lang="ts">
import type { Column, LegendEntry, TableColumn, TableRow } from '../types'
import { computed } from 'vue'
import { useGraphCard } from '~/composables/useGraphCard'
import { coverageColumns, coverageDescription, coverageLegend, coverageTip, graphCaptions, graphEmpty, graphTitles, graphWhat } from '~/lib/words/graphs'
import { compactCount, count, numbered } from '~/lib/words/values'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'
import ColumnStack from '../ColumnStack.vue'

/**
 * G6, the coverage of each run (the design's 6): the last 20 runs that were read, a column for each, oldest first,
 * of the files it covered: those reviewed whole at the base, then those in part, then those not reviewed (excluded,
 * left unreviewed or named by a gap), in the marks of a run's own page, which a column opens. A run with a gap is
 * flagged. The counts are the platform's: a file is one profile's coverage of a path.
 */
const props = defineProps<{ project: string }>()

const { stats, rows: runs, state, failure } = useGraphCard('/v1/stats/runs', () => ({ project: props.project, last: 20 }), graphWhat.coverage, answer => answer.runs)

// A file or two among a hundred is under a pixel high, and the outline of the piece over it would hide it.
const leastPiece = 4

const legend: LegendEntry[] = [
  { mark: 'whole', label: coverageLegend.whole },
  { mark: 'part', label: coverageLegend.part },
  { mark: 'left', label: coverageLegend.left },
]

const filesOf = (files: (typeof runs.value)[number]['files']) => files.whole + files.part + files.excluded + files.unreviewed + files.gap
const leftOf = (files: (typeof runs.value)[number]['files']) => files.excluded + files.unreviewed + files.gap

const columns = computed<Column[]>(() => runs.value.map((run) => {
  const tip = coverageTip(run.number, run.files.whole, filesOf(run.files), run.files.part, leftOf(run.files), run.files.gap)
  return {
    key: String(run.number),
    label: numbered(run.number),
    flag: run.gaps > 0 ? 'gap' : undefined,
    to: { name: 'run', params: { project: props.project, run: run.number } },
    segments: [
      { mark: 'whole', value: run.files.whole, tip },
      { mark: 'part', value: run.files.part, tip },
      { mark: 'left', value: leftOf(run.files), tip },
    ],
  }
}))

const description = computed(() => {
  const last = runs.value.at(-1)
  return last === undefined ? '' : coverageDescription(last.number, last.files.whole, filesOf(last.files))
})

const tableColumns: TableColumn[] = [
  { key: 'run', label: coverageColumns.run },
  { key: 'files', label: coverageColumns.files, numeric: true },
  { key: 'whole', label: coverageColumns.whole, numeric: true },
  { key: 'part', label: coverageColumns.part, numeric: true },
  { key: 'excluded', label: coverageColumns.excluded, numeric: true },
  { key: 'unreviewed', label: coverageColumns.unreviewed, numeric: true },
  { key: 'gap', label: coverageColumns.gap, numeric: true },
]
const rows = computed<TableRow[]>(() => runs.value.toReversed().map(run => ({
  key: String(run.number),
  cells: {
    run: { text: numbered(run.number), to: { name: 'run', params: { project: props.project, run: run.number } } },
    files: { text: count(filesOf(run.files)) },
    whole: { text: count(run.files.whole) },
    part: { text: count(run.files.part) },
    excluded: { text: count(run.files.excluded) },
    unreviewed: { text: count(run.files.unreviewed) },
    gap: { text: count(run.files.gap) },
  },
})))
</script>

<template>
  <ChartFrame
    :title="graphTitles.coverage"
    :description="description"
    :caption="graphCaptions.coverage"
    :as-of="stats.data.value?.asOf ?? ''"
    :legend="legend"
    :state="state"
    :error="failure"
    :empty="graphEmpty.coverage"
    :plot-height="228"
    @reload="stats.reload()"
  >
    <template #chart>
      <ColumnStack :columns="columns" :y-format="compactCount" :plot-height="228" :least="leastPiece" />
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.coverage" :columns="tableColumns" :rows="rows" />
    </template>
  </ChartFrame>
</template>
