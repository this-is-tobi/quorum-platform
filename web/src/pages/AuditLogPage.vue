<script setup lang="ts">
import type { components } from '~/types/api'
import { ScrollText } from '@lucide/vue'
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import RunMark from '~/components/marks/RunMark.vue'
import PageHead from '~/components/PageHead.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { FieldLabel } from '~/components/ui/field'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { useLoad } from '~/composables/useLoad'
import { useLoadMore } from '~/composables/useLoadMore'
import { useNow } from '~/composables/useNow'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { api } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { trailDays } from '~/lib/trail'
import { auditAction, auditActor, auditFilterLabels, auditFilters, auditLead, auditLine, auditTarget, auditTitle, auditWhat, brokenAdvice, brokenWords, chainBreaksHere, chainWords, checkedWords, dayHeading, entryWhen, entryWords, moreAudit, nothingMatches, nothingRecorded, sealedWords, showMoreEntries, trailStarts, uncheckedWords } from '~/lib/words/audit'
import { count, relativeTimeInFull } from '~/lib/words/values'

/**
 * The audit log: what the platform's last check of the trail's chain found, then who did what, the newest first, a page at a
 * time, by day on the line of `trailDays`, each entry a sentence that leads to the run or the finding it names. The entry where
 * the chain breaks, when it is listed, says so and the line breaks around it. The two filters, what was done and on which
 * project, are one sentence of two selects held in the address, so that a filtered log is a link and Back undoes a filter. A
 * name is a person's own words, and is drawn as the text it is.
 */
type Page = components['schemas']['AuditPage']

const route = useRoute()
const router = useRouter()
const session = useSession()
const projects = useProjects()
const now = useNow()

const filter = computed(() => auditFilters.find(known => known.value === route.query.what) ?? auditFilters[0]!)
const project = computed(() => typeof route.query.project === 'string' ? route.query.project : '')
const filtered = computed(() => filter.value.value !== '' || project.value !== '')
const listed = computed(() => (projects.list.value ?? []).toSorted((a, b) => a.name.localeCompare(b.name)))
// A project the address names and the list does not hold is still what the select shows: the page lists what it asked for.
const unlisted = computed(() => project.value !== '' && !listed.value.some(known => known.slug === project.value))

const address = (what: string, slug: string) => ({ path: route.path, query: { ...what === '' ? {} : { what }, ...slug === '' ? {} : { project: slug } } })
const what = computed({ get: () => filter.value.value, set: value => void router.push(address(value, project.value)) })
const on = computed({ get: () => project.value, set: value => void router.push(address(filter.value.value, value)) })

const entries = shallowRef<Page['entries']>([])
const next = shallowRef<string>()
const check = shallowRef<Page['check']>()
const more = useLoadMore(moreAudit)
const listing = useTemplateRef<HTMLElement>('listing')
// Counts the readings of the first page, so that the end of one that another replaced says nothing to the next pages.
let readings = 0

async function fetchEntries(cursor?: string): Promise<Page> {
  const { data } = await api.GET('/v1/audit', {
    params: { query: { cursor, project: project.value === '' ? undefined : project.value, action: filter.value.actions.length === 0 ? undefined : [...filter.value.actions] } },
    // The platform reads the actions as one list, separated by commas.
    querySerializer: { array: { style: 'form', explode: false } },
  })
  if (data === undefined) {
    throw new Error('the platform answered the audit log with nothing')
  }
  return data
}

const load = useLoad(auditWhat, async () => {
  const mine = ++readings
  // A next page asked for until the log is read is the log's: it waits for the cursor of the log that is read.
  more.rereading()
  try {
    return await fetchEntries()
  } catch (failure) {
    if (mine === readings) {
      more.reset()
    }
    throw failure
  }
}, { role: session.role(), action: auditAction, can: rolesWith('audit.read') })

// The table is drawn from the answer `useLoad` kept: one a newer reading replaced never reaches it.
watch(load.data, (page) => {
  if (page === undefined) {
    return
  }
  entries.value = page.entries
  next.value = page.next
  check.value = page.check
  more.reset()
})

