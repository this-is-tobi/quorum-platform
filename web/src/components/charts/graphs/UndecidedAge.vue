<script setup lang="ts">
import type { Column, TableColumn, TableRow } from '../types'
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useCardState } from '~/composables/useCardState'
import { useNoRunYet } from '~/composables/useNoRunYet'
import { useStats } from '~/composables/useStats'
import { filterLink } from '~/lib/filters'
import { ageBinWords, ageColumns, ageDescription, ageTip, graphCaptions, graphTitles, graphWhat, noDueDates } from '~/lib/words/graphs'
import { compactCount, count } from '~/lib/words/values'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'
import ColumnStack from '../ColumnStack.vue'

/**
 * G3, the age of the undecided findings (the design's 6): four bins of whole days since the run that first found a
 * finding, oldest first, each a link to the queue at that age. No due date exists to measure against, and it says so.
 */
const props = defineProps<{ project?: string }>()
const router = useRouter()

const stats = useStats('/v1/stats/age', () => ({ project: props.project }))
// The platform answers the youngest bin first; the graph reads the oldest, which is what needs a person, at the left.
const bins = computed(() => (stats.data.value?.bins ?? []).toReversed())
// Four bins of nothing say nothing: on the overview, while no run came to any project, the card says so instead.
const noRunYet = useNoRunYet()
const { state, failure } = useCardState(stats, graphWhat.age, () => props.project === undefined && noRunYet.noRun.value)

const columns = computed<Column[]>(() => bins.value.map(bin => ({
  key: bin.key,
  label: ageBinWords(bin.key),
  segments: [{ mark: 'count', value: bin.undecided.count, tip: ageTip(bin.undecided.count, bin.key), to: filterLink(bin.undecided.filter, router) }],
})))

const description = computed(() => ageDescription(bins.value.find(bin => bin.key === '91-')?.undecided.count ?? 0))

const tableColumns: TableColumn[] = [{ key: 'age', label: ageColumns.age }, { key: 'undecided', label: ageColumns.undecided, numeric: true }]
const rows = computed<TableRow[]>(() => bins.value.map(bin => ({
  key: bin.key,
  cells: {
    age: { text: ageBinWords(bin.key) },
    undecided: { text: count(bin.undecided.count), to: bin.undecided.count > 0 ? filterLink(bin.undecided.filter, router) : undefined },
  },
})))
</script>

<template>
  <ChartFrame
    :title="graphTitles.age"
    :description="description"
    :caption="graphCaptions.age"
    :as-of="stats.data.value?.asOf ?? ''"
    :state="state"
    :error="failure"
    :empty="noRunYet.empty.value"
    :plot-height="196"
    @reload="stats.reload()"
  >
    <template #chart>
      <ColumnStack :columns="columns" :y-format="compactCount" :plot-height="196" />
      <p class="mt-1 text-xs text-muted-foreground">
        {{ noDueDates }}
      </p>
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.age" :columns="tableColumns" :rows="rows" />
    </template>
  </ChartFrame>
</template>
