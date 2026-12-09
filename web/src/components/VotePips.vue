<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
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
  const some = (kind: string, n: number) => Array.from<string>({ length: n }).fill(kind)
  return [...some('keep', kept), ...some('failed', failed.length), ...some('reject', rejected)]
})

const base = 'size-2.5 shrink-0 rounded-full border-[1.5px] border-foreground'
const looks: Record<string, string> = {
  keep: 'bg-foreground',
  reject: '',
  failed: 'bg-[linear-gradient(135deg,transparent_calc(50%-0.75px),var(--foreground)_calc(50%-0.75px)_calc(50%+0.75px),transparent_calc(50%+0.75px))]',
}
</script>

<template>
  <span class="inline-flex items-center gap-2">
    <span data-pips class="inline-flex shrink-0 gap-1" aria-hidden="true">
      <i v-for="(kind, index) in pips" :key="index" :data-pip="kind" :class="[base, looks[kind]]" />
    </span>
    <ShownText :text="votesWords(votes)" />
  </span>
</template>