watch([() => filter.value.value, project], () => {
  entries.value = []
  next.value = undefined
  more.rereading()
  void load.reload()
})

// The button that asked for the last page leaves with it: the focus goes to the first entry the page added.
async function focusEntry(index: number) {
  await nextTick()
  if (focusLost()) {
    listing.value?.querySelectorAll<HTMLElement>('li[data-entry]')[index]?.focus()
  }
}

function readMore() {
  return more.run(async () => next.value === undefined ? undefined : fetchEntries(next.value), (page) => {
    if (page !== undefined) {
      const firstAdded = entries.value.length
      entries.value = [...entries.value, ...page.entries]
      next.value = page.next
      check.value = page.check
      void focusEntry(firstAdded)
    }
  })
}

const whatId = 'audit-what'
async function clearFilters() {
  await router.push({ path: route.path })
  // The button that held the focus goes with the sentence it stood under.
  await nextTick()
  document.getElementById(whatId)?.focus()
}

const read = computed(() => !load.pending.value && !load.error.value)
// What the card says is of the whole trail, so it stays while another filter's entries are read.
const checked = computed(() => load.data.value !== undefined && !load.error.value)
const chain = computed(() => chainWords(check.value))
const marks = { holds: 'whole', broken: 'refused', unchecked: 'unread' } as const

const days = computed(() => {
  const brokenAt = check.value?.holds === false ? check.value.brokenAt : undefined
  return trailDays(entries.value, { filtered: filtered.value, brokenAt, allRead: next.value === undefined }, now.value).map(day => ({
    day: day.day,
    over: day.over,
    when: entryWhen(day.day),
    lines: day.lines.map(line => ({ ...line, who: auditActor(line.entry.actor), ...auditLine(line.entry), target: auditTarget(line.entry) })),
  }))
})
// The newest entry's number is the longest: the column of the numbers is as wide as it.
const widest = computed(() => `${count(entries.value[0]?.seq ?? 0).length}ch`)

// The line between two rings: whole between neighbours, dashed where entries are left out, in the colour of danger where the chain breaks.
const joins = { solid: 'border-input', dashed: 'border-dashed border-input', broken: 'border-dashed border-(--qp-true)' } as const
const choice = 'h-9 max-w-60 py-0 text-base text-foreground'
</script>

