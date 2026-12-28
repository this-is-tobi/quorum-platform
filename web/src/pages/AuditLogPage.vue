<script setup lang="ts">
import type { components } from '~/types/api'
import { CircleCheck, Clock, OctagonX, ScrollText } from '@lucide/vue'
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import PageHead from '~/components/PageHead.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Field, FieldLabel } from '~/components/ui/field'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useLoad } from '~/composables/useLoad'
import { useLoadMore } from '~/composables/useLoadMore'
import { useNow } from '~/composables/useNow'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { api } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { auditAction, auditActor, auditColumns, auditFilterLabels, auditFilters, auditLead, auditLine, auditTarget, auditTitle, auditWhat, brokenAdvice, brokenWords, chainWords, entriesHold, moreAudit, nothingMatches, nothingRecorded, showMoreEntries, trailStarts, uncheckedWords } from '~/lib/words/audit'
import { count } from '~/lib/words/values'

/**
 * The audit log: what the last check of the trail's chain found, then who did what, the newest first, a page at a time, each
 * entry a sentence that leads to the run or the finding it names. The two filters, what was done and on which project, are in the
 * address, so that a filtered log is a link and Back undoes a filter. A name is a person's own words, and is drawn as the text it is.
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
    listing.value?.querySelectorAll<HTMLElement>('tbody th[scope="row"]')[index]?.focus()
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
const lines = computed(() => entries.value.map(entry => ({ entry, who: auditActor(entry.actor), ...auditLine(entry), target: auditTarget(entry) })))

const heading = 'text-muted-foreground text-xs/4 font-medium tracking-[0.04em] uppercase'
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

    <template v-if="checked">
      <Alert v-if="chain.state === 'broken'" class="[&>svg]:text-(--qp-true)">
        <OctagonX aria-hidden="true" />
        <AlertTitle>{{ chain.title }}</AlertTitle>
        <AlertDescription>
          <p>{{ brokenWords(check?.why) }} {{ brokenAdvice }}</p>
        </AlertDescription>
      </Alert>
      <section v-else aria-labelledby="audit-chain" class="qp-sheet text-card-foreground flex gap-3 p-5 text-sm">
        <CircleCheck v-if="chain.state === 'holds'" class="mt-0.5 size-4 shrink-0 text-(--qp-good)" aria-hidden="true" />
        <Clock v-else class="text-muted-foreground mt-0.5 size-4 shrink-0" aria-hidden="true" />
        <div class="min-w-0">
          <h2 id="audit-chain" class="qp-heading">
            {{ chain.title }}
          </h2>
          <p class="text-muted-foreground mt-1">
            <template v-if="check">
              {{ entriesHold(check.entries) }} checked <RelativeTime :at="check.at" :now="now" />.
            </template>
            <template v-else>
              {{ uncheckedWords }}
            </template>
          </p>
        </div>
      </section>
    </template>

    <form class="flex flex-wrap items-end gap-3" @submit.prevent>
      <Field class="w-auto">
        <FieldLabel :for="whatId">
          {{ auditFilterLabels.what }}
        </FieldLabel>
        <NativeSelect :id="whatId" v-model="what">
          <NativeSelectOption v-for="known in auditFilters" :key="known.value" :value="known.value">
            {{ known.label }}
          </NativeSelectOption>
        </NativeSelect>
      </Field>
      <Field class="w-auto min-w-0">
        <FieldLabel for="audit-project">
          {{ auditFilterLabels.project }}
        </FieldLabel>
        <NativeSelect id="audit-project" v-model="on" class="max-w-64">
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
      </Field>
      <Button v-if="filtered && lines.length > 0" type="button" variant="ghost" @click="clearFilters">
        {{ auditFilterLabels.clear }}
      </Button>
    </form>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="load.words.value" role="status" class="text-muted-foreground text-sm">
      {{ load.words.value }}
    </p>

    <Empty v-else-if="read && lines.length === 0">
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

    <div v-else-if="read" ref="listing" class="qp-sheet text-card-foreground">
      <Table class="qp-stack">
        <TableCaption class="sr-only">
          {{ auditTitle }}
        </TableCaption>
        <TableHeader>
          <Row>
            <TableHead v-for="column in [auditColumns.entry, auditColumns.when, auditColumns.who, auditColumns.what, auditColumns.on]" :key="column" scope="col" :class="heading">
              {{ column }}
            </TableHead>
          </Row>
        </TableHeader>
        <TableBody>
          <Row v-for="{ entry, who, what: did, on: where, target } in lines" :key="entry.seq" class="h-(--qp-row)">
            <!-- The number takes no focus of its own: it is where the focus lands on the first entry of a page that was added. -->
            <TableHead scope="row" tabindex="-1" class="text-foreground rounded-sm tabular-nums">
              <span class="sm:hidden">{{ `${auditColumns.entry} ` }}</span>{{ count(entry.seq) }}
            </TableHead>
            <TableCell :data-label="auditColumns.when" class="whitespace-nowrap">
              <RelativeTime :at="entry.at" :now="now" />
            </TableCell>
            <TableCell :data-label="auditColumns.who" class="wrap-anywhere whitespace-normal">
              <ShownText :text="who" />
            </TableCell>
            <TableCell :data-label="auditColumns.what" class="wrap-anywhere whitespace-normal">
              <RouterLink v-if="target" :to="target" class="text-foreground hover:text-link inline-flex min-h-6 items-center underline underline-offset-4">
                <ShownText :text="did" />
              </RouterLink>
              <ShownText v-else :text="did" />
            </TableCell>
            <TableCell :data-label="auditColumns.on" class="wrap-anywhere whitespace-normal">
              <RouterLink v-if="entry.project?.slug" :to="{ name: 'dashboard', params: { project: entry.project.slug } }" class="text-foreground hover:text-link inline-flex min-h-6 items-center underline underline-offset-4">
                <ShownText :text="where" />
              </RouterLink>
              <ShownText v-else :text="where" class="text-muted-foreground" />
            </TableCell>
          </Row>
        </TableBody>
      </Table>
    </div>

    <div v-if="read && next" class="flex flex-col items-center gap-2">
      <Button variant="outline" :busy="more.pending.value" @click="readMore">
        {{ showMoreEntries }}
      </Button>
      <p v-if="more.words.value" role="status" class="text-muted-foreground text-sm">
        <ShownText :text="more.words.value" />
      </p>
    </div>
    <p v-else-if="read && lines.length > 0 && !filtered" class="text-muted-foreground text-center text-sm">
      {{ trailStarts }}
    </p>
  </section>
</template>
