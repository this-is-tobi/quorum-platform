<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import DecisionBar from '~/components/DecisionBar.vue'
import EvidenceRows from '~/components/EvidenceRows.vue'
import HistoryLine from '~/components/HistoryLine.vue'
import ShownText from '~/components/ShownText.vue'
import { useDecide } from '~/composables/useDecide'
import { useKeys } from '~/composables/useKeys'
import { useLoad } from '~/composables/useLoad'
import { useNow } from '~/composables/useNow'
import { useQueueOrder } from '~/composables/useQueueOrder'
import { api } from '~/lib/api'
import { shownOf } from '~/lib/decision'
import { overlayOpen } from '~/lib/keys'
import { coverageWords, decisionLine, findingHead, relatedLines, voteLines, whereWords, withheldWords } from '~/lib/words/finding'
import { judgementWords } from '~/lib/words/judgement'

/**
 * A finding's page (Decisions 33 to 35): its head, where it is, its claim, the evidence at its line, then
 * what each lens voted, the coverage of the cited line, the related code, the proof, how it is triaged, its
 * history and its decisions, with the lines its profile calls for. `j` and `k` go to the next and the previous
 * finding of the queue the person came from, `escape` goes back to it, and the keys of a decision decide.
 */
const route = useRoute()
const router = useRouter()
const order = useQueueOrder()

const project = computed(() => String(route.params.project))
const number = computed(() => Number(route.params.finding))
// The filter line the queue was read with, which the page keeps in its address to go back to and to move on from.
const q = computed(() => typeof route.query.q === 'string' ? route.query.q : '')
const source = ref<Record<string, unknown>>()

// An answer keeps the finding it was asked for, its project and its number, and when it was shown.
const load = useLoad('the finding', async () => {
  const asked = { project: project.value, number: number.value }
  const { data } = await api.GET('/v1/projects/{project}/findings/{finding}', {
    params: { path: { project: asked.project, finding: asked.number } },
  })
  if (data === undefined) {
    throw new Error('the platform answered the finding with nothing')
  }
  return { ...asked, page: data, shownAt: Date.now() }
})
const page = computed(() => load.data.value?.page)
// The finding drawn while it is the route's, its project and its number both (PF86): the previous one stays
// drawn while the next loads, and the keys of a decision do nothing until the route's is.
const current = computed(() => {
  const answer = load.data.value
  return answer?.project === project.value && answer.number === number.value ? answer : undefined
})

watch([project, number], () => {
  window.scrollTo({ top: 0 })
  void load.reload()
})

// Related code is read at a commit its run's source names, which the page's own answer does not carry. Each
// answer takes a number, and a source read for one that another has replaced is dropped, as `useLoad` does.
let latestSource = 0
watch(load.data, async (answer) => {
  const mine = ++latestSource
  source.value = undefined
  if (answer?.page.occurrence.run.relatedCode?.status === 'on') {
    try {
      const { data } = await api.GET('/v1/projects/{project}/runs/{run}', { params: { path: { project: answer.project, run: answer.page.occurrence.run.number } } })
      if (mine === latestSource) {
        source.value = data?.source
      }
    } catch {
      // Without the source the line says the commit alone.
    }
  }
})

// `j` and `k` follow the queue the person left; a page opened by its address reads the queue's first page.
async function readQueue() {
  if (order.holds(project.value, q.value)) {
    return
  }
  try {
    const { data } = await api.GET('/v1/projects/{project}/findings', { params: { path: { project: project.value }, query: { q: q.value === '' ? undefined : q.value } } })
    order.remember(project.value, q.value, data?.rows.map(row => row.number) ?? [])
  } catch {
    // No queue to follow: `j` and `k` do nothing.
  }
}
void readQueue()

const deciding = useDecide({
  project: () => project.value,
  number: () => current.value?.number,
  shown: () => current.value && shownOf(current.value.page, current.value.shownAt),
  lifecycle: () => current.value?.page.lifecycle,
  async done() {
    await load.reload()
  },
})

function go(step: 1 | -1) {
  const next = order.neighbour(project.value, q.value, number.value, step)
  if (next !== undefined) {
    void router.push({ name: 'finding', params: { project: project.value, finding: next }, query: route.query })
  }
}

