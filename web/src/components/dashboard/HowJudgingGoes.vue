<script setup lang="ts">
import ClaimsHeld from '~/components/charts/graphs/ClaimsHeld.vue'
import JudgementTime from '~/components/charts/graphs/JudgementTime.vue'
import UndecidedAge from '~/components/charts/graphs/UndecidedAge.vue'
import { sheetGraph } from '~/lib/graph-sheet'
import { judgedWeek, partTitles } from '~/lib/words/dashboard'

/**
 * How findings are judged: the week in a sentence, then how long the undecided have waited, how soon a first judgement
 * comes and how often the panel was right, side by side. With no project the graphs are of every one the person holds,
 * without the last, which the platform answers for one project at a time. The week is what the page already read;
 * while it says none, the sentence waits.
 */
defineProps<{ project?: string, week?: { judged: number, medianMs?: number } }>()
</script>

<template>
  <section class="min-w-0">
    <h2 class="qp-heading mb-1">
      {{ partTitles.judging }}
    </h2>
    <p v-if="week" data-week class="mb-3 text-sm">
      {{ judgedWeek(week.judged, week.medianMs) }}
    </p>
    <div class="qp-sheet grid px-4 sm:px-7" :class="project === undefined ? 'min-[58.75rem]:grid-cols-2' : 'min-[58.75rem]:grid-cols-3'">
      <UndecidedAge :project="project" level="h3" surface="within" :class="sheetGraph" />
      <JudgementTime :project="project" level="h3" surface="within" :class="sheetGraph" />
      <ClaimsHeld v-if="project !== undefined" :project="project" level="h3" surface="within" :class="sheetGraph" />
    </div>
  </section>
</template>
