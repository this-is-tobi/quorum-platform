<script setup lang="ts">
import ClaimsHeld from '~/components/charts/graphs/ClaimsHeld.vue'
import JudgementTime from '~/components/charts/graphs/JudgementTime.vue'
import UndecidedAge from '~/components/charts/graphs/UndecidedAge.vue'
import { judgedWeek, partTitles } from '~/lib/words/dashboard'
import WeekEverywhere from './WeekEverywhere.vue'

/**
 * How a project's findings are judged: the week in a sentence, then how long the undecided have waited, how soon a
 * first judgement comes and how often the panel was right, side by side. With no project it reads every one the
 * person holds, without the last graph, which the platform answers for one project at a time. A project's week is
 * what its page already read; while it says none, the sentence waits.
 */
defineProps<{ project?: string, week?: { judged: number, medianMs?: number } }>()

// The graphs share the part's sheet, a rule between each two, and none of them draws one of its own.
const graph = 'min-w-0 border-border py-6 not-first:border-t min-[940px]:px-7 min-[940px]:not-first:border-t-0 min-[940px]:not-first:border-l min-[940px]:first:pl-0 min-[940px]:last:pr-0'
</script>

<template>
  <section class="min-w-0">
    <h2 class="qp-heading mb-1">
      {{ partTitles.judging }}
    </h2>
    <p v-if="week" data-week class="mb-3 text-sm">
      {{ judgedWeek(week.judged, week.medianMs) }}
    </p>
    <WeekEverywhere v-else-if="project === undefined" />
    <div class="qp-sheet grid px-4 sm:px-7" :class="project === undefined ? 'min-[940px]:grid-cols-2' : 'min-[940px]:grid-cols-3'">
      <UndecidedAge :project="project" level="h3" surface="none" :class="graph" />
      <JudgementTime :project="project" level="h3" surface="none" :class="graph" />
      <ClaimsHeld v-if="project !== undefined" :project="project" level="h3" surface="none" :class="graph" />
    </div>
  </section>
</template>
