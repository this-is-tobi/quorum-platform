<script setup lang="ts">
import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import type { components } from '~/types/api'
import { CircleDashed, CircleX, Clock, GitMerge, Inbox, TriangleAlert } from '@lucide/vue'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { Skeleton } from '~/components/ui/skeleton'
import { loadWords } from '~/composables/useLoad'
import { useStats } from '~/composables/useStats'
import { filterLink } from '~/lib/filters'
import { attentionArchived, attentionEmpty, attentionTitle, attentionWhat, gaps, newNotJudged, openFindings, openRun, possibleMatches, refused, storedUnread, undecidedOld } from '~/lib/words/attention'

/**
 * What needs a person first (the design's 5.1): at most eight lines, each a count or a run and where to go on
 * it, in the order the platform sent them. On a project's dashboard the lines are of that project and leave its
 * name out; on the overview each names its project. On an archived project, which takes no decision, the lines that ask
 * for one (the findings nobody judged, the proposals that wait for an answer) are left out and the runs' lines stay. The card loads and fails on its own.
 */
type Item = components['schemas']['AttentionItem']

const props = defineProps<{ project?: string, archived?: { name: string } }>()
const router = useRouter()

const stats = useStats('/v1/attention', () => props.project === undefined ? {} : { project: props.project })

interface Line {
  key: string
  icon: Component
  text: string
  link: { label: string, to: RouteLocationRaw } | undefined
}

function lineOf(item: Item): Line | undefined {
  const name = props.project === undefined ? item.project.name : undefined
  const key = `${item.kind}-${item.project.slug}-${item.run ?? ''}`
  const run = item.run ?? 0
  const toRun = { label: openRun(run), to: { name: 'run', params: { project: item.project.slug, run } } }
  const toFindings = (label = openFindings) => {
    const to = filterLink(item.filter, router)
    return to === undefined ? undefined : { label, to }
  }
  switch (item.kind) {
    case 'undecided-old':
      return { key, icon: CircleDashed, text: undecidedOld(item.count ?? 0, name), link: toFindings() }
    case 'new-not-judged':
      return { key, icon: Inbox, text: newNotJudged(item.count ?? 0, run, name), link: toFindings() }
    case 'run-stored-unread':
      return { key, icon: Clock, text: storedUnread(run, name, item.version ?? '', item.newer ?? false), link: toRun }
    case 'run-refused':
      return { key, icon: CircleX, text: refused(run, name, item.reason ?? ''), link: toRun }
    case 'run-gaps':
      return { key, icon: TriangleAlert, text: gaps(run, name, item.count ?? 0, item.reason ?? ''), link: toRun }
    case 'proposals':
      return { key, icon: GitMerge, text: possibleMatches(item.count ?? 0, name), link: toFindings() }
    default:
      // A kind a later platform adds is not one this app can word: it is left out, never guessed at.
      return undefined
  }
}

const asksForDecision = (item: Item) => item.kind === 'undecided-old' || item.kind === 'new-not-judged' || item.kind === 'proposals'
const lines = computed(() => (stats.data.value?.items ?? [])
  .filter(item => props.archived === undefined || !asksForDecision(item))
  .slice(0, 8)
  .map(lineOf)
  .filter(line => line !== undefined))
const failure = computed(() => stats.error.value === undefined ? '' : loadWords(attentionWhat, { error: stats.error.value, pending: false, slow: false }))
</script>

<template>
  <section :aria-label="attentionTitle" class="rounded-xl border bg-card p-5 text-card-foreground shadow-xs">
    <h2 class="mb-4 text-sm/5 font-semibold">
      {{ attentionTitle }}
    </h2>
    <ProblemNotice v-if="failure" :message="failure" @reload="stats.reload()" />
    <template v-else-if="stats.data.value">
      <ul v-if="lines.length > 0">
        <li v-for="line in lines" :key="line.key" class="flex items-start gap-3 border-t py-3 first:border-t-0 first:pt-0 last:pb-0">
          <component :is="line.icon" class="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <div class="flex min-w-0 flex-1 flex-wrap justify-between gap-x-4 gap-y-0.5">
            <span><ShownText :text="line.text" /></span>
            <RouterLink v-if="line.link" :to="line.link.to" class="inline-flex min-h-6 items-center font-medium whitespace-nowrap">
              {{ line.link.label }}
            </RouterLink>
          </div>
        </li>
      </ul>
      <p v-else class="text-sm text-muted-foreground">
        <ShownText v-if="archived" :text="attentionArchived(archived.name)" />
        <template v-else>
          {{ attentionEmpty }}
        </template>
      </p>
    </template>
    <Skeleton v-else-if="stats.slow.value" class="h-16 w-full" />
  </section>
</template>
