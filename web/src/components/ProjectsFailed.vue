<script setup lang="ts">
import ProblemNotice from '~/components/ProblemNotice.vue'
import { useProjects } from '~/composables/useProjects'
import { projectsFailed } from '~/lib/words/shell'

/**
 * What the shell and every page that needs the list of projects say when it did not load (Decision 16): the
 * problem's title in the one sentence, and a `Reload` that asks for the list again. The title is the platform's
 * text, drawn through `ShownText`. `bare` is for a place that is a sheet already.
 */
defineProps<{ title: string, bare?: boolean }>()

const { reload } = useProjects()
</script>

<template>
  <ProblemNotice :message="projectsFailed(title)" :bare="bare" @reload="reload()" />
</template>
