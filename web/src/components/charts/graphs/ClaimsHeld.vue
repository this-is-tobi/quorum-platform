<script setup lang="ts">
import type { DotRow, TableColumn, TableRow } from '../types'
import { computed, ref, useId } from 'vue'
import { useRouter } from 'vue-router'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { useCardState } from '~/composables/useCardState'
import { useStats } from '~/composables/useStats'
import { filterLink } from '~/lib/filters'
import { agreementWords, graphEmpty, graphTitles, graphWhat, groupByLabel, heldCaption, heldColumns, heldDescription, heldGroupings, heldRange, heldText, heldTip, tooFewJudged } from '~/lib/words/graphs'
import { count } from '~/lib/words/values'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'
import DotInterval from '../DotInterval.vue'

/**
 * G5, how often the panel's kept claims held (the design's 6): of the findings a person judged, a row for each group
 * with a dot at the share that held and a whisker across where that share likely lies, never a percentage; a
 * group with too few judged draws no dot and says so. The select regroups it by agreement, level or profile, and
 * the platform computes every figure.
 */
const props = defineProps<{ project: string }>()
const router = useRouter()
const selectId = useId()

const by = ref<'agreement' | 'level' | 'profile'>('agreement')
const stats = useStats('/v1/stats/held', () => ({ project: props.project, by: by.value }))
const groups = computed(() => stats.data.value?.groups ?? [])
const { state, failure } = useCardState(stats, graphWhat.held, () => groups.value.length === 0)

// The fixed groups of the panel's agreement are words of the app's; a level or a profile is its own name, even when it is spelled as one of them.
const nameOf = (group: typeof groups.value[number]) => stats.data.value?.by === 'agreement' ? agreementWords(group.key) : (group.label ?? group.key)

const rows = computed<DotRow[]>(() => groups.value.map(group => ({
  key: group.key,
  label: nameOf(group),
  judged: group.judged,
  held: group.held,
  interval: group.interval,
  text: group.interval === undefined ? tooFewJudged(group.judged) : heldText(group.held, group.judged),
  tip: heldTip(group.held, group.judged, nameOf(group), group.interval),
})))

const description = computed(() => {
  const most = groups.value.reduce<typeof groups.value[number] | undefined>((best, group) => best === undefined || group.judged > best.judged ? group : best, undefined)
  return most === undefined ? '' : heldDescription(nameOf(most), most.held, most.judged)
})

const tableColumns: TableColumn[] = [
  { key: 'group', label: heldColumns.group },
  { key: 'judged', label: heldColumns.judged, numeric: true },
  { key: 'held', label: heldColumns.held, numeric: true },
  { key: 'didNotHold', label: heldColumns.didNotHold, numeric: true },
  { key: 'range', label: heldColumns.range, numeric: true },
]
const tableRows = computed<TableRow[]>(() => groups.value.map(group => ({
  key: group.key,
  cells: {
    group: { text: nameOf(group) },
    judged: { text: count(group.judged) },
    held: { text: count(group.held) },
    didNotHold: { text: count(group.didNotHold.count), to: group.didNotHold.count > 0 ? filterLink(group.didNotHold.filter, router) : undefined },
    range: { text: heldRange(group.interval, group.judged) },
  },
})))
</script>

<template>
  <ChartFrame
    :title="graphTitles.held"
    :description="description"
    :caption="heldCaption(stats.data.value?.notCounted.undecided.count ?? 0)"
    :as-of="stats.data.value?.asOf ?? ''"
    :state="state"
    :error="failure"
    :empty="graphEmpty.held"
    :plot-height="160"
    @reload="stats.reload()"
  >
    <template #actions>
      <label :for="selectId" class="sr-only">{{ groupByLabel }}</label>
      <NativeSelect :id="selectId" v-model="by" class="h-8 py-1 text-sm">
        <NativeSelectOption v-for="grouping in heldGroupings" :key="grouping.value" :value="grouping.value">
          {{ grouping.label }}
        </NativeSelectOption>
      </NativeSelect>
    </template>
    <template #chart>
      <DotInterval :rows="rows" />
    </template>
    <template #table>
      <ChartTable :caption="graphTitles.held" :columns="tableColumns" :rows="tableRows" />
    </template>
  </ChartFrame>
</template>
