<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { GitMerge, SearchX } from '@lucide/vue'
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import CodeSheet from '~/components/CodeSheet.vue'
import DecisionList from '~/components/DecisionList.vue'
import FindingActs from '~/components/FindingActs.vue'
import HistoryList from '~/components/HistoryList.vue'
import JudgeForm from '~/components/JudgeForm.vue'
import PagerLine from '~/components/PagerLine.vue'
import PanelWires from '~/components/PanelWires.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProposalCard from '~/components/ProposalCard.vue'
import ShownText from '~/components/ShownText.vue'
import SuppressedBanner from '~/components/SuppressedBanner.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import VotePanel from '~/components/VotePanel.vue'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useLoad } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useTriage } from '~/composables/useTriage'
import { useWires } from '~/composables/useWires'
import { api, ApiProblem } from '~/lib/api'
import { parseSort, wordsOf } from '~/lib/filters'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { announceFinding, coverageWords, evidenceRows, facts, fileOf, foundWords, lastSeenWords, loadingFinding, movedWords, noSuchFinding, pager, panelWords, placeWords, profileWords, relatedLines, runName, scannerWords, triageCard, voteLines, withheldWords } from '~/lib/words/finding'
import { viewOnForge } from '~/lib/words/forge'
import { history as historyWords } from '~/lib/words/history'
import { identityParts, mergedBanner, openCanonical } from '~/lib/words/identity'
import { deniedWords } from '~/lib/words/problems'
import { pageNames } from '~/lib/words/shell'
import { numbered } from '~/lib/words/values'

/**
 * A finding's page: its file, its code to the cited line, its claim in the colour of its judgement with the form that judges
 * it, the rest of the code, and the panel's votes beside them, wired to the cited line (under them on a narrow screen). Under
 * that, what is known of it, with the acts that are not a judgement, and its history. `Previous` and `Next` follow the queue
 * the person came from: the filter and the sort the address carries go to the platform, which reads the neighbours in the same
 * order the queue shows, so that they reach past the queue's first page; across projects the address carries the filter less
 * its `project` words, and they walk the finding's own project. At the start and the end of the list the one with nowhere to go
 * is drawn disabled, so that the pager keeps its place.
 *
 * A finding with a proposal that waits has the proposal's card over the code; a finding that was merged into another, an
 * alias, has a banner there that leads to the finding that answers for it, and no button that decides; a suppressed one has
 * its banner there. The page is the same one from a finding to the next: the answer for a finding the person has left is
 * dropped, the form is made anew for the finding that comes, and the focus never falls to `body`. While the next finding
 * loads the last one stays, its form, its acts and its banners inert.
 */
const route = useRoute()
const session = useSession()
const projects = useProjects()
const { say: announce } = useAnnouncer()

const project = computed(() => String(route.params.project))
const number = computed(() => Number(route.params.finding))
// What the address carries of the queue the person came from, as the platform reads it: the filter line goes to it only
// when the address holds one that is more than the white space it parts words with, and the sort always, the app's default
// being by file and the platform's by level.
const q = computed(() => typeof route.query.q === 'string' && wordsOf(route.query.q).length > 0 ? route.query.q : undefined)
const sort = computed(() => parseSort(route.query.sort))

// An answer keeps the finding it was asked for, its project and its number.
const load = useLoad(loadingFinding, async () => {
  const asked = { project: project.value, number: number.value }
  const { data } = await api.GET('/v1/projects/{project}/findings/{finding}', {
    params: { path: { project: asked.project, finding: asked.number }, query: { q: q.value, sort: sort.value } },
  })
  if (data === undefined) {
    throw new Error('the platform answered the finding with nothing')
  }
  return { ...asked, page: data }
})
const answer = computed(() => load.data.value)
const notFound = computed(() => load.error.value instanceof ApiProblem && load.error.value.status === 404)
// The answer is the route's: it is of the finding the address names. The last one stays drawn while the next loads (PF86).
const current = computed(() => answer.value !== undefined && answer.value.project === project.value && answer.value.number === number.value)
// The finding drawn: the last one that was read, until the platform says the one asked for is not there.
const page = computed(() => notFound.value ? undefined : answer.value?.page)

// A change of finding, filter or sort reads the page again. The triage of the finding that is left dismisses its own toasts,
// since their `Undo` is not the new finding's.
watch([project, number, q, sort], () => {
  void load.reload()
})

const root = useTemplateRef<HTMLElement>('rootElement')
const pagerNav = useTemplateRef<HTMLElement>('pagerElement')

// The focus is lost where the finding it was on went: it goes to the pager's button that is still enabled, else the page's heading.
function placeFocus(closedDialog = false) {
  // A dialog that is closing may still hold the focus at the moment the page is told of it: it is going.
  if (focusLost() || (closedDialog && document.activeElement?.closest('[role="dialog"]') !== null)) {
    (pagerNav.value?.querySelector<HTMLElement>('a') ?? document.getElementById('f-claim') ?? document.getElementById('main'))?.focus({ preventScroll: true })
  }
}

