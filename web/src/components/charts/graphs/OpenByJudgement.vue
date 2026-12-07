<script setup lang="ts">
import type { BarRow, LegendEntry, Segment, TableColumn, TableRow } from '../types'
import type { components } from '~/types/api'
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useCardState } from '~/composables/useCardState'
import { useNoRunYet } from '~/composables/useNoRunYet'
import { useStats } from '~/composables/useStats'
import { filterLink } from '~/lib/filters'
import { graphCaptions, graphEmpty, graphEmptyAcross, graphTitles, graphWhat, judgementNames, openColumns, openDescription, openEnd, openEndTip, openSegmentTip } from '~/lib/words/graphs'
import { count } from '~/lib/words/values'
import BarStack from '../BarStack.vue'
import ChartFrame from '../ChartFrame.vue'
import ChartTable from '../ChartTable.vue'

/**
 * G1, the open findings by judgement (the design's 6): a bar for each profile of the project on its dashboard,
 * or for each project on the overview, its pieces undecided, true, not exploitable and false, each a link to the
 * queue the platform says lists exactly those findings. The table is the same counts, the keyboard's way in. On the
 * overview a project's name, in the bar and in the table, opens that project's dashboard.
 */
type Counted = components['schemas']['Counted']

const props = defineProps<{ project?: string }>()
const router = useRouter()

const by = computed(() => props.project === undefined ? 'project' : 'profile')
const stats = useStats('/v1/stats/open', () => ({ by: by.value, project: props.project }))
const groups = computed(() => stats.data.value?.groups ?? [])
const { state, failure } = useCardState(stats, graphWhat.open, () => groups.value.length === 0)

// Drawn for every project, the card never says "this project": it says no run came, or that none is open, of them all.
const noRunYet = useNoRunYet()
const empty = computed(() => props.project !== undefined ? graphEmpty.open : noRunYet.noRun.value ? noRunYet.empty.value : graphEmptyAcross.open)

// A group is the project's dashboard on the overview, and the queue of the profile on a project's own.
const groupLink = (group: typeof groups.value[number]) => by.value === 'project' ? { name: 'dashboard', params: { project: group.key } } : filterLink(group.open.filter, router)

const marks = ['undecided', 'true', 'not-exploitable', 'false'] as const
const legend: LegendEntry[] = marks.map(mark => ({ mark, label: judgementNames[mark] }))

const rows = computed<BarRow[]>(() => groups.value.map((group) => {
  const piece = (mark: typeof marks[number], counted: Counted): Segment => ({
    mark,
    value: counted.count,
    tip: openSegmentTip(counted.count, mark, group.label, group.open.count),
    to: filterLink(counted.filter, router),
  })
  return {
    key: group.key,
    label: group.label,
    to: groupLink(group),
    segments: [piece('undecided', group.undecided), piece('true', group.true), piece('not-exploitable', group.notExploitable), piece('false', group.false)],
    end: openEnd(group.open.count, group.undecided.count),
    endTip: openEndTip(group.open.count, group.undecided.count, group.unreviewed.count),
  }
}))
const max = computed(() => Math.max(0, ...groups.value.map(group => group.open.count)))

const description = computed(() => {
  const top = groups.value.reduce<typeof groups.value[number] | undefined>((best, group) => best === undefined || group.undecided.count > best.undecided.count ? group : best, undefined)
  return openDescription(top?.label, top?.undecided.count ?? 0, top?.open.count ?? 0)
})

const labels = computed(() => openColumns(by.value))
const columns = computed<TableColumn[]>(() => [
  { key: 'group', label: labels.value.group },
  ...(['open', 'undecided', 'true', 'notExploitable', 'false', 'unreviewed'] as const).map(key => ({ key, label: labels.value[key], numeric: true })),
])
// A count of nothing is no link: the list it would open is empty.
const cell = (counted: Counted) => ({ text: count(counted.count), to: counted.count > 0 ? filterLink(counted.filter, router) : undefined })
const tableRows = computed<TableRow[]>(() => groups.value.map(group => ({
  key: group.key,
  cells: {
    group: { text: group.label, to: by.value === 'project' ? groupLink(group) : undefined },
    open: cell(group.open),
    undecided: cell(group.undecided),
    true: cell(group.true),
    notExploitable: cell(group.notExploitable),
    false: cell(group.false),
    unreviewed: cell(group.unreviewed),
  },
})))

const title = computed(() => by.value === 'project' ? graphTitles.openByProject : graphTitles.openByProfile)
</script>

<template>
  <ChartFrame
    :title="title"
    :description="description"
    :caption="graphCaptions.open"
    :as-of="stats.data.value?.asOf ?? ''"
    :legend="legend"
    :state="state"
    :error="failure"
    :empty="empty"
    :plot-height="Math.max(3, groups.length) * 38"
    @reload="stats.reload()"
  >
    <template #chart>
      <BarStack :rows="rows" :max="max" />
    </template>
    <template #table>
      <ChartTable :caption="title" :columns="columns" :rows="tableRows" />
    </template>
  </ChartFrame>
</template>
