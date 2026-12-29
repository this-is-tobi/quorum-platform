<script setup lang="ts">
import type { VoteLine } from '~/lib/words/finding'
import ClampedText from '~/components/ClampedText.vue'
import VoteMark from '~/components/marks/VoteMark.vue'
import ShownText from '~/components/ShownText.vue'
import { answerWords, tally, voteKind, votesName, voteWhy } from '~/lib/words/finding'

/**
 * The panel of a finding: its count, then a lens a row with the mark of its vote (`[data-seat]`, which the wires end on), its
 * answer and why. What the caller puts in its slot stands between the count and the rows, as the words of a public view do. All
 * of it is a result's text.
 */
defineProps<{ votes: VoteLine[] }>()
</script>

<template>
  <div>
    <p data-tally class="mb-5 flex flex-wrap items-baseline gap-x-[26px] gap-y-1">
      <span v-for="part in tally(votes)" :key="part.words">
        <b class="mr-[7px] text-[46px]/none font-[680] tracking-[-0.03em] font-stretch-[112%]">{{ part.count }}</b>{{ ' ' }}{{ part.words }}
      </span>
    </p>
    <slot />
    <ol :aria-label="votesName">
      <li v-for="vote in votes" :key="vote.lens" class="grid grid-cols-[28px_minmax(0,1fr)] gap-3.5 pb-[22px] last:pb-0">
        <span class="-mt-0.5 flex h-7" :data-seat="voteKind(vote.answer)">
          <VoteMark :kind="voteKind(vote.answer)" :size="28" />
        </span>
        <div class="min-w-0 wrap-anywhere">
          <h2 class="text-base/6 font-[650]">
            <ShownText :text="vote.lens" />{{ ' ' }}<span class="font-normal text-muted-foreground"><ShownText :text="answerWords(vote.answer)" /></span>
          </h2>
          <ClampedText v-if="voteWhy(vote) !== ''" :text="voteWhy(vote)" />
        </div>
      </li>
    </ol>
  </div>
</template>
