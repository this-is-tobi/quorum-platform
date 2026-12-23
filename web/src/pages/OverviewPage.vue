<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import JudgementTime from '~/components/charts/graphs/JudgementTime.vue'
import OpenByJudgement from '~/components/charts/graphs/OpenByJudgement.vue'
import UndecidedAge from '~/components/charts/graphs/UndecidedAge.vue'
import FirstRun from '~/components/FirstRun.vue'
import NeedsAttention from '~/components/NeedsAttention.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ProjectTable from '~/components/ProjectTable.vue'
import StatTile from '~/components/StatTile.vue'
import { Button } from '~/components/ui/button'
import { loadWords } from '~/composables/useLoad'
import { useNoRunYet } from '~/composables/useNoRunYet'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useStats } from '~/composables/useStats'
import { filterLink } from '~/lib/filters'
import { signInBy } from '~/lib/words/first-run'
import { proposalsLine } from '~/lib/words/identity'
import {
  allProjects,
  medianLine,
  noValue,
  openTheFindings,
  overviewTileLabels,
  overviewTitle,
  overviewWhat,
  projectsAsOf,
  projectsTitle,
  proposalsWhat,
  runsLine,
  staleLine,
  undecidedLine,
} from '~/lib/words/overview'
import { addProject } from '~/lib/words/projects'
import { count } from '~/lib/words/values'

/**
 * The overview (the design's 5.1): four tiles read from the organization's summary, the open findings by project,
 * the age of the undecided ones and the time to a first judgement across projects, what needs attention first,
 * and the projects with the most undecided findings. While the organization has no project it is the first
 * run's page, which says how to add one, and which stays the page, with its first step done, until the move to the new project's
 * dashboard is made, so that the overview is never drawn with the figures read before the project was there, `0 projects`. The counts across projects are text until the findings of every project have
 * a page to open; a project's name opens its dashboard. The projects card lists the projects that take results,
 * never the archived ones, which the organization's figures leave out too. Each card loads and fails on its own, the tiles' one read
 * says its failure once (as the dashboard's does), and the list of projects is the shell's, never read again here. Under what needs
 * attention is one line of how people answered the platform's proposals that a finding an edit moved is the same as another.
 */
const router = useRouter()
const projects = useProjects()
const { can, config } = useSession()
const { noRun } = useNoRunYet()

const stats = useStats('/v1/stats/summary', () => ({}))
const summary = computed(() => stats.data.value ?? undefined)
const state = computed<'loading' | 'error' | 'ready'>(() => stats.error.value !== undefined ? 'error' : summary.value === undefined ? 'loading' : 'ready')
const tileState = computed<'loading' | 'ready'>(() => summary.value === undefined ? 'loading' : 'ready')
const failure = computed(() => stats.error.value === undefined ? '' : loadWords(overviewWhat, { error: stats.error.value, pending: false, slow: false }))

// The proposals' measure is a line of its own, read on its own: it fails alone, and says nothing for a platform that made no proposal.
const measure = useStats('/v1/stats/proposals', () => ({}))
const measureLine = computed(() => measure.data.value === null ? undefined : proposalsLine(measure.data.value))
const measureFailure = computed(() => measure.error.value === undefined ? '' : loadWords(proposalsWhat, { error: measure.error.value, pending: false, slow: false }))

// True from the submit that adds the first project to the end of the move to its dashboard.
const adding = ref(false)
const welcome = computed(() => projects.list.value?.length === 0 || adding.value)
const signIn = computed(() => signInBy(config.value))
const hasProjectsPage = computed(() => router.hasRoute('projects'))

interface Tile {
  key: string
  label: string
  value: string
  line?: string
  action?: string
  to?: ReturnType<typeof filterLink>
}

// A count of nothing has no findings to open: its tile is text.
function linkWhenAny(found: number, filter: Parameters<typeof filterLink>[0]) {
  return found > 0 ? filterLink(filter, router) : undefined
}

const tiles = computed<Tile[]>(() => {
  const read = summary.value
  // A figure no run reached is not a zero: the tiles read a dash until a run comes to a project.
  if (read === undefined || noRun.value) {
    return Object.entries(overviewTileLabels).map(([key, label]) => ({ key, label, value: noValue }))
  }
  return [
    { key: 'undecided', label: overviewTileLabels.undecided, value: count(read.undecided.count), line: undecidedLine(read.open.count, read.suppressed), action: openTheFindings, to: linkWhenAny(read.undecided.count, read.undecided.filter) },
    { key: 'judged', label: overviewTileLabels.judged, value: count(read.judgedLast7Days), line: medianLine(read.medianDecisionMs) },
    { key: 'stale', label: overviewTileLabels.stale, value: count(read.noDecisionAfter14Days.count), line: staleLine(read.noDecisionAfter14Days.of), to: linkWhenAny(read.noDecisionAfter14Days.count, read.noDecisionAfter14Days.filter) },
    { key: 'runs', label: overviewTileLabels.runs, value: count(read.runsLast7Days.count), line: runsLine(read.runsLast7Days.withGap, read.runsLast7Days.storedUnread) },
  ]
})
</script>

<template>
  <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" class="mx-auto max-w-2xl py-8" />
  <FirstRun
    v-else-if="welcome && config"
    v-model:busy="adding"
    :is-admin="can('projects.manage')"
    :quorum="config.quorum"
    :sign-in="signIn"
  />
  <section v-else class="flex flex-col gap-6">
    <header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
      <div class="min-w-0">
        <h1 class="text-xl font-semibold tracking-tight">
          {{ overviewTitle }}
        </h1>
        <p v-if="summary" class="mt-1 text-sm text-muted-foreground">
          {{ projectsAsOf(summary.projects, summary.asOf) }}
        </p>
      </div>
      <Button v-if="hasProjectsPage && can('projects.manage')" as-child variant="outline">
        <RouterLink :to="{ name: 'projects', hash: '#add-project' }">
          {{ addProject }}
        </RouterLink>
      </Button>
    </header>

    <ProblemNotice v-if="state === 'error'" :message="failure" @reload="stats.reload()" />
    <div v-else class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <StatTile
        v-for="tile in tiles"
        :key="tile.key"
        data-tile
        :label="tile.label"
        :value="tile.value"
        :line="tile.line"
        :action="tile.action"
        :to="tile.to"
        :state="tileState"
      />
    </div>

    <OpenByJudgement />

    <div class="grid items-start gap-4 lg:grid-cols-2">
      <UndecidedAge />
      <JudgementTime />
    </div>

    <div class="flex flex-col gap-2">
      <NeedsAttention />
      <ProblemNotice v-if="measureFailure" :message="measureFailure" @reload="measure.reload()" />
      <p v-else-if="measureLine" class="px-1 text-sm text-muted-foreground">
        {{ measureLine }}
      </p>
    </div>

    <section v-if="projects.active.value.length > 0" :aria-label="projectsTitle" class="rounded-xl border bg-card text-card-foreground shadow-xs">
      <header class="flex items-center justify-between gap-3 px-5 pt-5 pb-2">
        <h2 class="text-sm/5 font-semibold">
          {{ projectsTitle }}
        </h2>
        <RouterLink v-if="hasProjectsPage" :to="{ name: 'projects' }" class="inline-flex min-h-6 items-center font-medium">
          {{ allProjects }}
        </RouterLink>
      </header>
      <ProjectTable :projects="projects.active.value" variant="overview" :limit="8" />
    </section>
  </section>
</template>
