<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import DecisionBar from '~/components/DecisionBar.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Field, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import VotesCell from '~/components/VotesCell.vue'
import { useDecide } from '~/composables/useDecide'
import { useKeys } from '~/composables/useKeys'
import { useLoad } from '~/composables/useLoad'
import { useLoadMore } from '~/composables/useLoadMore'
import { useQueueOrder } from '~/composables/useQueueOrder'
import { api, ApiProblem } from '~/lib/api'
import { rowAfter } from '~/lib/decision'
import { claimWords, levelWords, rowWhere } from '~/lib/words/finding'
import { judgementWords } from '~/lib/words/judgement'
import { proofsLine } from '~/lib/words/queue'
import { plural } from '~/lib/words/values'

/**
 * The queue (Decisions 33 and 34): a project's findings as its filter keeps them, one row each, that a
 * person works through by keyboard: `j` and `k` move, `enter` opens, `/` writes the filter, `d` shows or
 * hides the discarded findings, and one key per decision. The filter line goes to the API as typed, which
 * parses it and answers an unknown word in its own words (PF22); the app parses nothing.
 */
type Queue = components['schemas']['Queue']
type Row = components['schemas']['FindingRow']

const defaultLine = 'status:open  judgement:undecided  profile:all'
const sameWords = (text: string) => text.trim().split(/\s+/).join(' ')

const route = useRoute()
const router = useRouter()
const order = useQueueOrder()

const project = computed(() => String(route.params.project))
// What the filter was applied as: empty for the default line, which the API's defaults are.
const applied = computed(() => typeof route.query.q === 'string' ? route.query.q : '')
const line = ref(applied.value || defaultLine)
const discardedShown = computed(() => /(?:^|\s)list:all(?:\s|$)/.test(applied.value))

const rows = shallowRef<Row[]>([])
const counts = shallowRef<Omit<Queue, 'rows'>>()
const selected = ref(0)
const selectedSince = ref(Date.now())
const loadingMore = useLoadMore('more findings')

const root = useTemplateRef<HTMLElement>('root')
const filterField = () => root.value?.querySelector<HTMLInputElement>('input[data-filter]')

async function fetchQueue(cursor?: string, limit?: number): Promise<Queue> {
  const { data } = await api.GET('/v1/projects/{project}/findings', {
    params: { path: { project: project.value }, query: { q: applied.value === '' ? undefined : applied.value, cursor, limit } },
  })
  if (data === undefined) {
    throw new Error('the platform answered the queue with nothing')
  }
  return data
}

// The selection stays on its finding, wherever the new rows put it; once that finding left, it starts from the first row.
function take(queue: Queue, kept: Row[] = []) {
  const number = rows.value[selected.value]?.number
  rows.value = [...kept, ...queue.rows]
  const { rows: _, ...rest } = queue
  counts.value = rest
  selected.value = Math.max(0, rows.value.findIndex(row => row.number === number))
  order.remember(project.value, applied.value, rows.value.map(row => row.number))
}

const load = useLoad('the queue', () => {
  // A next page asked for before the queue was read again is not this queue's.
  loadingMore.reset()
  return fetchQueue()
})
// The rows and the selection follow the answer `useLoad` kept: a list that a newer reading replaced changes neither.
watch(load.data, (queue) => {
  if (queue !== undefined) {
    loadingMore.reset()
    take(queue)
  }
})

// A new project or a new filter reads the queue again, from its first row.
watch([project, applied], () => {
  line.value = applied.value || defaultLine
  rows.value = []
  counts.value = undefined
  selected.value = 0
  void load.reload()
})

const filterProblem = computed(() => {
  const error = load.error.value
  return error instanceof ApiProblem && error.code.startsWith('filter.') ? error.title : ''
})
const loadWords = computed(() => filterProblem.value === '' ? load.words.value : '')

const selectedRow = computed(() => rows.value[selected.value])
watch(() => selectedRow.value?.number, () => {
  selectedSince.value = Date.now()
})

