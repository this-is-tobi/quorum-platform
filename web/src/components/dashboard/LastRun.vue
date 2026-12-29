<script setup lang="ts">
import type { StatsRead } from '~/composables/useStats'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { loadWords } from '~/composables/useLoad'
import { repositoryLink } from '~/lib/repository'
import { shownText } from '~/lib/shown-text'
import { changeLine } from '~/lib/words/change'
import { aroundTime, defaultBranch, gapWords, lastRunKept, lastRunRead, lastRunResult, noSummary, partTitles, summaryWhat } from '~/lib/words/dashboard'
import { repositoryAt } from '~/lib/words/projects'
import { commitWords, numbered } from '~/lib/words/values'

/**
 * A project's last run in a sentence: what it read and when, what it kept, where it had gaps, then what the newest
 * pull request run changed, and the repository the runs read.
 */
const props = defineProps<{ project: string, summary: StatsRead<'/v1/projects/{project}'>, runs: StatsRead<'/v1/stats/runs'> }>()

const answer = computed(() => props.summary.data.value ?? undefined)
const run = computed(() => answer.value?.summary?.lastRun)
const change = computed(() => answer.value?.summary?.change)
const repository = computed(() => answer.value && repositoryLink(answer.value.repository))

// How many of the kept findings are new is the runs' figure: the sentence goes without it until they are read.
const made = computed(() => props.runs.data.value?.runs.find(stat => stat.number === run.value?.number)?.new)

// An answer with no summary is a failure of the read as much as a refusal is.
const problem = computed(() => props.summary.error.value ?? (answer.value !== undefined && answer.value.summary === undefined ? noSummary : undefined))
const failure = computed(() => loadWords(summaryWhat, { error: problem.value, pending: false, slow: false }))
const loading = computed(() => loadWords(summaryWhat, { error: undefined, pending: props.summary.pending.value, slow: props.summary.slow.value }))

const toRun = (number: number) => ({ name: 'run', params: { project: props.project, run: number } })

// The commit is code, and drawn as such between the words around it.
const commit = computed(() => run.value?.head === undefined ? undefined : shownText(commitWords(run.value.head)))
const read = computed(() => aroundTime(lastRunRead(commit.value), commit.value ?? ''))

// The line reads as a sentence here, on its own.
const changed = computed(() => {
  const line = change.value && changeLine(change.value.pullRequest, change.value.new, change.value.notSeen, change.value.gaps)
  return line && `${line.charAt(0).toUpperCase()}${line.slice(1)}`
})
</script>

<template>
  <section class="min-w-0">
    <h2 class="qp-heading mb-3">
      {{ partTitles.last }}
    </h2>
    <ProblemNotice v-if="problem !== undefined" :message="failure" @reload="summary.reload()" />
    <p v-else-if="!answer" role="status" data-loading class="min-h-6 text-muted-foreground">
      {{ loading }}
    </p>
    <div v-else class="text-sm wrap-anywhere">
      <p v-if="run" data-last>
        <RouterLink :to="toRun(run.number)" class="font-semibold underline underline-offset-3">
          Run {{ numbered(run.number) }}
        </RouterLink>{{ read[0] }}<code v-if="commit" class="font-mono">{{ commit }}</code>{{ read[1] }}<RelativeTime :at="run.receivedAt" />{{ lastRunResult(run.view) }} {{ lastRunKept(run.kept, made) }}<RouterLink v-if="run.gaps > 0" :to="toRun(run.number)" class="font-semibold underline underline-offset-3">{{ gapWords(run.gaps) }}</RouterLink><span v-else>{{ gapWords(run.gaps) }}</span>.
      </p>
      <p v-if="change" data-change class="mt-2">
        <RouterLink :to="toRun(change.run)" class="inline-flex min-h-6 items-center underline underline-offset-3">{{ changed }}</RouterLink>.
      </p>
      <p data-repository class="mt-2 flex flex-wrap items-center gap-x-3 text-muted-foreground">
        <a v-if="repository" :href="repository.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="inline-flex min-h-6 items-center underline underline-offset-3"><ShownText :text="repositoryAt(repository.host, repository.path)" /></a>
        <ShownText v-else :text="answer.repository" />
        <ShownText :text="defaultBranch(answer.defaultBranch)" />
      </p>
    </div>
  </section>
</template>
