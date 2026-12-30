<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import StateBar from '~/components/StateBar.vue'
import { useCardState } from '~/composables/useCardState'
import { loadWords } from '~/composables/useLoad'
import { useStats } from '~/composables/useStats'
import { filterLink } from '~/lib/filters'
import { countsOf, judged } from '~/lib/seats'
import { shownText } from '~/lib/shown-text'
import { foldersNote, foldersWhat, folderWords, waitingInFolder, waitingOf } from '~/lib/words/dashboard'
import { countsWords } from '~/lib/words/seats'
import { count } from '~/lib/words/values'

/**
 * The folders with the most to judge, each as a bar of its findings, for a project with more than a half circle
 * seats. A bar is as long as its folder's seated findings; the name opens them, and the count the ones that wait,
 * whose link is named with the folder too, since the figure alone does not say whose it is.
 */
const props = defineProps<{ project: string }>()

const router = useRouter()
const stats = useStats('/v1/stats/open', () => ({ by: 'folder' as const, project: props.project }))
const { state, failure } = useCardState(stats, foldersWhat, () => false)
const loading = computed(() => loadWords(foldersWhat, { error: undefined, pending: stats.pending.value, slow: stats.slow.value }))

const rows = computed(() => {
  const groups = (stats.data.value?.groups ?? []).map(group => ({ group, counts: countsOf(group) }))
  const most = Math.max(0, ...groups.map(({ counts }) => judged.reduce((sum, judgement) => sum + counts[judgement], 0)))
  return groups.map(({ group, counts }) => {
    const name = folderWords(group.key)
    const figure = count(group.undecided.count)
    const said = waitingOf(group.undecided.count, group.open.count, group.suppressed.count)
    return {
      key: group.key,
      name,
      counts,
      most,
      label: `${shownText(name)}: ${countsWords(counts)}`,
      figure,
      rest: said.slice(figure.length),
      open: filterLink(group.open.filter, router),
      waiting: group.undecided.count > 0 ? filterLink(group.undecided.filter, router) : undefined,
      waitingName: waitingInFolder(said, group.key),
    }
  })
})
</script>

<template>
  <ProblemNotice v-if="state === 'error'" :message="failure ?? ''" @reload="stats.reload()" />
  <template v-else-if="state === 'ready'">
    <ul class="qp-sheet py-2.5">
      <li v-for="row in rows" :key="row.key" data-folder class="grid grid-cols-[minmax(0,1fr)_fit-content(45%)] items-center gap-x-4 sm:gap-x-6 gap-y-1.5 border-border px-4 py-2.5 not-first:border-t sm:grid-cols-[minmax(0,13.75rem)_minmax(0,1fr)_9.375rem] sm:px-7 cramped:grid-cols-1">
        <span data-name class="min-w-0 font-mono text-sm font-semibold wrap-anywhere">
          <RouterLink v-if="row.open" :to="row.open" class="inline-flex min-h-6 items-center text-inherit"><ShownText :text="row.name" /></RouterLink>
          <ShownText v-else :text="row.name" />
        </span>
        <!-- Each row is a grid of its own: the columns beside the bar are of fixed widths, so that every bar has the same
             room and two bars compare. The cell stands when a folder has nothing to draw a bar of. -->
        <div data-bar class="min-w-0 max-sm:col-span-2 max-sm:row-start-2 cramped:col-span-1 cramped:row-start-3">
          <StateBar :counts="row.counts" :max="row.most" :label="row.label" />
        </div>
        <component :is="row.waiting ? RouterLink : 'span'" data-waiting :to="row.waiting" :aria-label="row.waiting ? row.waitingName : undefined" class="flex min-h-6 items-center justify-end text-right text-muted-foreground cramped:row-start-2 cramped:justify-start cramped:text-left">
          <span class="text-balance"><b class="font-[650] text-foreground">{{ row.figure }}</b>{{ row.rest }}</span>
        </component>
      </li>
    </ul>
    <p class="mt-2.5 text-sm text-muted-foreground">
      {{ foldersNote(rows.length, stats.data.value?.folders ?? rows.length) }}
    </p>
  </template>
  <p v-else role="status" data-loading class="min-h-6 text-muted-foreground">
    {{ loading }}
  </p>
</template>