// What a decision made from the selected row sends (PF61): its run and the decisions that hold its axes.
const deciding = useDecide({
  project: () => project.value,
  number: () => selectedRow.value?.number,
  shown: () => selectedRow.value && { run: selectedRow.value.run, judgementDecision: selectedRow.value.judgementDecision, lifecycleDecision: selectedRow.value.lifecycleDecision, since: selectedSince.value },
  lifecycle: () => selectedRow.value?.lifecycle,
  // The decided row stays where it is, selected, and says what holds now; the queue is read again when the person asks.
  async done(_outcome, finding) {
    try {
      const { data } = await api.GET('/v1/projects/{project}/findings/{finding}', { params: { path: { project: project.value, finding } } })
      if (data === undefined) {
        throw new Error('the platform answered the finding with nothing')
      }
      rows.value = rows.value.map(row => row.number === finding ? rowAfter(row, data) : row)
      selectedSince.value = Date.now()
    } catch {
      // The row cannot say what holds now: the queue is read again, which shows it.
      await load.reload()
    }
    await focusSelected()
  },
})

async function focusSelected() {
  await nextTick()
  const row = root.value?.querySelector<HTMLElement>('tr[aria-selected="true"]')
  row?.focus({ preventScroll: true })
  // The page's scroll padding keeps the row clear of the sticky header.
  row?.scrollIntoView({ block: 'nearest' })
}

async function more() {
  const after = counts.value?.next
  if (after === undefined) {
    return
  }
  await loadingMore.run(() => fetchQueue(after), page => take(page, rows.value))
}

async function move(step: 1 | -1) {
  const target = selected.value + step
  if (target >= rows.value.length && counts.value?.next !== undefined) {
    const before = rows.value.length
    await more()
    selected.value = Math.min(before, rows.value.length - 1)
  } else if (target >= 0 && target < rows.value.length) {
    selected.value = target
  }
  await focusSelected()
}

function select(index: number) {
  selected.value = index
}

function open() {
  const row = selectedRow.value
  if (row) {
    void router.push({ name: 'finding', params: { project: project.value, finding: row.number }, query: route.query })
  }
}

function apply() {
  const text = sameWords(line.value) === sameWords(defaultLine) ? '' : line.value.trim()
  if (text === applied.value) {
    // The same line again is a new reading of the queue: the decided rows leave it.
    void load.reload()
  } else {
    void router.push({ query: text === '' ? {} : { q: text } })
  }
  filterField()?.blur()
}

function toggleDiscarded() {
  // The one word the key adds or takes away; every other word is the person's, sent as typed.
  const words = (applied.value || defaultLine).trim().split(/\s+/)
  const without = words.filter(word => word !== 'list:all')
  const text = (without.length === words.length ? [...words, 'list:all'] : without).join(' ')
  void router.push({ query: sameWords(text) === sameWords(defaultLine) ? {} : { q: text } })
}

function leaveFilter() {
  if (document.activeElement === filterField()) {
    line.value = applied.value || defaultLine
    filterField()?.blur()
  }
}

useKeys({
  j: () => void move(1),
  k: () => void move(-1),
  enter: (event) => {
    // On a button or a link, enter is that control's own.
    if (!(event.target instanceof HTMLButtonElement || event.target instanceof HTMLAnchorElement)) {
      open()
    }
  },
  '/': (event) => {
    event.preventDefault()
    filterField()?.focus()
    filterField()?.select()
  },
  d: toggleDiscarded,
  escape: leaveFilter,
  ...deciding.keys,
})

// A level is words in the text colour (the design's 3.2); a finding with none, or discarded, reads quieter.
const tint = (row: Row) => row.list === 'kept' && row.level ? 'text-foreground' : 'text-muted-foreground'

const empty = computed(() => {
  const queue = counts.value
  if (queue === undefined || rows.value.length > 0 || load.pending.value) {
    return ''
  }
  if (queue.lastRun === undefined) {
    return 'No result yet. Upload one: run quorum with -f json, then drop the file on Upload.'
  }
  if (applied.value === '' && (queue.total === 0 || queue.total === queue.discardedHidden)) {
    return `No kept finding in ${plural(queue.lastRun.number, 'run')}; ${queue.discardedHidden} discarded, shown with d.`
  }
  return `No finding matches ${applied.value || defaultLine}. Change the filter with /.`
})

