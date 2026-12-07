<script setup lang="ts">
import { computed, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ClaimsHeld from '~/components/charts/graphs/ClaimsHeld.vue'
import JudgementTime from '~/components/charts/graphs/JudgementTime.vue'
import KeptPerRun from '~/components/charts/graphs/KeptPerRun.vue'
import OpenByJudgement from '~/components/charts/graphs/OpenByJudgement.vue'
import UndecidedAge from '~/components/charts/graphs/UndecidedAge.vue'
import NeedsAttention from '~/components/NeedsAttention.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import StatTile from '~/components/StatTile.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from '~/components/ui/empty'
import { loadWords, useLoad } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { api } from '~/lib/api'
import { filterLink } from '~/lib/filters'
import { repositoryLink } from '~/lib/repository'
import {
  aroundTime,
  defaultBranch,
  emptyDescription,
  emptyTitle,
  headJoin,
  lastRunLine,
  lastRunTile,
  lastRunValue,
  medianLine,
  noSummary,
  nothingUndecided,
  noValue,
  oldestLine,
  oldestValue,
  openLine,
  settingsLabel,
  staleLine,
  summaryWhat,
  tileLabels,
  uploadResult,
} from '~/lib/words/dashboard'
import { awaitingFirstRun } from '~/lib/words/shell'
import { count, relativeTime } from '~/lib/words/values'

/**
 * A project's dashboard (the design's 5.3): five tiles read from the project's summary, the graphs of how its
 * findings are judged, how old they are and how often the panel's claims held, and what needs attention. Each
 * tile is one link to the list it counts, with the filter the platform wrote for it; each graph and the
 * attention card load and fail on their own, so one that fails never hides the rest.
 */
const route = useRoute()
const router = useRouter()
const session = useSession()
const projects = useProjects()
const slug = computed(() => String(route.params.project))

const load = useLoad(summaryWhat, async () => {
  const { data } = await api.GET('/v1/projects/{project}', { params: { path: { project: slug.value } } })
  if (data?.summary === undefined) {
    throw new Error(noSummary)
  }
  return { project: data, summary: data.summary, now: new Date() }
})

watch(slug, () => {
  load.data.value = undefined
  void load.reload()
})

const project = computed(() => projects.list.value?.find(listed => listed.slug === slug.value) ?? load.data.value?.project)
const name = computed(() => project.value?.name ?? slug.value)
const repository = computed(() => project.value === undefined ? undefined : repositoryLink(project.value.repository))
const summary = computed(() => load.data.value?.summary)
const now = computed(() => load.data.value?.now ?? new Date())
const lastRun = computed(() => summary.value?.lastRun)

const state = computed<'loading' | 'error' | 'ready'>(() => load.error.value !== undefined ? 'error' : summary.value === undefined ? 'loading' : 'ready')
const failure = computed(() => load.error.value === undefined ? '' : loadWords(summaryWhat, { error: load.error.value, pending: false, slow: false }))

const mayUpload = computed(() => session.can('runs.upload'))
const hasSettings = computed(() => router.hasRoute('project-settings'))

const runTime = computed(() => lastRun.value === undefined ? '' : relativeTime(lastRun.value.receivedAt, now.value))
const runLine = computed(() => lastRun.value === undefined ? '' : aroundTime(lastRunLine(lastRun.value.number, lastRun.value.head, runTime.value, lastRun.value.view), runTime.value))
const tileTimeLine = computed(() => lastRun.value === undefined ? '' : lastRunTile(runTime.value, lastRun.value.kept, lastRun.value.gaps))
const tileTimeParts = computed(() => aroundTime(tileTimeLine.value, runTime.value))

interface Tile {
  key: string
  label: string
  value: string
  line?: string
  to?: ReturnType<typeof filterLink>
}

const tiles = computed<Tile[]>(() => {
  const read = summary.value
  if (read === undefined || read.lastRun === undefined) {
    return Object.entries(tileLabels).map(([key, label]) => ({ key, label, value: noValue }))
  }
  const oldest = read.oldestUndecided
  return [
    { key: 'open', label: tileLabels.open, value: count(read.open.total), line: openLine(read.undecided.count, read.unreviewed.count), to: filterLink(read.open.filter, router) },
    { key: 'lastRun', label: tileLabels.lastRun, value: lastRunValue(read.lastRun.number), line: tileTimeLine.value, to: { name: 'run', params: { project: slug.value, run: read.lastRun.number } } },
    { key: 'judged', label: tileLabels.judged, value: count(read.judgedLast7Days), line: medianLine(read.triage.medianDecisionMs) },
    oldest === undefined
      ? { key: 'oldest', label: tileLabels.oldest, value: noValue, line: nothingUndecided }
      : { key: 'oldest', label: tileLabels.oldest, value: oldestValue(oldest.days), line: oldestLine(oldest.profile, oldest.level), to: filterLink(oldest.filter, router) },
    { key: 'stale', label: tileLabels.stale, value: count(read.noDecisionAfter14Days.count), line: staleLine(read.noDecisionAfter14Days.of), to: filterLink(read.noDecisionAfter14Days.filter, router) },
  ]
})
</script>

<template>
  <section class="mx-auto flex max-w-7xl flex-col gap-5 py-4">
    <header class="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
      <div class="min-w-0">
        <h1 class="text-2xl font-semibold tracking-tight wrap-anywhere">
          <ShownText :text="name" />
        </h1>
        <p class="mt-1 text-sm text-muted-foreground">
          <template v-if="project">
            <a v-if="repository" :href="repository.href" rel="noopener noreferrer" class="inline-flex min-h-6 items-center"><ShownText :text="repository.label" /></a>
            <ShownText v-else :text="project.repository" />
            <span>{{ headJoin }}</span>
            <ShownText :text="defaultBranch(project.defaultBranch)" />
            <span>{{ headJoin }}</span>
          </template>
          <template v-if="lastRun">
            <ShownText :text="runLine[0]" /><RelativeTime :at="lastRun.receivedAt" :now="now" /><ShownText :text="runLine[1]" />
          </template>
          <span v-else-if="summary">{{ awaitingFirstRun }}</span>
        </p>
      </div>
      <div class="flex flex-wrap gap-2">
        <Button v-if="mayUpload" as-child>
          <RouterLink :to="{ name: 'upload', params: { project: slug } }">
            {{ uploadResult }}
          </RouterLink>
        </Button>
        <Button v-if="hasSettings" as-child variant="outline">
          <RouterLink :to="{ name: 'project-settings', params: { project: slug } }">
            {{ settingsLabel }}
          </RouterLink>
        </Button>
      </div>
    </header>

    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-5">
      <StatTile
        v-for="tile in tiles"
        :key="tile.key"
        data-tile
        :label="tile.label"
        :value="tile.value"
        :line="tile.line"
        :to="tile.to"
        :state="state"
        :error="failure"
        @reload="load.reload()"
      >
        <template v-if="tile.key === 'lastRun' && lastRun" #line>
          <ShownText :text="tileTimeParts[0]" /><RelativeTime :at="lastRun.receivedAt" :now="now" /><ShownText :text="tileTimeParts[1]" />
        </template>
      </StatTile>
    </div>

    <Empty v-if="summary && !lastRun" class="rounded-xl border bg-card">
      <EmptyHeader>
        <EmptyTitle>{{ emptyTitle }}</EmptyTitle>
        <EmptyDescription><ShownText :text="emptyDescription(name)" /></EmptyDescription>
      </EmptyHeader>
      <EmptyContent v-if="mayUpload">
        <Button as-child variant="outline" size="sm">
          <RouterLink :to="{ name: 'upload', params: { project: slug } }">
            {{ uploadResult }}
          </RouterLink>
        </Button>
      </EmptyContent>
    </Empty>

    <div class="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_20rem]">
      <div v-if="!summary || lastRun" class="flex min-w-0 flex-col gap-5">
        <OpenByJudgement :project="slug" />
        <KeptPerRun :project="slug" />
      </div>
      <NeedsAttention :project="slug" :class="!summary || lastRun ? '' : 'xl:col-start-2'" />
    </div>

    <template v-if="!summary || lastRun">
      <div class="grid items-start gap-5 lg:grid-cols-2">
        <UndecidedAge :project="slug" />
        <JudgementTime :project="slug" />
      </div>
      <ClaimsHeld :project="slug" />
    </template>
  </section>
</template>