<template>
  <section class="flex flex-col gap-6">
    <PageHead :title="auditTitle">
      <template #lead>
        <p>{{ auditLead }}</p>
      </template>
    </PageHead>

    <!-- With no list, the filter has no project to offer. -->
    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" />

    <!-- Keyed by its state: a role added to a section already there announces nothing, a new alert is read out. -->
    <section
      v-if="checked"
      :key="chain.state"
      aria-labelledby="audit-chain"
      :role="chain.state === 'broken' ? 'alert' : undefined"
      class="qp-sheet flex gap-3.5 px-6.5 py-5 text-card-foreground cramped:px-3"
    >
      <RunMark :state="marks[chain.state]" :size="22" class="mt-0.5" />
      <div class="min-w-0">
        <h2 id="audit-chain" class="qp-heading">
          {{ chain.title }}
        </h2>
        <p class="mt-1 text-muted-foreground">
          <template v-if="chain.state === 'broken'">
            {{ brokenWords(check?.why) }} {{ brokenAdvice }}
          </template>
          <template v-else-if="check">
            {{ checkedWords(check.entries, check.at, now) }}<RelativeTime :at="check.at" :now="now" :words="relativeTimeInFull" />. {{ sealedWords(check) }}
          </template>
          <template v-else>
            {{ uncheckedWords }}
          </template>
        </p>
      </div>
    </section>

    <form class="flex flex-wrap items-center gap-x-2.5 gap-y-2 text-muted-foreground" @submit.prevent>
      <span class="inline-flex max-w-full items-center gap-2.5 cramped:flex-wrap">
        <span data-word>{{ auditFilterLabels.show }}</span>
        <FieldLabel :for="whatId" class="sr-only">
          {{ auditFilterLabels.what }}
        </FieldLabel>
        <NativeSelect :id="whatId" v-model="what" :class="choice">
          <NativeSelectOption v-for="known in auditFilters" :key="known.value" :value="known.value">
            {{ known.label }}
          </NativeSelectOption>
        </NativeSelect>
      </span>
      <span class="inline-flex max-w-full items-center gap-2.5 cramped:flex-wrap">
        <span data-word>{{ auditFilterLabels.on }}</span>
        <FieldLabel for="audit-project" class="sr-only">
          {{ auditFilterLabels.project }}
        </FieldLabel>
        <NativeSelect id="audit-project" v-model="on" :class="choice">
          <NativeSelectOption value="">
            {{ auditFilterLabels.everyProject }}
          </NativeSelectOption>
          <NativeSelectOption v-for="known in listed" :key="known.slug" :value="known.slug">
            {{ shownText(known.name) }}
          </NativeSelectOption>
          <NativeSelectOption v-if="unlisted" :value="project">
            {{ shownText(project) }}
          </NativeSelectOption>
        </NativeSelect>
      </span>
      <Button v-if="filtered && entries.length > 0" type="button" variant="ghost" @click="clearFilters">
        {{ auditFilterLabels.clear }}
      </Button>
    </form>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="load.words.value" role="status" class="text-sm text-muted-foreground">
      {{ load.words.value }}
    </p>

    <Empty v-else-if="read && entries.length === 0">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <ScrollText />
        </EmptyMedia>
        <EmptyTitle>{{ filtered ? nothingMatches : nothingRecorded }}</EmptyTitle>
      </EmptyHeader>
      <EmptyContent v-if="filtered">
        <Button type="button" variant="outline" size="sm" @click="clearFilters">
          {{ auditFilterLabels.clear }}
        </Button>
      </EmptyContent>
    </Empty>

    <!-- One grid for the whole list, so that every day's entries stand in the same columns. -->
    <section
      v-else-if="read"
      ref="listing"
      :aria-label="auditTitle"
      class="qp-sheet grid grid-cols-[max(2.75rem,var(--qp-entry))_0.875rem_minmax(0,1fr)] gap-x-3 px-4 py-1.5 text-card-foreground cramped:grid-cols-[0.875rem_minmax(0,1fr)] cramped:gap-x-2 cramped:px-2 min-[58.75rem]:grid-cols-[max(3.5rem,var(--qp-entry))_0.875rem_minmax(0,1fr)_8.125rem_7.5rem] min-[58.75rem]:px-6.5 min-[58.75rem]:pt-2 min-[58.75rem]:pb-3.5"
      :style="{ '--qp-entry': widest }"
    >
      <template v-for="day in days" :key="day.day">
        <div class="col-span-full grid grid-cols-subgrid">
          <span v-if="day.over" aria-hidden="true" class="relative col-start-2 cramped:col-start-1">
            <span data-line="over" :data-kind="day.over" class="absolute inset-y-0 left-1.5 border-l-2" :class="joins[day.over]" />
          </span>
          <h2 :id="`audit-day-${day.day}`" data-day class="col-start-3 cramped:col-start-2 pt-3.5 pb-1.5 text-sm font-medium text-muted-foreground">
            {{ dayHeading(day.day, now) }}
          </h2>
        </div>
        <!-- The role is said: Safari drops the list of a list that shows no markers. -->
        <ol role="list" :aria-labelledby="`audit-day-${day.day}`" class="col-span-full grid grid-cols-subgrid">
          <!-- An entry takes no focus of its own: it is where the focus lands on the first of a page that was added. -->
          <li v-for="line in day.lines" :key="line.entry.seq" data-entry :data-broken="line.broken ? '' : undefined" tabindex="-1" class="col-span-full grid grid-cols-subgrid items-start rounded-sm py-2.25">
            <span data-number class="col-start-1 row-start-1 text-right font-mono text-[0.84375rem]/[1.40625rem] text-muted-foreground tabular-nums cramped:order-last cramped:col-start-2 cramped:row-auto cramped:text-left">
              <!-- With no column of its own the number stands last, after the time, and says what it is; it is still read first. -->
              <span class="sr-only cramped:not-sr-only">{{ `${entryWords.entry} ` }}</span>{{ count(line.entry.seq) }}
            </span>
            <span aria-hidden="true" class="relative col-start-2 row-span-3 row-start-1 -my-2.25 self-stretch cramped:col-start-1 cramped:row-span-4 cramped:row-start-1">
              <!-- A broken line stops short of the ring: the gap is seen in every palette, where the dashes of a short row may close up.
                   The ring and the lines are all in rem, so that the gap holds at whatever size a reader sets their font. -->
              <span v-if="line.above" data-line="above" :data-kind="line.above" class="absolute top-0 left-1.5 border-l-2" :class="[joins[line.above], line.above === 'broken' ? 'h-2' : 'h-5']" />
              <span v-if="line.below" data-line="below" :data-kind="line.below" class="absolute bottom-0 left-1.5 border-l-2" :class="[joins[line.below], line.below === 'broken' ? 'top-8' : 'top-5']" />
              <span data-ring class="absolute top-[0.8125rem] left-0 size-3.5 rounded-full border-2" :class="line.broken ? 'border-(--qp-true) bg-(--qp-true) forced-colors:bg-[CanvasText]' : 'border-input bg-card'" />
            </span>
            <p class="col-start-3 row-start-1 min-w-0 wrap-anywhere cramped:col-start-2">
              <!-- The padding of an inline link makes it 24px to press and moves no line, so that the sentence still wraps. -->
              <b class="font-[650]"><ShownText :text="line.who" /></b>{{ ' ' }}<RouterLink v-if="line.target" :to="line.target" class="py-1.25 text-foreground underline underline-offset-4 hover:text-link">
                <ShownText :text="line.what" />
              </RouterLink><ShownText v-else :text="line.what" /><template v-if="line.broken">
                <!-- A screen reader hears the sentence end; the eye gets 10px, held by the space itself so that a wrapped line starts flush. -->
                <span class="sr-only">.</span><span class="[word-spacing:0.375rem]">{{ ' ' }}</span><span class="font-semibold text-destructive">{{ chainBreaksHere }}</span>
              </template>
            </p>
            <span data-on class="col-start-3 min-w-0 cramped:col-start-2 text-muted-foreground wrap-anywhere min-[58.75rem]:col-start-4 min-[58.75rem]:row-start-1">
              <span class="sr-only">{{ `${entryWords.on} ` }}</span>
              <RouterLink v-if="line.entry.project?.slug" :to="{ name: 'dashboard', params: { project: line.entry.project.slug } }" class="inline-flex min-h-6 min-w-6 items-center text-inherit underline underline-offset-4 hover:text-link min-[58.75rem]:-my-px">
                <ShownText :text="line.on" />
              </RouterLink>
              <ShownText v-else :text="line.on" />
            </span>
            <RelativeTime :at="line.entry.at" :now="now" :words="day.when" class="col-start-3 text-muted-foreground cramped:col-start-2 min-[58.75rem]:col-start-5 min-[58.75rem]:row-start-1 min-[58.75rem]:text-right" />
          </li>
        </ol>
      </template>
    </section>

    <div v-if="read && next" class="flex flex-col items-center gap-2">
      <Button variant="outline" :busy="more.pending.value" @click="readMore">
        {{ showMoreEntries }}
      </Button>
      <p v-if="more.words.value" role="status" class="text-muted-foreground text-sm">
        <ShownText :text="more.words.value" />
      </p>
    </div>
    <p v-else-if="read && !filtered && entries.at(-1)?.seq === 1" class="text-muted-foreground text-center text-sm">
      {{ trailStarts }}
    </p>
  </section>
</template>