const under = computed(() => {
  const queue = counts.value
  if (queue === undefined) {
    return ''
  }
  const run = queue.lastRun
  return [
    'unreviewed findings are always shown',
    discardedShown.value ? 'discarded findings shown (d hides them)' : `${queue.discardedHidden} discarded hidden (d shows them)`,
    ...run === undefined ? [] : [`run #${run.number}${run.head === undefined ? '' : ` of ${run.head.slice(0, 7)}`} is ${run.view === 'public' ? 'a public view' : 'a full result'}`],
  ].join(' · ')
})
</script>

<template>
  <section ref="root" class="py-4">
    <h1 class="sr-only">
      Queue
    </h1>

    <form class="flex flex-wrap items-end gap-3" @submit.prevent="apply">
      <Field class="w-[min(90vw,36rem)]">
        <FieldLabel for="filter">
          Filter
        </FieldLabel>
        <Input id="filter" v-model="line" data-filter autocomplete="off" spellcheck="false" aria-keyshortcuts="/" class="font-mono" />
      </Field>
      <p class="pb-1 text-sm text-muted-foreground" aria-live="polite">
        <template v-if="counts">
          {{ counts.shown }} of {{ counts.total }}
        </template>
      </p>
    </form>

    <p v-if="filterProblem" role="alert" class="mt-3 text-sm">
      <ShownText :text="filterProblem" />
    </p>
    <p v-if="loadWords" role="status" class="mt-3 text-sm text-muted-foreground">
      <ShownText :text="loadWords" />
    </p>

    <template v-if="counts">
      <div class="mt-3">
        <DecisionBar :deciding="deciding" :enabled="selectedRow !== undefined" :resolved="selectedRow?.lifecycle === 'resolved'" :restore-focus="focusSelected" />
      </div>

      <p v-if="empty" role="status" class="mt-4">
        <ShownText :text="empty" />
      </p>
      <table v-else class="mt-3 w-full border-collapse text-left text-sm">
        <caption class="sr-only">
          Findings
        </caption>
        <thead>
          <tr class="border-b border-border text-muted-foreground">
            <th class="py-1 pr-3 font-normal">
              Level
            </th>
            <th class="py-1 pr-3 font-normal">
              Profile
            </th>
            <th class="py-1 pr-3 font-normal">
              Votes
            </th>
            <th class="py-1 pr-3 font-normal">
              Triage
            </th>
            <th class="py-1 pr-3 font-normal">
              Proof
            </th>
            <th class="py-1 pr-3 font-normal">
              Where
            </th>
            <th class="py-1 font-normal">
              Claim
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, index) in rows"
            :key="row.number"
            :aria-selected="index === selected"
            :tabindex="index === selected ? 0 : -1"
            class="border-b border-border aria-selected:bg-selected aria-selected:shadow-[inset_3px_0_0_var(--qp-link)]"
            @click="select(index)"
          >
            <td class="py-1 pr-3 pl-2" :class="tint(row)">
              {{ levelWords(row) }}
            </td>
            <td class="py-1 pr-3">
              <ShownText :text="row.profile" />
            </td>
            <td class="py-1 pr-3 whitespace-nowrap">
              <VotesCell :votes="row.votes" />
            </td>
            <td class="py-1 pr-3 whitespace-nowrap">
              {{ judgementWords(row.judgement, row.lifecycle) }}
            </td>
            <td class="py-1 pr-3 whitespace-nowrap text-muted-foreground">
              not validated
            </td>
            <td class="py-0 pr-3 whitespace-nowrap">
              <RouterLink :to="{ name: 'finding', params: { project, finding: row.number }, query: route.query }" class="inline-flex min-h-6 items-center underline-offset-4 hover:underline">
                <ShownText :text="rowWhere(row)" />
              </RouterLink>
            </td>
            <td class="w-full max-w-0 truncate py-1">
              <ShownText :text="claimWords(row)" />
            </td>
          </tr>
        </tbody>
      </table>

      <div v-if="counts.next" class="mt-3">
        <Button variant="outline" :disabled="loadingMore.pending.value" @click="more">
          Show more findings
        </Button>
        <p v-if="loadingMore.words.value" role="status" class="mt-2 text-sm text-muted-foreground">
          <ShownText :text="loadingMore.words.value" />
        </p>
      </div>

      <p class="mt-4 text-sm text-muted-foreground">
        <ShownText :text="under" />
      </p>
      <p class="mt-1 text-sm text-muted-foreground">
        {{ proofsLine }}
      </p>
    </template>
  </section>
</template>
