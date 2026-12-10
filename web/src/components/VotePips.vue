<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import VotePip from '~/components/VotePip.vue'
import { votesWords } from '~/lib/words/votes'

/**
 * How the panel voted (the design's 3.2): one pip a lens in the text colour, filled for `keep`, an outline for `reject`
 * and an outline crossed for `failed`, 10 pixels with 4 between. The pips are `aria-hidden`: the words beside them
 * (`3 of 3`, `2 of 3, defenses dissents`, `, 1 failed (503)`) carry the votes.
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
      <VotePip v-for="(kind, index) in pips" :key="index" :kind="kind" />
    </span>
    <ShownText :text="votesWords(votes)" class="min-w-0 sm:truncate" />
  </span>
</template>
