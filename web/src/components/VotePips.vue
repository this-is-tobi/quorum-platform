<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import VoteMark from '~/components/marks/VoteMark.vue'
import ShownText from '~/components/ShownText.vue'
import { votesWords } from '~/lib/words/votes'

/**
 * How the panel voted: one mark a lens, those that kept first, then those that failed, then those that rejected, with 4
 * pixels between. The marks are `aria-hidden`: the words beside them (`3 of 3`, `2 of 3, defenses dissents`,
 * `, 1 failed (503)`) carry the votes.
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
  <span class="inline-flex max-w-full items-center gap-2">
    <span data-pips class="inline-flex shrink-0 gap-1" aria-hidden="true">
      <VoteMark v-for="(kind, index) in pips" :key="index" :kind="kind" :size="14" />
    </span>
    <ShownText :text="votesWords(votes)" class="min-w-0 sm:truncate" />
  </span>
</template>
