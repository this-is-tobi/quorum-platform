<script setup lang="ts">
import { computed } from 'vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import { useCardState } from '~/composables/useCardState'
import { loadWords } from '~/composables/useLoad'
import { useStats } from '~/composables/useStats'
import { judgedWeek, summaryWhat } from '~/lib/words/dashboard'

/** The sentence of the week's judgements across every project the person holds. */
const stats = useStats('/v1/stats/summary', () => ({}))
const { state, failure } = useCardState(stats, summaryWhat, () => false)
const loading = computed(() => loadWords(summaryWhat, { error: undefined, pending: stats.pending.value, slow: stats.slow.value }))
</script>

<template>
  <ProblemNotice v-if="state === 'error'" class="mb-3" :message="failure ?? ''" @reload="stats.reload()" />
  <p v-else-if="stats.data.value" data-week class="mb-3 text-sm">
    {{ judgedWeek(stats.data.value.judgedLast7Days, stats.data.value.medianDecisionMs) }}
  </p>
  <p v-else role="status" data-loading class="mb-3 min-h-5 text-sm text-muted-foreground">
    {{ loading }}
  </p>
</template>
