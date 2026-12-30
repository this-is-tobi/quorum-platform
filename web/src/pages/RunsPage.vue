<script setup lang="ts">
import type { components } from '~/types/api'
import { Upload } from '@lucide/vue'
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import RunCost from '~/components/charts/graphs/RunCost.vue'
import RunCoverage from '~/components/charts/graphs/RunCoverage.vue'
import RunMark from '~/components/marks/RunMark.vue'
import PageHead from '~/components/PageHead.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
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
import { sheetGraph } from '~/lib/graph-sheet'
import { runMark } from '~/lib/run-mark'
import { uploadResult } from '~/lib/words/dashboard'
import { coveredAndCost, noRunsYet, runCells, runsColumns, runsLine, runsTable, runsTitle, showMoreRuns } from '~/lib/words/runs'
import { numbered } from '~/lib/words/values'

/**
 * A project's runs (the design's 5.6), the newest first, a page at a time, then what they covered and cost. A row is a
 * run with what it read and who sent it (the person who uploaded it, or what started the CI job that submitted it), its
 * release, when it arrived, its time and tokens, what it kept and how much of that is new, and its state by its mark and
 * in words; it opens the run by the link in its first cell. The platform bounds a page, and the button reads the next one.
 * The page is another project's the moment the address says so: what it drew, and every answer on its way, is dropped.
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

const line = computed(() => counts.value === undefined ? '' : runsLine(counts.value.total, counts.value.storedUnread, counts.value.refused))
const listed = computed(() => !load.pending.value && !load.error.value)
const none = computed(() => listed.value && rows.value.length === 0)
const table = computed(() => runsTable(name.value))
const lines = computed(() => rows.value.map(row => ({ row, cells: runCells(row), mark: runMark(row) })))

const soft = 'text-muted-foreground'
</script>

<template>
  <section class="flex flex-col gap-11">
    <div class="flex flex-col gap-5">
      <PageHead :title="runsTitle">
        <template #lead>
          <p v-if="line">
            {{ line }}
          </p>
        </template>
        <template #actions>
          <Button v-if="mayUpload" as-child>
            <RouterLink :to="{ name: 'upload', params: { project } }">
              {{ uploadResult }}
            </RouterLink>
          </Button>
        </template>
      </PageHead>

      <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
      <p v-else-if="load.words.value" role="status" class="text-sm text-muted-foreground">
        <ShownText :text="load.words.value" />
      </p>

      <Empty v-else-if="none">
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

      <section v-else-if="listed" ref="listing" :aria-label="table.label" class="qp-sheet px-0 py-1.5 text-card-foreground min-[58.75rem]:px-6.5">
        <Table class="qp-stack-wide">
          <TableCaption class="sr-only">
            <ShownText :text="table.caption" />
          </TableCaption>
          <TableHeader>
            <Row>
              <TableHead scope="col">
                {{ runsColumns.run }}
              </TableHead>
              <TableHead scope="col">
                {{ runsColumns.read }}
              </TableHead>
              <TableHead scope="col">
                {{ runsColumns.quorum }}
              </TableHead>
              <TableHead scope="col">
                {{ runsColumns.when }}
              </TableHead>
              <TableHead scope="col" class="text-right">
                {{ runsColumns.took }}
              </TableHead>
              <TableHead scope="col" class="pl-7">
                {{ runsColumns.tokens }}
              </TableHead>
              <TableHead scope="col" class="text-right">
                {{ runsColumns.kept }}
              </TableHead>
              <TableHead scope="col" class="text-right">
                {{ runsColumns.new }}
              </TableHead>
              <TableHead scope="col" class="pl-7">
                {{ runsColumns.state }}
              </TableHead>
            </Row>
          </TableHeader>
          <TableBody>
            <Row v-for="{ row, cells, mark } in lines" :key="row.number" class="h-(--qp-row)">
              <TableHead scope="row">
                <RouterLink :to="{ name: 'run', params: { project, run: row.number } }" class="inline-flex min-h-6 min-w-6 items-center font-semibold underline underline-offset-3">
                  {{ numbered(row.number) }}
                </RouterLink>
              </TableHead>
              <TableCell :data-label="runsColumns.read" class="whitespace-normal wrap-anywhere">
                <div>
                  <!-- A source that is missing is a sign or a word, and in the code's face its dash reads as a hyphen. -->
                  <ShownText :text="cells.source" class="block" :class="cells.quiet.source ? soft : 'font-mono'" />
                  <ShownText :text="cells.sender" class="block text-muted-foreground" />
                </div>
              </TableCell>
              <TableCell :data-label="runsColumns.quorum">
                <ShownText :text="row.quorumVersion" class="font-mono" />
              </TableCell>
              <TableCell :data-label="runsColumns.when">
                <RelativeTime :at="row.receivedAt" :now="now" />
              </TableCell>
              <TableCell :data-label="runsColumns.took" class="text-right tabular-nums" :class="cells.quiet.took && soft">
                {{ cells.took }}
              </TableCell>
              <TableCell :data-label="runsColumns.tokens" class="pl-7" :class="cells.quiet.tokens && soft">
                {{ cells.tokens }}
              </TableCell>
              <TableCell :data-label="runsColumns.kept" class="text-right tabular-nums" :class="cells.quiet.kept && soft">
                {{ cells.kept }}
              </TableCell>
              <TableCell :data-label="runsColumns.new" class="text-right tabular-nums" :class="cells.quiet.new && soft">
                {{ cells.new }}
              </TableCell>
              <TableCell :data-label="runsColumns.state" class="pl-7">
                <span class="inline-flex items-baseline gap-2">
                  <RunMark :state="mark" class="self-center" />
                  {{ cells.state }}
                </span>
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
    </div>

    <!-- Held back while the list is read, or they stand where the table will be and then jump down; their reads go on. -->
    <section v-if="!none" v-show="!load.pending.value" class="min-w-0">
      <h2 class="qp-heading mb-3">
        {{ coveredAndCost }}
      </h2>
      <div class="qp-sheet grid px-4 sm:px-7 min-[58.75rem]:grid-cols-2">
        <RunCost :project="project" level="h3" surface="within" :class="sheetGraph" />
        <RunCoverage :project="project" level="h3" surface="within" :class="sheetGraph" />
      </div>
    </section>
  </section>
</template>
