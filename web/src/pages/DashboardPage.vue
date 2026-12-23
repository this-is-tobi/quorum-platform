<script setup lang="ts">
import { Upload } from '@lucide/vue'
import { computed } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ClaimsHeld from '~/components/charts/graphs/ClaimsHeld.vue'
import JudgementTime from '~/components/charts/graphs/JudgementTime.vue'
import KeptPerRun from '~/components/charts/graphs/KeptPerRun.vue'
import OpenByJudgement from '~/components/charts/graphs/OpenByJudgement.vue'
import UndecidedAge from '~/components/charts/graphs/UndecidedAge.vue'
import FirstSteps from '~/components/FirstSteps.vue'
import LabelsCard from '~/components/LabelsCard.vue'
import NeedsAttention from '~/components/NeedsAttention.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import StatTile from '~/components/StatTile.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import { useAddressProject } from '~/composables/useAddressProject'
import { loadWords } from '~/composables/useLoad'
import { useNow } from '~/composables/useNow'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useStats } from '~/composables/useStats'
import { filterLink } from '~/lib/filters'
import { repositoryLink } from '~/lib/repository'
import { changeLabel, changeLine } from '~/lib/words/change'
import { ciAnchor } from '~/lib/words/ci'
import {
  addCiStep,
  aroundTime,
  defaultBranch,
  emptyDescription,
  emptyTitle,
  headJoin,
  lastRunLine,
  lastRunTile,
  lookingForProject,
  medianLine,
  noSummary,
  nothingUndecided,
  noValue,
  oldestLine,
  oldestValue,
  openLine,
  projectUnchecked,
  settingsLabel,
  staleLine,
  summaryWhat,
  tileLabels,
  unknownProject,
  uploadResult,
} from '~/lib/words/dashboard'
import { repositoryAt } from '~/lib/words/projects'
import { awaitingFirstRun, goToOverview } from '~/lib/words/shell'
import { count, numbered, relativeTime } from '~/lib/words/values'

/**
 * A project's dashboard (the design's 5.3): five tiles read from the project's summary, the graphs of how its
 * findings are judged, how old they are and how often the panel's claims held, how far its labels are, and what needs attention. Each
 * tile is one link to the list it counts, with the filter the platform wrote for it; each graph and the
 * attention card load and fail on their own, so one that fails never hides the rest, and the tiles' one read says
 * its failure once. Under the tiles, a project whose newest pull request run the summary names has one line of what
 * that run changed, linked to the run. A project the list does not hold is said once and never replaced by another. While it is the
 * organization's only project and its own summary says no run was read, the card of steps to a first triage stands on top,
 * with the first step done (the design's 5.11).
 */
const route = useRoute()
const router = useRouter()
const session = useSession()
const projects = useProjects()
const slug = computed(() => String(route.params.project))

// The project's own answer holds the summary: read as every card reads, and read again when the tab comes back to it.
const stats = useStats('/v1/projects/{project}', () => ({ project: slug.value }))
const now = useNow()

// The list may be older than the address: the helper waits for a read of it before it says the project is unknown, and says
// a read that failed is no answer (`unread`).
const address = useAddressProject(slug)
const waiting = computed(() => address.state.value === 'looking')
const unreadList = computed(() => address.state.value === 'unread')
const unknown = computed(() => address.state.value === 'unknown')
const slow = address.slow

const project = computed(() => address.project.value ?? stats.data.value ?? undefined)
const name = computed(() => project.value?.name ?? slug.value)
const repository = computed(() => project.value === undefined ? undefined : repositoryLink(project.value.repository))
const summary = computed(() => stats.data.value?.summary)
const lastRun = computed(() => summary.value?.lastRun)
const change = computed(() => summary.value?.change)

// An answer with no summary is a failure of the read as much as a refusal is.
const problem = computed(() => stats.error.value ?? (stats.data.value !== null && stats.data.value.summary === undefined ? noSummary : undefined))
const state = computed<'loading' | 'error' | 'ready'>(() => problem.value !== undefined ? 'error' : summary.value === undefined ? 'loading' : 'ready')
const tileState = computed<'loading' | 'ready'>(() => summary.value === undefined ? 'loading' : 'ready')
const failure = computed(() => problem.value === undefined ? '' : loadWords(summaryWhat, { error: problem.value, pending: false, slow: false }))

