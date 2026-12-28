<script setup lang="ts">
import type { VoteLine } from '~/lib/words/finding'
import ClampedText from '~/components/ClampedText.vue'
import VoteMark from '~/components/marks/VoteMark.vue'
import ShownText from '~/components/ShownText.vue'
import { voteWhy } from '~/lib/words/finding'

/**
 * The votes of the panel on a finding (the design's 5.5), a lens a line: the lens, its answer beside its mark, and why. The why
 * stands under the two, and beside them where the list is `wide` and the screen has the room. All of it is a result's text.
 */
defineProps<{ votes: VoteLine[], wide?: boolean }>()

const kindOf = (answer: string) => answer.startsWith('failed') ? 'failed' : answer === 'keep' ? 'keep' : 'reject'
</script>

<template>
  <ul data-slot="votes">
    <li
      v-for="vote in votes"
      :key="vote.lens"
      class="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-4 gap-y-1 border-t py-3 first:border-t-0 first:pt-0 last:pb-0"
      :class="wide && 'sm:grid-cols-[7.5rem_7rem_minmax(0,1fr)]'"
    >
      <span class="font-medium"><ShownText :text="vote.lens" /></span>
      <span class="inline-flex items-center gap-2 self-center justify-self-end" :class="wide && 'sm:justify-self-start'">
        <VoteMark :kind="kindOf(vote.answer)" :size="14" />
        <ShownText :text="vote.answer" />
      </span>
      <ClampedText v-if="voteWhy(vote) !== ''" :text="voteWhy(vote)" class="col-span-2" :class="wide && 'sm:col-span-1'" />
    </li>
  </ul>
</template>
