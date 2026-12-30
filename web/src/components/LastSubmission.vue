<script setup lang="ts">
import { Clock } from '@lucide/vue'
import { RouterLink } from 'vue-router'
import RelativeTime from '~/components/RelativeTime.vue'
import { waitingFirst } from '~/lib/words/ci'

/**
 * Whether CI has submitted to a project: the newest run it submitted, linked, with its time; else that the platform waits
 * for a first one; else nothing. The words around the run are the caller's, which differ with where the line stands.
 */
defineProps<{
  project: string
  submission?: { before: string, run: string, between: string, number: number, at: string }
  waiting: boolean
}>()
</script>

<template>
  <p v-if="submission">
    {{ submission.before }}<RouterLink :to="{ name: 'run', params: { project, run: submission.number } }" class="font-semibold underline underline-offset-3">{{ submission.run }}</RouterLink>{{ submission.between }}<RelativeTime :at="submission.at" />
  </p>
  <p v-else-if="waiting" class="flex items-center gap-2 text-muted-foreground">
    <Clock aria-hidden="true" class="size-4 shrink-0" />
    {{ waitingFirst }}
  </p>
</template>
