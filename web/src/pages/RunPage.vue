<script setup lang="ts">
import { Clock, Download, OctagonX, SearchX } from '@lucide/vue'
import { computed, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { percent } from '~/components/charts/scale'
import PagerLine from '~/components/PagerLine.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RunProvenance from '~/components/RunProvenance.vue'
import ShownText from '~/components/ShownText.vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import { TableRow as Row, Table, TableBody, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { runQueue } from '~/lib/filters'
import { coverageWords, profileColumns, runPage, runTitle, runWords } from '~/lib/words/run'
import { pageNames } from '~/lib/words/shell'
import { numbered } from '~/lib/words/values'

/**
 * A run (the design's 5.7): who sent it and how (a CI job's claims, with their links to the forge, in a line of their own), when it ran, then cards: each profile with its stages, the files it
 * covered as counts and one bar in the count ramp, and what adapted, the lanes, the tokens, the calls, the gaps, what was
 * left out, the flags and the related code, in the result's own numbers. A run stored and not read says so in a warning,
 * and offers the result to download; a run refused when it was read says why, in the title of the problem the read met.
 * The page is another run's the moment the address says so: what it drew is dropped, and so is every answer on its way.
 */
const route = useRoute()
const { config } = useSession()

const project = computed(() => String(route.params.project))
const number = computed(() => Number(route.params.run))

const load = useLoad(runPage.loading, async () => {
  const { data } = await api.GET('/v1/projects/{project}/runs/{run}', { params: { path: { project: project.value, run: number.value } } })
  if (data === undefined) {
    throw new Error('the platform answered the run with nothing')
  }
  return data
})

watch([project, number], () => {
  load.data.value = undefined
  void load.reload()
})

const notFound = computed(() => load.error.value instanceof ApiProblem && load.error.value.status === 404)
const run = computed(() => load.error.value === undefined ? load.data.value : undefined)
const words = computed(() => run.value === undefined ? undefined : runWords(run.value, { quorum: config.value?.quorum ?? { first: '', last: '' } }))
const coverage = computed(() => run.value === undefined ? undefined : coverageWords(run.value))
const download = computed(() => `/v1/projects/${encodeURIComponent(project.value)}/runs/${number.value}/result`)

// The bar of the files, in the shares of the whole: each piece in its place of the count ramp.
const bar = computed(() => {
  const shares = coverage.value?.bar
  const total = shares === undefined ? 0 : shares.whole + shares.part + shares.left
  if (shares === undefined || total === 0) {
    return []
  }
  let from = 0
  return ([['ramp-3', shares.whole], ['ramp-2', shares.part], ['ramp-1', shares.left]] as const).flatMap(([mark, value]) => {
    const piece = { mark, x: percent(from / total), width: percent(value / total) }
    from += value
    return value === 0 ? [] : [piece]
  })
})

const card = 'qp-sheet p-5 text-card-foreground'
const cardTitle = 'qp-heading mb-3'
const heading = 'text-muted-foreground text-xs/4 font-medium tracking-[0.04em] uppercase'
</script>

<template>
  <section class="flex flex-col gap-6">
    <PagerLine v-if="!notFound" :back="{ label: pageNames.runs, to: { name: 'runs', params: { project } } }" :here="numbered(number)" />
    <Empty v-if="notFound">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <SearchX />
        </EmptyMedia>
        <EmptyTitle>{{ runPage.noSuchRun.title }}</EmptyTitle>
      </EmptyHeader>
      <EmptyContent>
        <Button as-child variant="outline" size="sm">
          <RouterLink :to="{ name: 'runs', params: { project } }">
            {{ runPage.noSuchRun.back }}
          </RouterLink>
        </Button>
      </EmptyContent>
    </Empty>
    <ProblemNotice v-else-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <template v-else-if="!run || !words">
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="load.slow.value" :text="load.words.value" />
      </p>
      <Skeleton v-if="load.slow.value" class="h-32 w-full" />
    </template>

    <template v-else>
      <header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
        <div class="min-w-0">
          <h1 class="qp-title">
            {{ runTitle(run.number) }}
          </h1>
          <p v-if="words.about" class="mt-1 text-sm text-muted-foreground wrap-anywhere">
            <ShownText :text="words.about" />
          </p>
          <RunProvenance v-if="run.provenance === 'ci' && run.claims" :claims="run.claims" />
          <p v-if="words.facts" class="mt-1 text-sm text-muted-foreground wrap-anywhere">
            <ShownText :text="words.facts" />
          </p>
        </div>
        <div v-if="run.status === 'read'" class="flex flex-wrap gap-2">
          <Button as-child variant="outline">
            <RouterLink :to="{ name: 'queue', params: { project }, query: runQueue(run.number) }">
              {{ runPage.findings }}
            </RouterLink>
          </Button>
          <Button as-child variant="outline">
            <a :href="download" download>
              <Download aria-hidden="true" />
              {{ runPage.download }}
            </a>
          </Button>
        </div>
      </header>

      <Alert v-if="run.status === 'stored-unread'" class="[&>svg]:text-(--qp-undecided)">
        <Clock aria-hidden="true" />
        <AlertDescription>
          <p class="wrap-anywhere">
            <ShownText :text="words.head" />
          </p>
          <Button as-child variant="outline" size="sm" class="mt-2">
            <a :href="download" download>
              <Download aria-hidden="true" />
              {{ runPage.download }}
            </a>
          </Button>
        </AlertDescription>
      </Alert>
      <Alert v-else-if="run.status === 'refused'" class="[&>svg]:text-(--qp-true)">
        <OctagonX aria-hidden="true" />
        <AlertDescription>
          <p class="wrap-anywhere">
            <ShownText :text="words.head" />
          </p>
        </AlertDescription>
      </Alert>

      <template v-else>
        <section v-if="words.profiles.length > 0" :class="card" aria-labelledby="run-profiles">
          <h2 id="run-profiles" :class="cardTitle">
            {{ runPage.profiles }}
          </h2>
          <Table class="qp-stack">
            <TableHeader>
              <Row>
                <TableHead scope="col" :class="heading">
                  {{ profileColumns.profile }}
                </TableHead>
                <TableHead scope="col" :class="heading">
                  {{ profileColumns.research }}
                </TableHead>
                <TableHead scope="col" :class="heading">
                  {{ profileColumns.panel }}
                </TableHead>
                <TableHead scope="col" class="text-right" :class="heading">
                  {{ profileColumns.kept }}
                </TableHead>
                <TableHead scope="col" class="text-right" :class="heading">
                  {{ profileColumns.discarded }}
                </TableHead>
                <TableHead scope="col" class="text-right" :class="heading">
                  {{ profileColumns.unreviewed }}
                </TableHead>
              </Row>
            </TableHeader>
            <TableBody>
              <template v-for="profile in words.profiles" :key="profile.profile">
                <Row class="h-(--qp-row)" :class="(profile.stages || profile.recovered) && 'border-b-0'">
                  <TableHead scope="row">
                    <ShownText :text="profile.profile" />
                  </TableHead>
                  <TableCell :data-label="profileColumns.research">
                    {{ profile.research }}
                  </TableCell>
                  <TableCell :data-label="profileColumns.panel">
                    {{ profile.panel }}
                  </TableCell>
                  <TableCell :data-label="profileColumns.kept" class="text-right tabular-nums">
                    {{ profile.kept }}
                  </TableCell>
                  <TableCell :data-label="profileColumns.discarded" class="text-right tabular-nums">
                    {{ profile.discarded }}
                  </TableCell>
                  <TableCell :data-label="profileColumns.unreviewed" class="text-right tabular-nums">
                    {{ profile.unreviewed }}
                  </TableCell>
                </Row>
                <Row v-if="profile.stages || profile.recovered">
                  <TableCell colspan="6" class="pt-0 text-muted-foreground wrap-anywhere whitespace-normal">
                    <p v-if="profile.stages">
                      <ShownText :text="profile.stages" />
                    </p>
                    <p v-if="profile.recovered">
                      <ShownText :text="profile.recovered" />
                    </p>
                  </TableCell>
                </Row>
              </template>
            </TableBody>
          </Table>
        </section>

        <div class="grid items-start gap-4 lg:grid-cols-2">
          <section v-if="coverage" :class="card" aria-labelledby="run-coverage">
            <h2 id="run-coverage" :class="cardTitle">
              {{ runPage.coverage }}
            </h2>
            <p class="text-sm">
              {{ coverage.line }}
            </p>
            <div v-if="bar.length > 0" class="mt-3 overflow-hidden rounded-full" aria-hidden="true">
              <svg class="qp-chart-svg" width="100%" height="12">
                <rect v-for="piece in bar" :key="piece.mark" :class="`qp-m qp-m-${piece.mark}`" :x="piece.x" :width="piece.width" y="0" height="12" />
              </svg>
            </div>
            <ul v-if="coverage.files.length > 0" class="mt-3 flex flex-col gap-1 text-sm">
              <li v-for="file in coverage.files" :key="file.key" class="wrap-anywhere">
                <ShownText :text="file.file" class="font-mono" />{{ ' ' }}<span class="text-muted-foreground"><ShownText :text="file.words" /></span>
              </li>
            </ul>
          </section>

          <section v-for="(group, index) in words.cards" :key="group.title" :class="card" :aria-labelledby="`run-card-${index}`">
            <h2 :id="`run-card-${index}`" :class="cardTitle">
              {{ group.title }}
            </h2>
            <!-- A card of one line is a list; a card of two says which is which. -->
            <ul v-if="group.lines.length === 1" class="text-sm">
              <li v-for="(item, at) in group.lines[0]!.items" :key="at" class="wrap-anywhere">
                <ShownText :text="item" />
              </li>
            </ul>
            <dl v-else class="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1 text-sm">
              <template v-for="line in group.lines" :key="line.label">
                <dt class="text-muted-foreground">
                  {{ line.label }}
                </dt>
                <dd class="min-w-0 wrap-anywhere">
                  <ul>
                    <li v-for="(item, at) in line.items" :key="at">
                      <ShownText :text="item" />
                    </li>
                  </ul>
                </dd>
              </template>
            </dl>
          </section>
        </div>
      </template>
    </template>
  </section>
</template>
