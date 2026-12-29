<script setup lang="ts">
import type { StatsRead } from '~/composables/useStats'
import { computed } from 'vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import { useCardState } from '~/composables/useCardState'
import { loadWords } from '~/composables/useLoad'
import { countsOf, findingsPerSeat, judged } from '~/lib/seats'
import { mapWhat, partTitles, suppressedUnlisted } from '~/lib/words/dashboard'
import { graphEmpty } from '~/lib/words/graphs'
import FileMap from './FileMap.vue'
import FolderBars from './FolderBars.vue'

/**
 * Where a project's findings are: by file, one a finding, while the half circle gives each a seat, and by folder
 * past that. It waits for the open figures, which say which of the two it is.
 */
const props = defineProps<{ project: string, open: StatsRead<'/v1/stats/open'> }>()

const { state, failure } = useCardState(props.open, mapWhat, () => false)
const loading = computed(() => loadWords(mapWhat, { error: undefined, pending: props.open.pending.value, slow: props.open.slow.value }))

const shape = computed(() => {
  const total = props.open.data.value?.total
  if (total === undefined || total.open.count === 0) {
    return 'none'
  }
  const counts = judged.map(judgement => countsOf(total)[judgement])
  if (counts.every(n => n === 0)) {
    return 'suppressed'
  }
  return findingsPerSeat(counts) > 1 ? 'folders' : 'files'
})
</script>

<template>
  <section class="min-w-0">
    <h2 class="qp-heading mb-3">
      {{ partTitles.where }}
    </h2>
    <ProblemNotice v-if="state === 'error'" :message="failure ?? ''" @reload="open.reload()" />
    <p v-else-if="state === 'loading'" role="status" data-loading class="min-h-6 text-muted-foreground">
      {{ loading }}
    </p>
    <p v-else-if="shape === 'none'" class="text-muted-foreground">
      {{ graphEmpty.open.title }}
    </p>
    <p v-else-if="shape === 'suppressed'" class="text-muted-foreground">
      {{ suppressedUnlisted }}
    </p>
    <FolderBars v-else-if="shape === 'folders'" :key="project" :project="project" />
    <FileMap v-else :key="project" :project="project" />
  </section>
</template>