// An archived project takes no result: it has no first steps to show, and no upload to offer.
const archived = computed(() => project.value?.archivedAt !== undefined)
const firstSteps = computed(() => projects.list.value?.length === 1 && address.project.value !== undefined && summary.value !== undefined && lastRun.value === undefined && !archived.value)

// The summary says no run was read: the page then has one next step to show, and no card of what needs attention.
const noRun = computed(() => summary.value !== undefined && lastRun.value === undefined)
const mayUpload = computed(() => session.can('runs.upload', slug.value) && !archived.value)
const hasSettings = computed(() => router.hasRoute('project-settings'))
// The card of the settings where a CI job's trust is set: drawn for the role that manages it, and not for an archived project,
// which takes no result, from CI either.
const ciTarget = computed(() => ({ name: 'project-settings', params: { project: slug.value }, hash: `#${ciAnchor}` }))
const mayAddCi = computed(() => hasSettings.value && session.can('projects.write', slug.value) && !archived.value)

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

// A count of nothing has no findings to open: its tile is text.
function linkWhenAny(found: number, filter: Parameters<typeof filterLink>[0]) {
  return found > 0 ? filterLink(filter, router) : undefined
}

const tiles = computed<Tile[]>(() => {
  const read = summary.value
  if (read === undefined || read.lastRun === undefined) {
    return Object.entries(tileLabels).map(([key, label]) => ({ key, label, value: noValue }))
  }
  const oldest = read.oldestUndecided
  return [
    { key: 'open', label: tileLabels.open, value: count(read.open.total), line: openLine(read.undecided.count, read.unreviewed.count, read.suppressed), to: linkWhenAny(read.open.total, read.open.filter) },
    { key: 'lastRun', label: tileLabels.lastRun, value: numbered(read.lastRun.number), line: tileTimeLine.value, to: { name: 'run', params: { project: slug.value, run: read.lastRun.number } } },
    { key: 'judged', label: tileLabels.judged, value: count(read.judgedLast7Days), line: medianLine(read.triage.medianDecisionMs) },
    oldest === undefined
      ? { key: 'oldest', label: tileLabels.oldest, value: noValue, line: nothingUndecided }
      : { key: 'oldest', label: tileLabels.oldest, value: oldestValue(oldest.days), line: oldestLine(oldest.profile, oldest.level), to: filterLink(oldest.filter, router) },
    { key: 'stale', label: tileLabels.stale, value: count(read.noDecisionAfter14Days.count), line: staleLine(read.noDecisionAfter14Days.of), to: linkWhenAny(read.noDecisionAfter14Days.count, read.noDecisionAfter14Days.filter) },
  ]
})
</script>

