<script setup lang="ts">
import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { ChevronLeft, ChevronRight, ExternalLink, FileCode, GitMerge, SearchX, SignalHigh, SignalLow, SignalMedium } from '@lucide/vue'
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import ClampedText from '~/components/ClampedText.vue'
import DecisionList from '~/components/DecisionList.vue'
import EvidenceRows from '~/components/EvidenceRows.vue'
import HistoryList from '~/components/HistoryList.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProposalCard from '~/components/ProposalCard.vue'
import ShownText from '~/components/ShownText.vue'
import TriagePanel from '~/components/TriagePanel.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import VotePip from '~/components/VotePip.vue'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useLoad } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { parseSort } from '~/lib/filters'
import { focusLost } from '~/lib/focus'
import { announceFinding, cards, coverageWords, fileOf, findingHead, headSeparator, loadingFinding, noSuchFinding, pager, relatedLines, voteLines, voteWhy, whereParts, withheldWords } from '~/lib/words/finding'
import { viewOnForge } from '~/lib/words/forge'
import { historyHeading } from '~/lib/words/history'
import { identityWords, mergedBanner, openCanonical } from '~/lib/words/identity'

/**
 * A finding's page (the design's 5.5): its head, its claim and its place; the evidence, the votes and the context in the wide
 * column; the triage card, the decisions and the history beside them (the triage card first, under the head, on a narrow
 * screen). `Previous` and `Next` follow the queue the person came from: the filter and the sort the address carries go to
 * the platform, which reads the neighbours in the same order the queue shows, so that they reach past the queue's first
 * page; across projects the address carries the filter less its `project` words, and they walk the finding's own project.
 * A finding found by a CI job's run links its place to the file on the job's forge, `View on <host>`, from what the platform names of the run.
 * The head says what is known of the finding's identity. A finding with a proposal that waits has the proposal's card under the head;
 * a finding that was merged into another, an alias, has a banner there that leads to the finding that answers for it, and no button that decides.
 * The related code is read from the page's own fields. The page is the same one from a finding to the next: the answer for
 * a finding the person has left is dropped, the card is made anew for the finding that comes, and the focus never falls
 * to `body`. At the start and the end of the list the button with nowhere to go is drawn disabled, so that the pager keeps
 * its place. While the next finding loads the last one stays, its triage card inert.
 */
const route = useRoute()
const session = useSession()
const projects = useProjects()
const { say: announce } = useAnnouncer()

const project = computed(() => String(route.params.project))
const number = computed(() => Number(route.params.finding))
// What the address carries of the queue the person came from, as the platform reads it: the filter line and the sort go to it only when the address holds them.
const q = computed(() => typeof route.query.q === 'string' && route.query.q.trim() !== '' ? route.query.q : undefined)
const sort = computed(() => typeof route.query.sort === 'string' ? parseSort(route.query.sort) : undefined)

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

// A change of finding, filter or sort reads the page again. The triage card dismisses the toasts of the
// finding it leaves itself, since their `Undo` is not the new finding's.
watch([project, number, q, sort], () => {
  void load.reload()
})

const pagerNav = useTemplateRef<HTMLElement>('pagerElement')

