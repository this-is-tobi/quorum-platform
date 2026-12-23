<script setup lang="ts">
import type { components } from '~/types/api'
import { Clock, OctagonX, TriangleAlert, Upload } from '@lucide/vue'
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import RunCost from '~/components/charts/graphs/RunCost.vue'
import RunCoverage from '~/components/charts/graphs/RunCoverage.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { Badge } from '~/components/ui/badge'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useLoad } from '~/composables/useLoad'
import { useLoadMore } from '~/composables/useLoadMore'
import { useNow } from '~/composables/useNow'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { api } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { uploadResult } from '~/lib/words/dashboard'
import { noRunsYet, runCells, runsColumns, runsLine, runsNone, runsTable, runsTitle, showMoreRuns, statusBadge } from '~/lib/words/runs'
import { numbered } from '~/lib/words/values'

/**
 * A project's runs (the design's 5.6): the time and tokens of each run beside its coverage, then the runs, the newest
 * first, a page at a time. A row is a run with where its diff came from, its release, who sent it (the person who uploaded it, or
 * what started the CI job that submitted it), when it arrived, what it kept, its
 * gaps, its time and its tokens, and opens the run by the link in its first cell; a run stored and not read, or refused
 * when it was read, says so in a badge. The platform bounds a page, and the button reads the next one. The page is
 * another project's the moment the address says so: what it drew, and every answer on its way, is dropped.
 */
type Page = components['schemas']['RunPage']

const route = useRoute()
const session = useSession()
const projects = useProjects()
const project = computed(() => String(route.params.project))
const known = computed(() => projects.list.value?.find(listed => listed.slug === project.value))
// The project as the rest of the app names it, or its slug until the shell's list is read.
const name = computed(() => known.value?.name ?? project.value)
const archived = computed(() => known.value?.archivedAt !== undefined)
const mayUpload = computed(() => session.can('runs.upload', project.value) && !archived.value)

const rows = shallowRef<Page['rows']>([])
const next = ref<string>()
const counts = ref<Page['counts']>()
const more = useLoadMore('more runs')
const listing = useTemplateRef<HTMLElement>('listing')
const now = useNow()
// Counts the readings of the first page, so that the end of one that another replaced says nothing to the next pages.
let readings = 0

async function fetchRuns(cursor?: string): Promise<Page> {
  const { data } = await api.GET('/v1/projects/{project}/runs', { params: { path: { project: project.value }, query: { cursor } } })
  if (data === undefined) {
    throw new Error('the platform answered the runs with nothing')
  }
  return data
}

const load = useLoad('the runs', async () => {
  const mine = ++readings
  // A next page asked for until the list is read is the list's: it waits for the cursor of the list that is read.
  more.rereading()
  try {
    return await fetchRuns()
  } catch (failure) {
    if (mine === readings) {
      more.reset()
    }
    throw failure
  }
})

// The list is drawn from the answer `useLoad` kept: one a newer reading replaced never reaches it.
watch(load.data, (page) => {
  if (page === undefined) {
    return
  }
  rows.value = page.rows
  next.value = page.next
  counts.value = page.counts
  more.reset()
})

watch(project, () => {
  rows.value = []
  next.value = undefined
  counts.value = undefined
  more.rereading()
  void load.reload()
})

// The button that asked for the last page leaves with it: the focus goes to the first row the page added, as the queue's does.
async function focusRow(index: number) {
  await nextTick()
  if (focusLost()) {
    listing.value?.querySelectorAll<HTMLElement>('tbody th[scope="row"] a')[index]?.focus()
  }
}

function readMore() {
  return more.run(async () => {
    const cursor = next.value
    return cursor === undefined ? undefined : fetchRuns(cursor)
  }, (page) => {
    if (page !== undefined) {
      const firstAdded = rows.value.length
      rows.value = [...rows.value, ...page.rows]
      next.value = page.next
      void focusRow(firstAdded)
    }
  })
}

const line = computed(() => counts.value === undefined ? '' : runsLine(name.value, counts.value.total, counts.value.storedUnread, counts.value.refused))
const listed = computed(() => !load.pending.value && !load.error.value)
const none = computed(() => listed.value && rows.value.length === 0)
const table = computed(() => runsTable(name.value))
const lines = computed(() => rows.value.map(row => ({ row, cells: runCells(row), badge: statusBadge(row.status) })))

const heading = 'text-muted-foreground text-xs/4 font-medium tracking-[0.04em] uppercase'
const quiet = 'text-muted-foreground'
</script>

