<script setup lang="ts">
import type { RunColumn, TableColumn, TableRow } from '../types'
import type { StatsRead } from '~/composables/useStats'
import { computed } from 'vue'
import { useCardState } from '~/composables/useCardState'
import { graphCaptions, graphEmpty, graphTitles, graphWhat, keptColumns, keptDescription, keptNotes, keptTip, keptWords, shortDate } from '~/lib/words/graphs'
import { count, numbered } from '~/lib/words/values'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'
import RunColumns from '../RunColumns.vue'
import { drawsRunSeats } from '../scale'

/**
 * G2, the findings each run kept (the design's 6): the last 20 runs that were read, a column for each, oldest
 * first, its new findings filled. A run with a gap is flagged and a public view noted; a column opens its run.
 * The table adds what each run did not see, and whether it read the file whole. The page reads the runs, since its
 * line on the last run counts from them too.
 */
const props = defineProps<{ project: string, runs: StatsRead<'/v1/stats/runs'> }>()

const runs = computed(() => props.runs.data.value?.runs ?? [])
const { state, failure } = useCardState(props.runs, graphWhat.kept, () => runs.value.length === 0)

const columns = computed<RunColumn[]>(() => runs.value.map(run => ({
  key: String(run.number),
  label: numbered(run.number),
  to: { name: 'run', params: { project: props.project, run: run.number } },
  found: run.new,
  seen: run.seenBefore,
  tip: keptTip(run.kept, run.new, run.seenBefore, run.number, shortDate(new Date(run.receivedAt)), run.gaps, run.view === 'public'),
  gap: run.gaps > 0,
  note: run.view === 'public' ? keptWords.publicView : undefined,
})))

// What the filled part stands for depends on how the columns are drawn: seats while a run kept few enough to count.
const note = computed(() => drawsRunSeats(columns.value) ? keptNotes.seats : keptNotes.bars)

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
    :caption="`${note} ${graphCaptions.kept}`"
    :as-of="props.runs.data.value?.asOf ?? ''"
    :state="state"
    :error="failure"
    :empty="graphEmpty.kept"
    :plot-height="228"
    surface="plot"
    @reload="props.runs.reload()"
  >
    <template #chart>
      <RunColumns :columns="columns" />
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.kept" :columns="tableColumns" :rows="rows" />
    </template>
  </ChartFrame>
</template>
