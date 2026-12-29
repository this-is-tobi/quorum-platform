<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import VoteMark from '~/components/marks/VoteMark.vue'
import { keptWords } from '~/lib/words/votes'

/**
 * How the panel voted, as marks: one a lens, those that kept first, then those that failed, then those that rejected,
 * with 5 pixels between. The marks are one image named by the count of those that kept (`2 of 3 keep it`); the words
 * beside them say who dissents and who failed.
 */
const props = defineProps<{ votes: components['schemas']['Votes'] }>()

const pips = computed(() => {
  const { kept, total, failed } = props.votes
  const rejected = Math.max(0, total - kept - failed.length)
  const some = <K extends 'keep' | 'reject' | 'failed'>(kind: K, n: number) => Array.from<K>({ length: n }).fill(kind)
  return [...some('keep', kept), ...some('failed', failed.length), ...some('reject', rejected)]
})
</script>

<template>
  <span data-pips role="img" class="inline-flex flex-wrap gap-[5px]" :aria-label="keptWords(votes)">
    <VoteMark v-for="(kind, index) in pips" :key="index" :kind="kind" />
  </span>
</template>