// A decision refused because the finding was merged since the page read it: the page reads it again, so that its banner takes the buttons' place, and the focus the buttons held goes where a vanished one's does.
async function readMerged() {
  await load.reload()
  await nextTick()
  placeFocus(true)
}

// A finding that comes where the person pressed `Next` or `Previous` leaves the focus on the one that is still enabled, else
// the page's heading: at the end of the list the button that was pressed is disabled now. Nothing else says the page has
// changed, so the polite region does: the heading and the place, as a route announcer reads a title.
watch(answer, async (now, before) => {
  if (now === undefined || before === undefined || (now.project === before.project && now.number === before.number)) {
    return
  }
  announce(announceFinding(now.page.number, now.page.neighbours))
  await nextTick()
  placeFocus()
})

const neighbours = computed(() => page.value?.neighbours)
const position = computed(() => neighbours.value === undefined ? '' : neighbours.value.position === undefined ? pager.unlisted(neighbours.value.total) : pager.position(neighbours.value.position, neighbours.value.total))

// The finding the page shows, whose project the address may have left already: what the page links to is of that project.
const shownProject = computed(() => answer.value?.project ?? project.value)
const toFinding = (finding: number): RouteLocationRaw => ({ name: 'finding', params: { project: shownProject.value, finding }, query: route.query })
const findingKey = computed(() => answer.value === undefined || notFound.value ? undefined : `${answer.value.project}/${answer.value.number}`)
const canDecide = computed(() => session.can('decisions.write', shownProject.value))
const archived = computed(() => projects.current.value?.archivedAt !== undefined)
const merged = computed(() => page.value?.mergedInto !== undefined)
const may = computed(() => canDecide.value && !archived.value && !merged.value)
const denied = computed(() => canDecide.value || archived.value || merged.value
  ? undefined
  : deniedWords({ role: session.role(shownProject.value), action: triageCard.action, can: rolesWith('decisions.write') }))

// One for each finding drawn: the form, the acts and the banner share it, so that one decision at a time is recorded.
const triage = useTriage(() => findingKey.value, {
  // The answer's, which outlives a finding that is gone until the triage is: the page's is gone before it.
  finding: () => answer.value!.page,
  project: () => shownProject.value,
  stale: () => !current.value,
  may: () => may.value,
  root: () => root.value,
  decided: () => void load.reload(),
  merged: () => void readMerged(),
  abandoned: () => placeFocus(true),
})

const rows = computed(() => page.value ? evidenceRows(page.value.occurrence.evidence, page.value.occurrence.evidenceRow, page.value.occurrence.line ?? 0) : [])
// With no code to say the line by, the file over it says it.
const file = computed(() => page.value ? placeWords(fileOf(page.value), rows.value.length === 0 ? page.value.occurrence.line : undefined) : '')
const withheld = computed(() => page.value && withheldWords(page.value))
const votes = computed(() => page.value ? voteLines(page.value) : [])

const desk = useTemplateRef<HTMLElement>('deskElement')
// From the cited line, or from the claim where none is cited, to the mark of each vote that says something.
const wires = useWires(
  desk,
  () => desk.value?.querySelector('[aria-current="location"]') ?? desk.value?.querySelector('#f-claim') ?? null,
  () => [...desk.value?.querySelectorAll('[data-seat]:not([data-seat="failed"])') ?? []],
)

const found = computed(() => page.value && foundWords({ profile: page.value.profile, category: page.value.category, rule: page.value.occurrence.rule }))
const panel = computed(() => page.value && panelWords(page.value.occurrence.list, page.value.occurrence.confidence))
const rules: Record<string, string> = {
  undecided: 'border-(--qp-undecided)',
  true: 'border-(--qp-true)',
  'not-exploitable': 'border-(--qp-not-exploitable)',
  false: 'border-(--qp-false)',
}
const rule = computed(() => rules[triage.value?.held.judgement.value ?? 'undecided'] ?? rules.undecided)

const lifecycle = computed(() => (triage.value?.held.lifecycle ?? page.value?.lifecycle) === 'resolved' ? facts.resolved : facts.open)
const onForge = computed(() => page.value && viewOnForge(page.value.occurrence.link, fileOf(page.value), page.value.occurrence.line))
const profile = computed(() => page.value && profileWords(page.value))
const scanner = computed(() => page.value && scannerWords(page.value.occurrence.foundBy))
const identity = computed(() => page.value ? identityParts(page.value) : [])
const related = computed(() => page.value ? relatedLines(page.value) : [])
const toRun = (run: number): RouteLocationRaw => ({ name: 'run', params: { project: shownProject.value, run } })