// The focus is lost where the finding it was on went: it goes to the pager's button that is still enabled, else the page's heading.
function placeFocus(closedDialog = false) {
  // A dialog that is closing may still hold the focus at the moment its card tells the page: it is going.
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
const toFinding = (finding: number): RouteLocationRaw => ({ name: 'finding', params: { project: project.value, finding }, query: route.query })
const position = computed(() => neighbours.value === undefined ? '' : neighbours.value.position === undefined ? pager.unlisted(neighbours.value.total) : pager.position(neighbours.value.position, neighbours.value.total))

const head = computed(() => page.value && findingHead(page.value))
// What the head says on its right: where the finding was first seen, and what is known of its identity.
const headRight = computed(() => page.value && head.value && `${head.value.right}${headSeparator}${identityWords(page.value)}`)
const where = computed(() => page.value && whereParts(page.value))
const onForge = computed(() => page.value && viewOnForge(page.value.occurrence.link, fileOf(page.value), page.value.occurrence.line))
const withheld = computed(() => page.value && withheldWords(page.value))
const votes = computed(() => page.value ? voteLines(page.value) : [])
const related = computed(() => page.value ? relatedLines(page.value) : [])

const levelIcons: Record<string, Component> = { high: SignalHigh, medium: SignalMedium, low: SignalLow }
const pipOf = (answer: string) => answer.startsWith('failed') ? 'failed' : answer === 'keep' ? 'keep' : 'reject'

// The finding the page shows, whose project the address may have left already.
const shownProject = computed(() => answer.value?.project ?? project.value)
const canDecide = computed(() => session.can('decisions.write', shownProject.value))
const role = computed(() => session.role(shownProject.value))
const archived = computed(() => projects.current.value?.archivedAt !== undefined)

const card = 'rounded-xl border bg-card p-5 text-card-foreground shadow-xs'
const cardTitle = 'mb-4 text-sm/5 font-semibold'
</script>

<template>
  <section class="flex flex-col gap-4">
    <header class="mb-2 flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
      <p class="text-sm text-muted-foreground">
        {{ pager.title(page?.number ?? number) }}
      </p>
      <nav v-if="neighbours" ref="pagerElement" :aria-label="pager.label" class="flex items-center gap-2">
        <Button v-if="neighbours.previous !== undefined" as-child variant="outline" size="sm" class="text-foreground">
          <RouterLink :to="toFinding(neighbours.previous)" rel="prev">
            <ChevronLeft aria-hidden="true" />
            {{ pager.previous }}
          </RouterLink>
        </Button>
        <Button v-else type="button" variant="outline" size="sm" class="text-foreground" disabled>
          <ChevronLeft aria-hidden="true" />
          {{ pager.previous }}
        </Button>
        <span class="text-sm whitespace-nowrap text-muted-foreground tabular-nums">{{ position }}</span>
        <Button v-if="neighbours.next !== undefined" as-child variant="outline" size="sm" class="text-foreground">
          <RouterLink :to="toFinding(neighbours.next)" rel="next">
            {{ pager.next }}
            <ChevronRight aria-hidden="true" />
          </RouterLink>
        </Button>
        <Button v-else type="button" variant="outline" size="sm" class="text-foreground" disabled>
          {{ pager.next }}
          <ChevronRight aria-hidden="true" />
        </Button>
      </nav>
    </header>

    <Empty v-if="notFound" class="rounded-xl border bg-card">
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
    <ProblemNotice v-else-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <template v-else-if="!page">
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="load.slow.value" :text="load.words.value" />
      </p>
      <Skeleton v-if="load.slow.value" class="h-32 w-full" />
    </template>

    <template v-if="page && head && where">
      <section :class="card" aria-labelledby="f-claim">
        <div class="flex flex-wrap justify-between gap-x-4 gap-y-1.5 text-sm text-muted-foreground">
          <span data-slot="finding-head">
            <template v-for="(part, index) in head.parts" :key="index">
              <span v-if="part.separator" aria-hidden="true">{{ part.separator }}</span>
              <span :class="index < 2 && 'text-foreground'" class="inline-flex items-center gap-1.5 align-bottom">
                <component :is="levelIcons[part.text]" v-if="index === 1 && levelIcons[part.text]" class="size-4" aria-hidden="true" />
                <ShownText :text="part.text" />
              </span>
            </template>
          </span>
          <span><ShownText :text="headRight ?? head.right" /></span>
        </div>
        <h1 id="f-claim" tabindex="-1" class="mt-3 max-w-240 text-base/6 font-medium">
          <ShownText :text="page.occurrence.summary" />
        </h1>
        <p class="mt-2 flex flex-wrap items-center gap-x-1.5 text-sm text-muted-foreground">
          <FileCode class="size-4" aria-hidden="true" />
          <span class="font-mono text-foreground"><ShownText :text="where.place" /></span>
          <ShownText :text="where.rest" />
          <a v-if="onForge" :href="onForge.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="inline-flex min-h-6 items-center gap-1 text-foreground underline underline-offset-3">
            <ExternalLink class="size-3.5" aria-hidden="true" />
            <ShownText :text="onForge.text" />
          </a>
        </p>
      </section>

      <div v-if="page.mergedInto" data-slot="merged-banner" class="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg border bg-muted px-4 py-3 text-sm text-foreground">
        <GitMerge class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <p class="min-w-0 flex-1">
          <ShownText :text="mergedBanner(page.mergedInto)" />
        </p>
        <Button as-child variant="outline" size="sm" class="text-foreground">
          <RouterLink :to="toFinding(page.mergedInto.number)">
            {{ openCanonical(page.mergedInto.number) }}
          </RouterLink>
        </Button>
      </div>

      <!-- The next finding is loading: this card is the last one's, and answers nothing. -->
      <div v-if="page.proposal" :inert="!current" :class="!current && 'opacity-60'">
        <ProposalCard
          :key="`${answer?.project}/${answer?.number}/${page.proposal.id}`"
          :project="shownProject"
          :finding="page.number"
          :proposal="page.proposal"
          :can-decide="canDecide"
          :role="role"
          :archived="archived"
          @answered="load.reload()"
        />
      </div>

      <div class="flex flex-col gap-4 xl:grid xl:grid-cols-[minmax(0,1fr)_22rem] xl:items-start">
        <div class="contents xl:flex xl:min-w-0 xl:flex-col xl:gap-4">
          <section :class="card" aria-labelledby="evidence-title">
            <h2 id="evidence-title" :class="cardTitle">
              {{ cards.evidence }}
            </h2>
            <EvidenceRows :evidence="page.occurrence.evidence" :evidence-row="page.occurrence.evidenceRow" :line="page.occurrence.line ?? 0" :quote-matched="page.occurrence.quoteMatched" />
          </section>

          <section :class="card" aria-labelledby="votes-title">
            <h2 id="votes-title" :class="cardTitle">
              {{ cards.votes(page.occurrence.keptVotes ?? 0, page.occurrence.totalVotes ?? 0) }}
            </h2>
            <p v-if="withheld" class="mb-3 text-sm text-muted-foreground">
              <ShownText :text="withheld" />
            </p>
            <ul>
              <li
                v-for="vote in votes"
                :key="vote.lens"
                class="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-4 gap-y-1 border-t py-3 first:border-t-0 first:pt-0 last:pb-0 sm:grid-cols-[7.5rem_7rem_minmax(0,1fr)]"
              >
                <span class="font-medium"><ShownText :text="vote.lens" /></span>
                <span class="inline-flex items-center gap-2 self-center justify-self-end sm:justify-self-start">
                  <VotePip :kind="pipOf(vote.answer)" />
                  <ShownText :text="vote.answer" />
                </span>
                <ClampedText v-if="voteWhy(vote) !== ''" :text="voteWhy(vote)" class="col-span-2 sm:col-span-1" />
              </li>
            </ul>
          </section>

          <section :class="card" aria-labelledby="context-title">
            <h2 id="context-title" :class="cardTitle">
              {{ cards.context }}
            </h2>
            <dl class="grid grid-cols-1 gap-x-4 gap-y-0.5 text-sm sm:grid-cols-[7rem_minmax(0,1fr)] sm:gap-y-2.5 max-sm:[&>dd+dt]:mt-2.5">
              <template v-if="page.occurrence.testCoverage !== undefined">
                <dt class="text-muted-foreground">
                  {{ cards.coverage }}
                </dt>
                <dd><ShownText :text="coverageWords(page.occurrence.testCoverage)" /></dd>
              </template>
              <template v-if="related.length > 0">
                <dt class="text-muted-foreground">
                  {{ cards.related }}
                </dt>
                <dd>
                  <p v-for="entry in related" :key="entry">
                    <ShownText :text="entry" />
                  </p>
                </dd>
              </template>
              <dt class="text-muted-foreground">
                {{ cards.proof }}
              </dt>
              <dd>{{ cards.proofWords }}</dd>
            </dl>
          </section>
        </div>

        <div class="contents xl:flex xl:min-w-0 xl:flex-col xl:gap-4">
          <!-- The next finding is loading: this card is the last one's, and decides nothing. -->
          <div class="order-first xl:order-none" :inert="!current" :class="!current && 'opacity-60'">
            <TriagePanel
              :key="`${answer?.project}/${answer?.number}`"
              :finding="page"
              :project="shownProject"
              :stale="!current"
              :can-decide="canDecide"
              :role="role"
              :archived="archived"
              :merged="page.mergedInto !== undefined"
              @decided="load.reload()"
              @merged="readMerged()"
              @abandoned="placeFocus(true)"
            />
          </div>

          <section :class="card" aria-labelledby="decisions-title">
            <h2 id="decisions-title" :class="cardTitle">
              {{ cards.decisions }}
            </h2>
            <DecisionList :decisions="page.decisions" :suppression="page.suppression" />
          </section>

          <section :class="card" aria-labelledby="history-title">
            <h2 id="history-title" :class="cardTitle">
              {{ historyHeading(page.history.length) }}
            </h2>
            <HistoryList :project="project" :items="page.history" :runs="page.history.length" />
          </section>
        </div>
      </div>
    </template>
  </section>
</template>
