<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import type { components } from '~/types/api'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import RunMark from '~/components/marks/RunMark.vue'
import StateMark from '~/components/marks/StateMark.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { loadWords } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { useStats } from '~/composables/useStats'
import { filterLink } from '~/lib/filters'
import { attentionTitle, attentionWhat, compareThem, gaps, judgeThem, newNotJudged, openFindings, openRun, possibleMatches, refused, staleFindings, storedUnread, undecidedOld } from '~/lib/words/attention'

/**
 * What else needs a person (the design's 5.1): at most eight lines, each a count or a run and where to go on it, in
 * the order the platform sent them, each opened by the mark of what it is about. On a project's dashboard the lines
 * are of that project and leave its name out, and the findings nobody decided for 14 days come first, as the page's
 * summary counted them; across projects each line names its project. On an archived project, which takes no
 * decision, the lines that ask for one are left out and the runs' lines stay. With nothing to say the part is not
 * drawn at all, so while its read runs it draws no heading unless it already holds a line. It loads and fails on its own.
 */
type Item = components['schemas']['AttentionItem']
type Filter = components['schemas']['QueueFilter']

const props = defineProps<{ project?: string, archived?: boolean, stale?: { count: number, of: number, filter?: Filter } }>()
const router = useRouter()
const session = useSession()

const stats = useStats('/v1/attention', () => props.project === undefined ? {} : { project: props.project })

interface Line {
  key: string
  run?: 'gaps' | 'unread' | 'refused'
  text: string
  link: { label: string, to: RouteLocationRaw } | undefined
}

// A link to findings asks whoever may decide on them to do it, and anyone else to open them.
function toFindings(filter: Filter | undefined, project: string, asks: string) {
  const to = filterLink(filter, router)
  return to === undefined ? undefined : { label: session.can('decisions.write', project) ? asks : openFindings, to }
}

function lineOf(item: Item): Line | undefined {
  const { slug } = item.project
  const name = props.project === undefined ? item.project.name : undefined
  const key = `${item.kind}-${slug}-${item.run ?? ''}`
  const run = item.run ?? 0
  const toRun = { label: openRun(run), to: { name: 'run', params: { project: slug, run } } }
  switch (item.kind) {
    case 'undecided-old':
      return { key, text: undecidedOld(item.count ?? 0, name), link: toFindings(item.filter, slug, judgeThem) }
    case 'new-not-judged':
      return { key, text: newNotJudged(item.count ?? 0, run, name), link: toFindings(item.filter, slug, judgeThem) }
    case 'run-stored-unread':
      return { key, run: 'unread', text: storedUnread(run, name, item.version ?? '', item.newer ?? false), link: toRun }
    case 'run-refused':
      return { key, run: 'refused', text: refused(run, name, item.reason ?? ''), link: toRun }
    case 'run-gaps':
      return { key, run: 'gaps', text: gaps(run, name, item.count ?? 0, item.reason ?? ''), link: toRun }
    case 'proposals':
      return { key, text: possibleMatches(item.count ?? 0, name), link: toFindings(item.filter, slug, compareThem) }
    default:
      // A kind a later platform adds is not one this app can word: it is left out, never guessed at.
      return undefined
  }
}

const staleLine = computed<Line[]>(() => props.archived || !props.stale?.count
  ? []
  : [{ key: 'stale', text: staleFindings(props.stale.count, props.stale.of), link: toFindings(props.stale.filter, props.project ?? '', judgeThem) }])

const asksForDecision = (item: Item) => item.kind === 'undecided-old' || item.kind === 'new-not-judged' || item.kind === 'proposals'
const lines = computed(() => [
  ...staleLine.value,
  ...(stats.data.value?.items ?? [])
    .filter(item => !props.archived || !asksForDecision(item))
    .map(lineOf)
    .filter(line => line !== undefined),
].slice(0, 8))
const failure = computed(() => stats.error.value === undefined ? '' : loadWords(attentionWhat, { error: stats.error.value, pending: false, slow: false }))
// Not all there is to say is known yet: what waits for the page's parts waits for this one by its mark.
const reading = computed(() => stats.data.value === null && stats.error.value === undefined)
</script>

<template>
  <section v-if="lines.length > 0 || failure" :aria-label="attentionTitle" :data-loading="reading ? '' : undefined">
    <h2 class="qp-heading mb-3.5">
      {{ attentionTitle }}
    </h2>
    <div class="qp-sheet text-card-foreground">
      <ProblemNotice v-if="failure" class="m-3 w-auto" :message="failure" @reload="stats.reload()" />
      <ul v-if="lines.length > 0" class="divide-y">
        <li v-for="line in lines" :key="line.key" class="grid grid-cols-[1.125rem_minmax(0,1fr)_auto] items-center gap-x-3.5 gap-y-1 px-6.5 py-3 max-sm:grid-cols-[1.125rem_minmax(0,1fr)] max-sm:px-4.5">
          <RunMark v-if="line.run" :state="line.run" />
          <StateMark v-else judgement="undecided" />
          <span class="min-w-0 wrap-anywhere"><ShownText :text="line.text" /></span>
          <RouterLink v-if="line.link" :to="line.link.to" class="inline-flex min-h-6 items-center justify-self-end font-semibold underline underline-offset-3 max-sm:col-start-2 max-sm:justify-self-start">
            {{ line.link.label }}
          </RouterLink>
        </li>
      </ul>
    </div>
  </section>
  <span v-else-if="reading" data-loading hidden />
</template>
