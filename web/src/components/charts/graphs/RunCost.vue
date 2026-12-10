<script setup lang="ts">
import type { Column, TableColumn, TableRow } from '../types'
import { computed } from 'vue'
import { useGraphCard } from '~/composables/useGraphCard'
import { graphCaptions, graphEmpty, graphTitles, graphWhat, shortDate, tokensTip, tookTip, usageColumns, usageDescription, usageWords } from '~/lib/words/graphs'
import { compactCount, duration, durationTick, numbered, usd } from '~/lib/words/values'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'
import ColumnStack from '../ColumnStack.vue'
import { durationAxis } from '../scale'

/**
 * G7, the time and the tokens of each run (the design's 6): the last 20 runs that were read, two charts one above the
 * other on one x axis, the runs' own: how long each took, then the tokens each used, in and out together. A public view
 * withholds its tokens, which its column says in a word; a result with no usage draws nothing for them. The table
 * adds the tokens in and out, and a run's cost when some run states one.
 */
const props = defineProps<{ project: string }>()

const { stats, rows: runs, state, failure } = useGraphCard('/v1/stats/runs', () => ({ project: props.project, last: 20 }), graphWhat.usage, answer => answer.runs)

const toRun = (number: number) => ({ name: 'run', params: { project: props.project, run: number } })
const day = (receivedAt: string) => shortDate(new Date(receivedAt))

const took = computed(() => durationAxis(Math.max(0, ...runs.value.map(run => run.durationMs ?? 0))))
const tookColumns = computed<Column[]>(() => runs.value.map(run => ({
  key: String(run.number),
  label: numbered(run.number),
  to: toRun(run.number),
  segments: run.durationMs === undefined ? [] : [{ mark: 'count', value: run.durationMs, tip: tookTip(run.durationMs, run.number, day(run.receivedAt)) }],
})))
const tookTick = (ms: number) => durationTick(ms, took.value.unit)

const tokenColumns = computed<Column[]>(() => runs.value.map((run) => {
  const stated = run.tokensIn !== undefined && run.tokensOut !== undefined
  return {
    key: String(run.number),
    label: numbered(run.number),
    absent: !stated && run.view === 'public' ? usageWords.withheld : undefined,
    to: toRun(run.number),
    segments: stated ? [{ mark: 'count', value: run.tokensIn! + run.tokensOut!, tip: tokensTip(run.tokensIn!, run.tokensOut!, run.number) }] : [],
  }
}))

const description = computed(() => {
  const last = runs.value.findLast(run => run.durationMs !== undefined)
  return last?.durationMs === undefined ? '' : usageDescription(last.number, last.durationMs)
})

const costed = computed(() => runs.value.some(run => run.costUsd !== undefined))
const tableColumns = computed<TableColumn[]>(() => [
  { key: 'run', label: usageColumns.run },
  { key: 'took', label: usageColumns.took, numeric: true },
  { key: 'in', label: usageColumns.tokensIn, numeric: true },
  { key: 'out', label: usageColumns.tokensOut, numeric: true },
  ...(costed.value ? [{ key: 'cost', label: usageColumns.cost, numeric: true }] : []),
])
function tokenCell(run: (typeof runs.value)[number], tokens: number | undefined) {
  return { text: tokens !== undefined ? compactCount(tokens) : run.view === 'public' ? usageWords.withheld : usageWords.none }
}
const rows = computed<TableRow[]>(() => runs.value.toReversed().map(run => ({
  key: String(run.number),
  cells: {
    run: { text: numbered(run.number), to: toRun(run.number) },
    took: { text: run.durationMs === undefined ? usageWords.none : duration(run.durationMs) },
    in: tokenCell(run, run.tokensIn),
    out: tokenCell(run, run.tokensOut),
    cost: { text: run.costUsd === undefined ? usageWords.none : usd(run.costUsd) },
  },
})))
</script>

<template>
  <ChartFrame
    :title="graphTitles.usage"
    :description="description"
    :caption="graphCaptions.usage"
    :as-of="stats.data.value?.asOf ?? ''"
    :state="state"
    :error="failure"
    :empty="graphEmpty.usage"
    :plot-height="240"
    @reload="stats.reload()"
  >
    <template #chart>
      <p class="qp-cplot-title" aria-hidden="true">
        {{ usageWords.took }}
      </p>
      <ColumnStack :columns="tookColumns" :y-format="tookTick" :scale="took" unlabelled :plot-height="108" />
      <p class="qp-cplot-title qp-cplot-next" aria-hidden="true">
        {{ usageWords.tokens }}
      </p>
      <ColumnStack :columns="tokenColumns" :y-format="compactCount" :plot-height="130" />
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.usage" :columns="tableColumns" :rows="rows" />
    </template>
  </ChartFrame>
</template>