<template>
  <section class="flex flex-col gap-6">
    <header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
      <div class="min-w-0">
        <h1 class="text-xl font-semibold tracking-tight">
          {{ runsTitle }}
        </h1>
        <p v-if="line" class="mt-1 text-sm text-muted-foreground">
          <ShownText :text="line" />
        </p>
      </div>
      <Button v-if="mayUpload" as-child variant="outline">
        <RouterLink :to="{ name: 'upload', params: { project } }">
          <Upload aria-hidden="true" />
          {{ uploadResult }}
        </RouterLink>
      </Button>
    </header>

    <div v-if="!none" class="grid items-start gap-4 lg:grid-cols-2">
      <RunCost :project="project" />
      <RunCoverage :project="project" />
    </div>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="load.words.value" role="status" class="text-sm text-muted-foreground">
      <ShownText :text="load.words.value" />
    </p>

    <Empty v-else-if="none" class="rounded-xl border bg-card shadow-xs">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <Upload />
        </EmptyMedia>
        <EmptyTitle>{{ noRunsYet.title }}</EmptyTitle>
        <EmptyDescription>{{ noRunsYet.description }}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent v-if="mayUpload">
        <Button as-child variant="outline" size="sm">
          <RouterLink :to="{ name: 'upload', params: { project } }">
            {{ uploadResult }}
          </RouterLink>
        </Button>
      </EmptyContent>
    </Empty>

    <section v-else-if="listed" ref="listing" :aria-label="table.label" class="rounded-xl border bg-card text-card-foreground shadow-xs">
      <Table class="qp-stack">
        <TableCaption class="sr-only">
          <ShownText :text="table.caption" />
        </TableCaption>
        <TableHeader>
          <Row>
            <TableHead scope="col" :class="heading">
              {{ runsColumns.run }}
            </TableHead>
            <TableHead scope="col" :class="heading">
              {{ runsColumns.source }}
            </TableHead>
            <TableHead scope="col" :class="heading">
              {{ runsColumns.quorum }}
            </TableHead>
            <TableHead scope="col" :class="heading">
              {{ runsColumns.provenance }}
            </TableHead>
            <TableHead scope="col" :class="heading">
              {{ runsColumns.received }}
            </TableHead>
            <TableHead scope="col" :class="heading">
              {{ runsColumns.kept }}
            </TableHead>
            <TableHead scope="col" :class="heading">
              {{ runsColumns.gaps }}
            </TableHead>
            <TableHead scope="col" class="text-right" :class="heading">
              {{ runsColumns.took }}
            </TableHead>
            <TableHead scope="col" :class="heading">
              {{ runsColumns.tokens }}
            </TableHead>
            <TableHead scope="col" :class="heading">
              <span class="sr-only">{{ runsColumns.status }}</span>
            </TableHead>
          </Row>
        </TableHeader>
        <TableBody>
          <Row v-for="{ row, cells, badge } in lines" :key="row.number" class="h-(--qp-row)">
            <TableHead scope="row">
              <RouterLink :to="{ name: 'run', params: { project, run: row.number } }" class="inline-flex min-h-6 min-w-6 items-center text-foreground hover:text-link">
                {{ numbered(row.number) }}
              </RouterLink>
            </TableHead>
            <TableCell :data-label="runsColumns.source" class="font-mono whitespace-nowrap" :class="cells.source === '' && quiet">
              <ShownText :text="cells.source === '' ? runsNone.dash : cells.source" />
            </TableCell>
            <TableCell :data-label="runsColumns.quorum" class="font-mono">
              <ShownText :text="row.quorumVersion" />
            </TableCell>
            <TableCell :data-label="runsColumns.provenance" class="whitespace-normal wrap-anywhere">
              <ShownText :text="cells.provenance" />
            </TableCell>
            <TableCell :data-label="runsColumns.received" class="whitespace-nowrap">
              <RelativeTime :at="row.receivedAt" :now="now" />
            </TableCell>
            <TableCell :data-label="runsColumns.kept" :class="cells.quiet.kept && quiet">
              {{ cells.kept }}
            </TableCell>
            <TableCell :data-label="runsColumns.gaps" :class="cells.quiet.gaps && quiet">
              <span v-if="cells.gaps.count > 0" class="inline-flex items-center gap-1">
                <TriangleAlert class="size-3.5 text-(--qp-status-warning)" aria-hidden="true" />
                {{ cells.gaps.text }}
              </span>
              <template v-else>
                {{ cells.gaps.text }}
              </template>
            </TableCell>
            <TableCell :data-label="runsColumns.took" class="text-right tabular-nums" :class="cells.quiet.took && quiet">
              {{ cells.took }}
            </TableCell>
            <TableCell :data-label="runsColumns.tokens" class="whitespace-nowrap" :class="cells.quiet.tokens && quiet">
              {{ cells.tokens }}
            </TableCell>
            <TableCell :data-label="badge ? runsColumns.status : undefined">
              <Badge v-if="badge" variant="status" :tone="badge.tone">
                <Clock v-if="badge.icon === 'clock'" aria-hidden="true" />
                <OctagonX v-else aria-hidden="true" />
                {{ badge.label }}
              </Badge>
            </TableCell>
          </Row>
        </TableBody>
      </Table>
    </section>

    <div v-if="listed && next" class="flex flex-col items-center gap-2">
      <Button variant="outline" :busy="more.pending.value" @click="readMore">
        {{ showMoreRuns }}
      </Button>
      <p v-if="more.words.value" role="status" class="text-sm text-muted-foreground">
        <ShownText :text="more.words.value" />
      </p>
    </div>
  </section>
</template>
