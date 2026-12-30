<script setup lang="ts">
import type { TableColumn, TableRow } from '../types'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import StateMark from '~/components/marks/StateMark.vue'
import { useGraphCard } from '~/composables/useGraphCard'
import { useNoRunYet } from '~/composables/useNoRunYet'
import { filterLink } from '~/lib/filters'
import { findingsPerSeat } from '~/lib/seats'
import { ageBinWords, ageColumns, ageDescription, ageLead, ageTip, graphCaptions, graphTitles, graphWhat, noDueDates } from '~/lib/words/graphs'
import { count } from '~/lib/words/values'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'

/**
 * G3, the age of the undecided findings (the design's 6): four bins of whole days since the run that first found a
 * finding, the youngest first, a row each: a mark a finding, or for several once they pass what a page seats, and the
 * count, which is a link to the queue at that age. No due date exists to measure against, and it says so.
 */
const props = defineProps<{ project?: string }>()
const router = useRouter()

// Four bins of nothing say nothing: across projects, while no run came to any of them, the card says so instead.
const noRunYet = useNoRunYet()
const { stats, rows: bins, state, failure } = useGraphCard('/v1/stats/age', () => ({ project: props.project }), graphWhat.age, answer => answer.bins, () => props.project === undefined && noRunYet.noRun.value)

const per = computed(() => findingsPerSeat(bins.value.map(bin => bin.undecided.count)))

const rows = computed(() => bins.value.map(bin => ({
  key: bin.key,
  words: ageBinWords(bin.key),
  seats: Math.ceil(bin.undecided.count / per.value),
  count: count(bin.undecided.count),
  to: bin.undecided.count > 0 ? filterLink(bin.undecided.filter, router) : undefined,
  tip: ageTip(bin.undecided.count, bin.key).join(', '),
})))

const description = computed(() => ageDescription(bins.value.find(bin => bin.key === '91-')?.undecided.count ?? 0))

const tableColumns: TableColumn[] = [{ key: 'age', label: ageColumns.age }, { key: 'undecided', label: ageColumns.undecided, numeric: true }]
const tableRows = computed<TableRow[]>(() => rows.value.map(row => ({
  key: row.key,
  cells: { age: { text: row.words }, undecided: { text: row.count, to: row.to } },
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
    :plot-height="136"
    @reload="stats.reload()"
  >
    <template v-if="state === 'ready'" #lead>
      <p class="mb-3 text-sm text-muted-foreground">
        {{ ageLead(per) }}
      </p>
    </template>
    <template #chart>
      <ul>
        <li v-for="row in rows" :key="row.key" :title="row.tip" class="grid min-h-8.5 grid-cols-[6.5rem_minmax(0,1fr)_auto] items-center gap-3 text-[0.9375rem] cramped:grid-cols-[minmax(0,1fr)_auto] cramped:gap-y-1.5 cramped:py-1.5">
          <span>{{ row.words }}</span>
          <!-- With no room beside the words, the seats take the row's whole width under them and their figure. -->
          <div class="flex flex-wrap gap-1 cramped:col-span-2 cramped:row-start-2">
            <StateMark v-for="seat in row.seats" :key="seat" judgement="undecided" :size="14" />
          </div>
          <component :is="row.to ? RouterLink : 'span'" :to="row.to" :aria-label="row.to ? row.tip : undefined" class="inline-flex min-h-6 min-w-6 items-center justify-end whitespace-nowrap text-inherit cramped:col-start-2 cramped:row-start-1">
            <b class="font-[650]">{{ row.count }}</b>
          </component>
        </li>
      </ul>
      <p class="mt-2 text-sm text-muted-foreground">
        {{ noDueDates }}
      </p>
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.age" :columns="tableColumns" :rows="tableRows" />
    </template>
  </ChartFrame>
</template>