useKeys({
  j: () => go(1),
  k: () => go(-1),
  // The escape that closes a dialog or a chooser is theirs: the page's goes back only when none is open.
  escape: () => {
    if (!overlayOpen()) {
      void router.push({ name: 'queue', params: { project: project.value }, query: route.query })
    }
  },
  ...deciding.keys,
})

const head = computed(() => page.value && findingHead(page.value))
const where = computed(() => page.value && whereWords(page.value))
const withheld = computed(() => page.value && withheldWords(page.value))
const votes = computed(() => page.value ? voteLines(page.value) : [])
const related = computed(() => page.value ? relatedLines(page.value, source.value) : [])
const now = useNow()
const decisions = computed(() => (page.value?.decisions ?? []).map(decision => decisionLine(decision, now.value)))
</script>

<template>
  <section class="mx-auto max-w-4xl py-4">
    <p v-if="load.words.value" role="status" class="text-sm text-muted-foreground">
      <ShownText :text="load.words.value" />
    </p>

    <template v-if="page && head">
      <h1 class="text-lg font-semibold">
        <ShownText :text="head.left" />
      </h1>
      <p class="text-sm text-muted-foreground">
        <ShownText :text="head.right" />
      </p>

      <p class="mt-3 font-mono">
        <ShownText :text="where ?? ''" />
      </p>
      <p class="mt-2">
        <ShownText :text="page.occurrence.summary" />
      </p>

      <div class="mt-3">
        <EvidenceRows :evidence="page.occurrence.evidence" :evidence-row="page.occurrence.evidenceRow" :line="page.occurrence.line ?? 0" :quote-matched="page.occurrence.quoteMatched" />
      </div>

      <dl class="mt-4 grid grid-cols-[6rem_1fr] gap-x-3 gap-y-3 text-sm">
        <dt class="text-muted-foreground">
          Votes
        </dt>
        <dd>
          <p v-if="withheld" class="text-muted-foreground">
            <ShownText :text="withheld" />
          </p>
          <ul>
            <li v-for="vote in votes" :key="vote.lens" class="whitespace-pre-wrap">
              <ShownText :text="`${vote.lens}  ${vote.answer}${vote.reasoning === undefined ? '' : `  ${vote.reasoning}`}${vote.coverage === undefined ? '' : ` · ${vote.coverage}`}`" />
            </li>
          </ul>
        </dd>

        <template v-if="page.occurrence.testCoverage !== undefined">
          <dt class="text-muted-foreground">
            Coverage
          </dt>
          <dd><ShownText :text="coverageWords(page.occurrence.testCoverage)" /></dd>
        </template>

        <template v-if="related.length > 0">
          <dt class="text-muted-foreground">
            Related
          </dt>
          <dd>
            <p v-for="entry in related" :key="entry">
              <ShownText :text="entry" />
            </p>
          </dd>
        </template>

        <dt class="text-muted-foreground">
          Proof
        </dt>
        <dd>not validated: no validator runs on this platform yet</dd>

        <dt class="text-muted-foreground">
          Triage
        </dt>
        <dd>
          <p>{{ judgementWords(page.judgement, page.lifecycle) }}</p>
          <p class="text-muted-foreground">
            t true · f false · n not exploitable · u undecided · r resolve
          </p>
          <div class="mt-2">
            <DecisionBar :deciding="deciding" :enabled="current !== undefined" :resolved="page.lifecycle === 'resolved'" />
          </div>
        </dd>

        <dt class="text-muted-foreground">
          History
        </dt>
        <dd>
          <HistoryLine :items="page.history" />
        </dd>

        <dt class="text-muted-foreground">
          Decisions
        </dt>
        <dd>
          <p v-if="decisions.length === 0">
            none
          </p>
          <ol v-else class="flex flex-col gap-2">
            <li v-for="(decision, index) in decisions" :key="index">
              <p><ShownText :text="decision.line" /></p>
              <p v-if="decision.note" class="whitespace-pre-wrap text-muted-foreground">
                <ShownText :text="decision.note" />
              </p>
            </li>
          </ol>
        </dd>
      </dl>
    </template>
  </section>
</template>