<template>
  <section v-if="unknown" class="flex flex-col items-start gap-3">
    <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
      <ShownText :text="unknownProject(slug)" />
    </h1>
    <Button as-child variant="outline" size="sm">
      <RouterLink :to="{ name: 'overview' }">
        {{ goToOverview }}
      </RouterLink>
    </Button>
  </section>
  <section v-else-if="unreadList" class="flex flex-col gap-3">
    <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
      <ShownText :text="slug" />
    </h1>
    <ProblemNotice :message="projectUnchecked(slug)" @reload="address.check()" />
  </section>
  <section v-else-if="waiting" class="flex flex-col gap-3">
    <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
      <ShownText :text="slug" />
    </h1>
    <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
    <p role="status" class="min-h-5 text-sm text-muted-foreground">
      <ShownText v-if="slow" :text="lookingForProject(slug)" />
    </p>
    <Skeleton v-if="slow" class="h-24 w-full" />
  </section>
  <section v-else class="flex flex-col gap-6">
    <header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
      <div class="min-w-0">
        <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
          <ShownText :text="name" />
        </h1>
        <p class="mt-1 text-sm text-muted-foreground">
          <template v-if="project">
            <a v-if="repository" :href="repository.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="inline-flex min-h-6 items-center underline underline-offset-3"><ShownText :text="repositoryAt(repository.host, repository.path)" /></a>
            <ShownText v-else :text="project.repository" />
            <span>{{ headJoin }}</span>
            <ShownText :text="defaultBranch(project.defaultBranch)" />
            <span v-if="summary">{{ headJoin }}</span>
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

    <FirstSteps v-if="firstSteps" added :may-add-ci="mayAddCi">
      <template v-if="mayUpload || mayAddCi" #send>
        <div class="flex flex-wrap gap-2">
          <Button v-if="mayUpload" as-child variant="outline" size="sm">
            <RouterLink :to="{ name: 'upload', params: { project: slug } }">
              {{ uploadResult }}
            </RouterLink>
          </Button>
          <Button v-if="mayAddCi" as-child variant="link" size="sm">
            <RouterLink :to="ciTarget">
              {{ addCiStep }}
            </RouterLink>
          </Button>
        </div>
      </template>
    </FirstSteps>

    <!-- With no run, the next step comes before the tiles, which stay as `—`: the steps card above, or this card. -->
    <Empty v-else-if="noRun" class="rounded-xl border bg-card shadow-xs">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <Upload />
        </EmptyMedia>
        <EmptyTitle>{{ emptyTitle }}</EmptyTitle>
        <EmptyDescription><ShownText :text="emptyDescription(name, mayAddCi)" /></EmptyDescription>
      </EmptyHeader>
      <EmptyContent v-if="mayUpload || mayAddCi">
        <div class="flex flex-wrap justify-center gap-2">
          <Button v-if="mayUpload" as-child variant="outline" size="sm">
            <RouterLink :to="{ name: 'upload', params: { project: slug } }">
              {{ uploadResult }}
            </RouterLink>
          </Button>
          <Button v-if="mayAddCi" as-child variant="link" size="sm">
            <RouterLink :to="ciTarget">
              {{ addCiStep }}
            </RouterLink>
          </Button>
        </div>
      </EmptyContent>
    </Empty>

    <ProblemNotice v-if="state === 'error'" :message="failure" @reload="stats.reload()" />
    <div v-else class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
      <StatTile
        v-for="tile in tiles"
        :key="tile.key"
        data-tile
        :label="tile.label"
        :value="tile.value"
        :line="tile.line"
        :to="tile.to"
        :state="tileState"
      >
        <template v-if="tile.key === 'lastRun' && lastRun" #line>
          <ShownText :text="tileTimeParts[0]" /><RelativeTime :at="lastRun.receivedAt" :now="now" /><ShownText :text="tileTimeParts[1]" />
        </template>
      </StatTile>
    </div>

    <!-- The newest pull request run's change: one link to the run, drawn where the tiles are, and not while they say they did not load. -->
    <p v-if="change && state === 'ready'" data-change class="text-sm">
      <span class="text-muted-foreground">{{ changeLabel }}</span> <RouterLink :to="{ name: 'run', params: { project: slug, run: change.run } }" class="inline-flex min-h-6 items-center underline underline-offset-3">
        {{ changeLine(change.pullRequest, change.new, change.notSeen, change.gaps) }}
      </RouterLink>
    </p>

    <template v-if="!noRun">
      <div class="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_20rem]">
        <div class="flex min-w-0 flex-col gap-4">
          <OpenByJudgement :project="slug" />
          <KeptPerRun :project="slug" />
        </div>
        <NeedsAttention :project="slug" :archived="archived ? { name } : undefined" />
      </div>
      <div class="grid items-start gap-4 lg:grid-cols-2">
        <UndecidedAge :project="slug" />
        <JudgementTime :project="slug" />
      </div>
      <ClaimsHeld :project="slug" />
      <LabelsCard :project="slug" :name="name" :may-label="session.can('decisions.write', slug) && !archived" :may-export="session.can('findings.export', slug)" />
    </template>
  </section>
</template>
