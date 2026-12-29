<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ExportButton from '~/components/ExportButton.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { loadWords } from '~/composables/useLoad'
import { useStats } from '~/composables/useStats'
import { agreementOfTwo, disagreementWords, labelledWords, labelsCard, meterWords, targetWords } from '~/lib/words/labels'

/**
 * How far a project's labels are: how far its true labels are from what a measurement of the panel needs, in words and
 * as a meter, then how many findings people said are true and how many false, how far two people agree, and the findings
 * that wait for one more. It names nobody and no finding, and no figure of it is a percentage: the counts are small, and
 * each sentence gives them. Whoever may label is led to the page where they do, and whoever may export the project to
 * its files, two of which are made of the labels. It loads and fails on its own.
 */
const props = defineProps<{ project: string, name: string, mayLabel: boolean, mayExport: boolean }>()

const stats = useStats('/v1/projects/{project}/labels', () => ({ project: props.project }))

// Nobody said anything that counts yet: how far that is from a measurement says nothing more.
const started = computed(() => {
  const labels = stats.data.value
  return labels !== null && labels.true + labels.false + labels.disagreements > 0
})

const lines = computed(() => {
  const labels = stats.data.value
  if (labels === null) {
    return []
  }
  return started.value
    ? [targetWords(labels), labelledWords(labels), agreementOfTwo(labels), disagreementWords(labels.disagreements)].filter(line => line !== '')
    : [labelledWords(labels), labelsCard.none]
})

const meter = computed(() => {
  const labels = stats.data.value
  return labels === null || !started.value
    ? undefined
    : { words: meterWords(labels.true, labels.target.from), width: `${Math.min(labels.true / labels.target.from, 1) * 100}%` }
})

const loading = computed(() => loadWords(labelsCard.loading, { error: undefined, pending: stats.pending.value, slow: stats.slow.value }))
const failure = computed(() => stats.error.value === undefined ? '' : loadWords(labelsCard.loading, { error: stats.error.value, pending: false, slow: false }))
</script>

<template>
  <section :aria-label="labelsCard.title" class="max-w-160">
    <h2 class="qp-heading mb-3.5">
      {{ labelsCard.title }}
    </h2>
    <ProblemNotice v-if="failure" :message="failure" @reload="stats.reload()" />
    <template v-else-if="stats.data.value">
      <p>
        <ShownText :text="lines[0] ?? ''" />
      </p>
      <div v-if="meter" role="img" :aria-label="meter.words" class="mt-3 h-3 overflow-hidden rounded-full border-[1.5px] border-input forced-colors:border-[CanvasText] forced-colors:[forced-color-adjust:none]">
        <span class="block h-full bg-foreground forced-colors:bg-[CanvasText]" :style="{ width: meter.width }" />
      </div>
      <p v-for="line in lines.slice(1)" :key="line" class="mt-1.5 text-sm text-muted-foreground">
        <ShownText :text="line" />
      </p>
      <div class="mt-4 flex flex-wrap items-center gap-2.5">
        <Button v-if="mayLabel" as-child variant="outline">
          <RouterLink :to="{ name: 'blind-labels', params: { project } }">
            {{ labelsCard.go }}
          </RouterLink>
        </Button>
        <ExportButton v-if="mayExport" :project="project" :name="name" />
      </div>
    </template>
    <p v-else role="status" data-loading class="min-h-6 text-sm text-muted-foreground">
      {{ loading }}
    </p>
  </section>
</template>