// The pager's two ends are links, and words in their places where there is nowhere to go.
const step = 'h-auto min-h-6 min-w-6 px-0 text-[15px] underline'
const factRow = 'grid gap-x-5 gap-y-0.5 border-t py-[9px] first:border-t-0 first:pt-0 @md:grid-cols-[128px_minmax(0,1fr)]'
const factLink = 'inline-flex min-h-6 min-w-6 items-center font-semibold text-link underline underline-offset-3'
</script>

<template>
  <section ref="rootElement" class="flex flex-col">
    <PagerLine class="mb-4" :back="{ label: pageNames.findings, to: { name: 'queue', params: { project }, query: route.query } }" :here="numbered(page?.number ?? number)">
      <template #end>
        <nav v-if="neighbours" ref="pagerElement" :aria-label="pager.label" class="flex flex-wrap items-center justify-end gap-x-[18px]">
          <span class="whitespace-nowrap tabular-nums">{{ position }}</span>
          <Button v-if="neighbours.previous !== undefined" as-child variant="link" :class="step">
            <RouterLink :to="toFinding(neighbours.previous)" rel="prev">
              {{ pager.previous }}
            </RouterLink>
          </Button>
          <Button v-else type="button" variant="link" :class="step" disabled>
            {{ pager.previous }}
          </Button>
          <Button v-if="neighbours.next !== undefined" as-child variant="link" :class="step">
            <RouterLink :to="toFinding(neighbours.next)" rel="next">
              {{ pager.next }}
            </RouterLink>
          </Button>
          <Button v-else type="button" variant="link" :class="step" disabled>
            {{ pager.next }}
          </Button>
        </nav>
      </template>
    </PagerLine>

    <Empty v-if="notFound">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <SearchX />
        </EmptyMedia>
        <EmptyTitle>{{ noSuchFinding.title }}</EmptyTitle>
      </EmptyHeader>
      <EmptyContent>
        <Button as-child variant="outline" size="sm">
          <RouterLink :to="{ name: 'queue', params: { project }, query: route.query }">
            {{ noSuchFinding.back }}
          </RouterLink>
        </Button>
      </EmptyContent>
    </Empty>
    <ProblemNotice v-else-if="load.error.value" class="mb-4" :message="load.words.value" @reload="load.reload()" />
    <template v-else-if="!page">
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="load.slow.value" :text="load.words.value" />
      </p>
      <Skeleton v-if="load.slow.value" class="h-32 w-full" />
    </template>

    <template v-if="page && found && panel">
      <!-- While the next finding loads, what stands over the code is the last one's, and answers nothing. -->
      <div v-if="page.mergedInto" :inert="!current" :class="!current && 'opacity-60'">
        <div data-slot="merged-banner" class="qp-sheet mb-5 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 py-4 pr-[18px] pl-[26px] text-card-foreground">
          <p class="flex min-w-0 flex-[1_1_380px] items-center gap-3">
            <GitMerge class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            <ShownText :text="mergedBanner(page.mergedInto)" />
          </p>
          <Button as-child variant="outline" size="sm">
            <RouterLink :to="toFinding(page.mergedInto.number)">
              {{ openCanonical(page.mergedInto.number) }}
            </RouterLink>
          </Button>
        </div>
      </div>
      <div :inert="!current" :class="!current && 'opacity-60'">
        <SuppressedBanner v-if="triage" :key="findingKey" :triage="triage" />
      </div>
      <div v-if="page.proposal" :inert="!current" :class="!current && 'opacity-60'">
        <ProposalCard
          :key="`${findingKey}/${page.proposal.id}`"
          :project="shownProject"
          :finding="page.number"
          :proposal="page.proposal"
          :can-decide="canDecide"
          :role="session.role(shownProject)"
          :archived="archived"
          @answered="load.reload()"
        />
      </div>

      <div ref="deskElement" class="relative grid items-start gap-[30px] min-[940px]:grid-cols-[minmax(0,1fr)_326px] min-[940px]:gap-[70px]">
        <CodeSheet class="min-w-0" :file="file" :inside="page.function" :rows="rows" :quoted="page.occurrence.quoteMatched" :empty="withheld">
          <div data-slot="finding-head" class="border-y-[1.5px] px-[18px] pt-[18px] pb-[22px] last:border-b-0 min-[940px]:pt-[22px] min-[940px]:pr-[30px] min-[940px]:pb-[26px] min-[940px]:pl-[82px]" :class="rule">
            <h1 id="f-claim" tabindex="-1" class="text-[21px]/[1.28] font-[640] tracking-[-0.012em] text-pretty wrap-anywhere font-stretch-[116%] min-[940px]:text-[25px]">
              <ShownText :text="page.occurrence.summary" />
            </h1>
            <p class="mt-[9px] text-muted-foreground wrap-anywhere">
              <ShownText :text="found" />{{ ' ' }}<ShownText :text="panel.before" /><b v-if="panel.level" class="font-semibold text-foreground"><ShownText :text="panel.level" /></b>{{ panel.after }}
            </p>
            <div :inert="!current" :class="!current && 'opacity-60'">
              <JudgeForm v-if="triage" :key="findingKey" :triage="triage" :may="may" :denied="denied" />
            </div>
          </div>
        </CodeSheet>
        <div class="min-w-0 pt-1">
          <VotePanel :votes="votes">
            <p v-if="withheld && rows.length > 0" class="mb-4 text-muted-foreground">
              <ShownText :text="withheld" />
            </p>
          </VotePanel>
        </div>
        <PanelWires :wires="wires" :votes="votes" />
      </div>

      <div class="mt-[34px] grid items-start gap-[30px] min-[940px]:mt-[42px] min-[940px]:grid-cols-[minmax(0,1fr)_326px] min-[940px]:gap-[70px]">
        <section aria-labelledby="known-title" class="@container min-w-0">
          <h2 id="known-title" class="qp-heading mb-3.5">
            {{ facts.title }}
          </h2>
          <dl class="wrap-anywhere">
            <div :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.status }}
              </dt>
              <dd>{{ lifecycle }}</dd>
            </div>
            <div :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.place }}
              </dt>
              <dd class="flex flex-wrap items-baseline gap-x-3">
                <span><ShownText class="font-mono text-sm" :text="placeWords(fileOf(page), page.occurrence.line)" />{{ ' ' }}<ShownText v-if="movedWords(page.occurrence.line, page.occurrence.citedLine)" :text="movedWords(page.occurrence.line, page.occurrence.citedLine)" /></span>
                <a v-if="onForge" :href="onForge.href" rel="noopener noreferrer" referrerpolicy="no-referrer" :class="factLink">
                  <ShownText :text="onForge.text" />
                </a>
              </dd>
            </div>
            <div :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.firstSeen }}
              </dt>
              <dd>
                <RouterLink :to="toRun(page.firstRun)" :class="factLink">
                  {{ runName(page.firstRun) }}
                </RouterLink>
              </dd>
            </div>
            <div :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.lastSeen }}
              </dt>
              <dd>
                <RouterLink :to="toRun(page.lastRun)" :class="factLink">
                  {{ runName(page.lastRun) }}
                </RouterLink>{{ lastSeenWords(page.runs) }}
              </dd>
            </div>
            <div :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.identity }}
              </dt>
              <dd>
                <template v-for="(part, at) in identity" :key="at">
                  <RouterLink v-if="'finding' in part" :to="toFinding(part.finding)" :class="factLink">
                    {{ numbered(part.finding) }}
                  </RouterLink>
                  <template v-else>
                    {{ part.text }}
                  </template>
                </template>
              </dd>
            </div>
            <div v-if="profile" :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.profile }}
              </dt>
              <dd><ShownText :text="profile" /></dd>
            </div>
            <div v-if="scanner" :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.scanner }}
              </dt>
              <dd><ShownText :text="scanner" /></dd>
            </div>
            <div v-if="page.occurrence.testCoverage !== undefined" :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.tests }}
              </dt>
              <dd><ShownText :text="coverageWords(page.occurrence.testCoverage)" /></dd>
            </div>
            <div v-if="related.length > 0" :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.related }}
              </dt>
              <dd>
                <p v-for="(line, at) in related" :key="at" :class="line.place === undefined && 'text-muted-foreground'">
                  <ShownText v-if="line.place !== undefined" class="font-mono text-sm" :text="line.place" /><ShownText :text="line.words" />
                </p>
              </dd>
            </div>
            <div :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.proof }}
              </dt>
              <dd>{{ facts.proofWords }}</dd>
            </div>
            <div :class="factRow">
              <dt class="text-muted-foreground">
                {{ facts.decisions }}
              </dt>
              <dd><DecisionList :decisions="page.decisions" :suppression="page.suppression" /></dd>
            </div>
          </dl>
          <div :inert="!current" :class="!current && 'opacity-60'">
            <FindingActs v-if="triage" :key="findingKey" :triage="triage" />
          </div>
        </section>

        <section aria-labelledby="history-title" class="min-w-0">
          <div class="mb-3.5 flex flex-wrap items-baseline gap-x-2.5">
            <h2 id="history-title" class="qp-heading">
              {{ historyWords.title }}
            </h2>
            <span class="text-muted-foreground">{{ historyWords.runs(page.history.length) }}</span>
          </div>
          <HistoryList :project="shownProject" :items="page.history" :runs="page.history.length" />
        </section>
      </div>
    </template>
  </section>
</template>
