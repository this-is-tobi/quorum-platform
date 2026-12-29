<script setup lang="ts">
import type { StatsRead } from '~/composables/useStats'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import ChartFrame from '~/components/charts/ChartFrame.vue'
import ChartTable from '~/components/charts/ChartTable.vue'
import { openTable } from '~/components/charts/open-table'
import SeatRow from '~/components/SeatRow.vue'
import ShownText from '~/components/ShownText.vue'
import StateBar from '~/components/StateBar.vue'
import { useCardState } from '~/composables/useCardState'
import { filterLink } from '~/lib/filters'
import { countsOf, findingsPerSeat, judged } from '~/lib/seats'
import { shownText } from '~/lib/shown-text'
import { partTitles, profilesWhat, waitingIn, waitingOf } from '~/lib/words/dashboard'
import { graphCaptions, graphEmpty, openDescription } from '~/lib/words/graphs'
import { countsWords } from '~/lib/words/seats'

/**
 * A project's open findings by the profile that found them, drawn as its half circle is: a seat for each finding
 * while the page seats them all, a bar past that. The table keeps every figure, the unreviewed among them.
 */
const props = defineProps<{ open: StatsRead<'/v1/stats/open'> }>()

const router = useRouter()
const groups = computed(() => props.open.data.value?.groups ?? [])
const { state, failure } = useCardState(props.open, profilesWhat, () => groups.value.length === 0)

const large = computed(() => {
  const total = props.open.data.value?.total
  return total !== undefined && findingsPerSeat(judged.map(judgement => countsOf(total)[judgement])) > 1
})

const rows = computed(() => {
  const counted = groups.value.map(group => ({ group, counts: countsOf(group) }))
  const most = Math.max(0, ...counted.map(({ counts }) => judged.reduce((sum, judgement) => sum + counts[judgement], 0)))
  return counted.map(({ group, counts }) => ({
    key: group.key,
    name: group.label,
    counts,
    most,
    label: `${shownText(group.label)}: ${countsWords(counts)}`,
    waiting: waitingOf(group.undecided.count, group.open.count, group.suppressed.count),
    open: filterLink(group.open.filter, router),
    undecided: group.undecided.count > 0 ? filterLink(group.undecided.filter, router) : undefined,
  }))
})

const description = computed(() => {
  const top = groups.value.reduce<typeof groups.value[number] | undefined>((best, group) => best === undefined || group.undecided.count > best.undecided.count ? group : best, undefined)
  return openDescription(top?.label, top?.undecided.count ?? 0, top?.open.count ?? 0)
})

const table = computed(() => openTable('profile', groups.value, router))
</script>

<template>
  <ChartFrame
    :title="partTitles.profiles"
    :description="description"
    :caption="graphCaptions.open"
    :as-of="open.data.value?.asOf ?? ''"
    :state="state"
    :error="failure"
    :plot-height="132"
    :waiting="profilesWhat"
    surface="none"
    @reload="open.reload()"
  >
    <template #chart>
      <ul class="flex flex-col gap-3">
        <li v-for="row in rows" :key="row.key" data-profile>
          <div class="mb-1 flex flex-wrap items-center justify-between gap-x-3 text-sm">
            <component :is="row.open ? RouterLink : 'span'" data-name :to="row.open" class="inline-flex min-h-6 min-w-0 items-center font-semibold text-inherit wrap-anywhere">
              <ShownText :text="row.name" />
            </component>
            <component :is="row.undecided ? RouterLink : 'span'" data-waiting :to="row.undecided" :aria-label="row.undecided ? waitingIn(row.waiting, row.name) : undefined" class="ml-auto inline-flex min-h-6 items-center text-muted-foreground">
              {{ row.waiting }}
            </component>
          </div>
          <StateBar v-if="large" :counts="row.counts" :max="row.most" :label="row.label" />
          <SeatRow v-else :counts="row.counts" />
        </li>
      </ul>
    </template>
    <template #empty>
      <p class="text-muted-foreground">
        {{ graphEmpty.open.title }}
      </p>
    </template>
    <template #table>
      <!-- Seven columns in a narrow aside: closer cells, and headings that may take two lines. -->
      <div data-profile-table class="[&_:is(th,td)]:px-1.5 [&_:is(th,td):first-child]:pl-0 [&_:is(th,td):last-child]:pr-0 [&_th]:whitespace-normal">
        <ChartTable :caption="partTitles.profiles" :columns="table.columns" :rows="table.rows" />
      </div>
    </template>
  </ChartFrame>
</template>
