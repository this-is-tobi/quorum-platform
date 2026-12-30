<script setup lang="ts">
import type { LegendEntry } from '~/components/charts/types'
import { SearchX } from '@lucide/vue'
import { computed, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import ChartLegend from '~/components/charts/ChartLegend.vue'
import { drawsSeats } from '~/components/charts/scale'
import RunMark from '~/components/marks/RunMark.vue'
import PageHead from '~/components/PageHead.vue'
import PagerLine from '~/components/PagerLine.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import RunFacts from '~/components/RunFacts.vue'
import RunProvenance from '~/components/RunProvenance.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import { TableRow as Row, Table, TableBody, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { runQueue } from '~/lib/filters'
import { provenanceNote } from '~/lib/words/ci'
import { coverageLegend } from '~/lib/words/graphs'
import { coverageWords, profileColumns, runPage, runWords } from '~/lib/words/run'
import { pageNames } from '~/lib/words/shell'
import { numbered } from '~/lib/words/values'

/**
 * A run (the design's 5.7). Its title says what it kept and the line under it what it took and left, then three boxes say
 * what its result went through: who sent it (a CI job's claims, with their links to the forge), that it is stored, and what
 * became of reading it. Under them, each profile with its stages, the files it covered as counts and one bar, what it met
 * and what it took, in the result's own numbers. A run stored and not read, or refused when it was read, has its title, that
 * line and the boxes, and no part that would be empty. The page is another run's the moment the address says so: what it
 * drew is dropped, and so is every answer on its way.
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

// Once a profile kept too many to count by eye, each profile that kept any has a bar, as long as its share of the most
// that one kept, on a track as long as a full row of seats.
const seated = computed(() => drawsSeats(words.value?.profiles.map(profile => profile.keptCount) ?? []))
const most = computed(() => Math.max(0, ...words.value?.profiles.map(profile => profile.keptCount) ?? []))
const barWidth = (kept: number) => `${kept / most.value * 100}%`

const kinds = ['whole', 'part', 'left'] as const
const pieces = computed(() => kinds.map(kind => ({ kind, files: coverage.value?.bar[kind] ?? 0 })).filter(piece => piece.files > 0))
const legend: LegendEntry[] = kinds.map(kind => ({ mark: kind, label: coverageLegend[kind] }))

const box = 'relative min-w-0 rounded-[18px] border-[1.5px] border-border bg-card px-4.5 py-3.25 text-card-foreground'
const boxTitle = 'flex items-center gap-2 font-semibold'
const boxLines = 'mt-1.5 text-[13.5px]/[1.55] text-muted-foreground wrap-anywhere'
// The short line to a box from the one before it, with a ring where it arrives: down to it on a narrow page, across on a wide one.
const joint = 'absolute -top-5 left-6.5 h-4.5 border-l-2 border-input after:absolute after:top-3.5 after:-left-1.75 after:size-3 after:rounded-full after:border-2 after:border-input after:bg-card min-[940px]:top-1/2 min-[940px]:right-full min-[940px]:left-auto min-[940px]:mr-1.5 min-[940px]:h-0 min-[940px]:w-10.5 min-[940px]:border-t-2 min-[940px]:border-l-0 min-[940px]:after:-top-1.75 min-[940px]:after:left-auto min-[940px]:after:-right-1.5'
</script>

<template>
  <section class="flex flex-col gap-4">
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

    <div v-else class="flex flex-col gap-11">
      <div class="flex flex-col gap-6">
        <PageHead :title="words.title">
          <template #lead>
            <p v-if="words.lead">
              <ShownText :text="words.lead" />
            </p>
          </template>
          <template #actions>
            <Button v-if="words.findings" as-child>
              <RouterLink :to="{ name: 'queue', params: { project }, query: runQueue(run.number) }">
                {{ runPage.findings }}
              </RouterLink>
            </Button>
            <Button v-if="words.download" as-child variant="outline">
              <a :href="download" download>
                {{ runPage.download }}
              </a>
            </Button>
          </template>
        </PageHead>

        <ol role="list" class="grid gap-5 min-[940px]:grid-cols-3 min-[940px]:gap-x-13.5">
          <li :class="box">
            <p :class="boxTitle">
              <ShownText :text="words.sent" class="min-w-0 wrap-anywhere" />
            </p>
            <RunProvenance v-if="run.provenance === 'ci' && run.claims" :claims="run.claims" :class="boxLines" />
          </li>
          <li :class="box">
            <span data-joint aria-hidden="true" :class="joint" />
            <p :class="boxTitle">
              <RunMark state="whole" />
              <span>{{ runPage.stored }} <RelativeTime :at="run.receivedAt" /></span>
            </p>
            <div :class="boxLines">
              <p>
                <ShownText :text="words.stored.release" />
              </p>
              <p v-if="words.stored.source" class="font-mono">
                <ShownText :text="words.stored.source" />
              </p>
              <p v-if="words.stored.kept">
                {{ words.stored.kept }}
              </p>
            </div>
          </li>
          <li :class="box">
            <span data-joint aria-hidden="true" :class="joint" />
            <p :class="boxTitle">
              <RunMark :state="words.state.mark" />
              <span>{{ words.state.title }}</span>
            </p>
            <div v-if="words.state.lines.length > 0" :class="boxLines">
              <p v-for="line in words.state.lines" :key="line">
                <ShownText :text="line" />
              </p>
            </div>
          </li>
        </ol>
        <p v-if="run.provenance === 'ci' && run.claims" class="-mt-3 text-sm text-muted-foreground">
          {{ provenanceNote }}
        </p>
      </div>

      <section v-if="words.profiles.length > 0" class="min-w-0" aria-labelledby="run-profiles">
        <h2 id="run-profiles" class="qp-heading mb-3">
          {{ runPage.profiles }}
        </h2>
        <div class="qp-sheet py-1.5 text-card-foreground min-[940px]:px-4.5">
          <Table class="qp-stack-wide">
            <TableHeader>
              <Row>
                <TableHead scope="col">
                  {{ profileColumns.profile }}
                </TableHead>
                <TableHead scope="col">
                  {{ profileColumns.research }}
                </TableHead>
                <TableHead scope="col">
                  {{ profileColumns.panel }}
                </TableHead>
                <TableHead scope="col">
                  {{ profileColumns.kept }}
                </TableHead>
                <TableHead scope="col" class="text-right">
                  {{ profileColumns.discarded }}
                </TableHead>
                <TableHead scope="col" class="text-right">
                  {{ profileColumns.unreviewed }}
                </TableHead>
              </Row>
            </TableHeader>
            <TableBody>
              <template v-for="profile in words.profiles" :key="profile.profile">
                <Row :class="profile.stages || profile.recovered ? 'border-b-0 *:pt-3 *:pb-0.5' : 'h-(--qp-row) *:py-2'">
                  <TableHead scope="row" class="whitespace-normal font-semibold text-foreground wrap-anywhere">
                    <ShownText :text="profile.profile" />
                  </TableHead>
                  <TableCell :data-label="profileColumns.research">
                    {{ profile.research }}
                  </TableCell>
                  <TableCell :data-label="profileColumns.panel">
                    {{ profile.panel }}
                  </TableCell>
                  <TableCell :data-label="profileColumns.kept" class="whitespace-normal">
                    <div class="flex flex-wrap items-center justify-end gap-2 min-[940px]:justify-start">
                      <b class="font-semibold tabular-nums">{{ profile.kept }}</b>
                      <!-- The figure says it; the seats, or the bar past what the eye counts, show it. -->
                      <template v-if="profile.keptCount > 0">
                        <span v-if="seated" aria-hidden="true" class="flex flex-wrap justify-end gap-0.75 min-[940px]:justify-start">
                          <span v-for="seat in profile.keptCount" :key="seat" data-seat class="qp-run-seen size-3 rounded-full" />
                        </span>
                        <span v-else aria-hidden="true" class="w-51.75 max-w-full">
                          <span data-bar class="qp-run-seen block h-3 min-w-1.5 rounded-[3px]" :style="{ width: barWidth(profile.keptCount) }" />
                        </span>
                      </template>
                    </div>
                  </TableCell>
                  <TableCell :data-label="profileColumns.discarded" class="text-right tabular-nums">
                    {{ profile.discarded }}
                  </TableCell>
                  <TableCell :data-label="profileColumns.unreviewed" class="text-right tabular-nums">
                    {{ profile.unreviewed }}
                  </TableCell>
                </Row>
                <Row v-if="profile.stages || profile.recovered" data-continued>
                  <TableCell colspan="6" class="pt-0 pb-3 text-muted-foreground wrap-anywhere whitespace-normal">
                    <div class="text-left">
                      <p v-if="profile.stages">
                        <ShownText :text="profile.stages" />
                      </p>
                      <p v-if="profile.recovered">
                        <ShownText :text="profile.recovered" />
                      </p>
                    </div>
                  </TableCell>
                </Row>
              </template>
            </TableBody>
          </Table>
        </div>
      </section>

      <section v-if="coverage" class="min-w-0" aria-labelledby="run-coverage">
        <h2 id="run-coverage" class="qp-heading mb-3">
          {{ runPage.coverage }}
        </h2>
        <div class="qp-sheet px-4.5 py-5 text-card-foreground min-[940px]:px-7">
          <p>{{ coverage.line }}</p>
          <template v-if="pieces.length > 0">
            <div class="qp-state-bar mt-3.5" aria-hidden="true">
              <span v-for="piece in pieces" :key="piece.kind" :class="`qp-sw qp-sw-${piece.kind}`" :style="{ flexGrow: piece.files }" />
            </div>
            <ChartLegend :entries="legend" class="mt-3 mb-0!" />
          </template>
          <ul v-if="coverage.files.length > 0" class="mt-4 text-sm">
            <li v-for="file in coverage.files" :key="file.key" class="grid gap-x-4 border-t border-border py-2.5 wrap-anywhere last:pb-0 min-[940px]:grid-cols-[230px_minmax(0,1fr)]">
              <ShownText :text="file.file" class="font-mono" />{{ ' ' }}<span class="text-muted-foreground"><ShownText :text="file.words" /></span>
            </li>
          </ul>
        </div>
      </section>

      <div v-if="words.met.length > 0 || words.took.length > 0" class="flex flex-col gap-6.5">
        <RunFacts :title="runPage.met" :facts="words.met" />
        <RunFacts :title="runPage.took" :facts="words.took" />
      </div>
    </div>
  </section>
</template>
