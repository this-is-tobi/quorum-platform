<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ExportButton from '~/components/ExportButton.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { Skeleton } from '~/components/ui/skeleton'
import { loadWords } from '~/composables/useLoad'
import { useStats } from '~/composables/useStats'
import { agreementOfTwo, disagreementWords, labelledWords, labelsCard, targetWords } from '~/lib/words/labels'

/**
 * How far a project's labels are: how many findings people said are true and how many false, what a measurement of the panel needs, how
 * far two people agree, and the findings that wait for one more. It names nobody and no finding, and no figure of it is a percentage:
 * the counts are small, and each sentence gives them. Whoever may label is led to the page where they do, and whoever may export the
 * project to its files, two of which are made of the labels. It loads and fails on its own.
 */
const props = defineProps<{ project: string, name: string, mayLabel: boolean, mayExport: boolean }>()

const stats = useStats('/v1/projects/{project}/labels', () => ({ project: props.project }))

const lines = computed(() => {
  const labels = stats.data.value
  if (labels === null) {
    return []
  }
  // Nobody said anything that counts yet: how far that is from a measurement says nothing more.
  return labels.true + labels.false + labels.disagreements === 0
    ? [labelledWords(labels), labelsCard.none]
    : [labelledWords(labels), targetWords(labels), agreementOfTwo(labels), disagreementWords(labels.disagreements)].filter(line => line !== '')
})
const failure = computed(() => stats.error.value === undefined ? '' : loadWords(labelsCard.loading, { error: stats.error.value, pending: false, slow: false }))
</script>

<template>
  <section :aria-label="labelsCard.title" class="rounded-xl border bg-card p-5 text-card-foreground shadow-xs">
    <h2 class="mb-4 text-sm/5 font-semibold">
      {{ labelsCard.title }}
    </h2>
    <ProblemNotice v-if="failure" :message="failure" @reload="stats.reload()" />
    <div v-else-if="stats.data.value" class="flex flex-col items-start gap-1.5 text-sm">
      <p v-for="(line, index) in lines" :key="line" class="max-w-240" :class="index > 0 && 'text-muted-foreground'">
        <ShownText :text="line" />
      </p>
      <RouterLink v-if="mayLabel" :to="{ name: 'blind-labels', params: { project } }" class="inline-flex min-h-6 items-center font-medium">
        {{ labelsCard.go }}
      </RouterLink>
      <ExportButton v-if="mayExport" :project="project" :name="name" class="mt-1.5" />
    </div>
    <Skeleton v-else-if="stats.slow.value" class="h-16 w-full" />
  </section>
</template>
