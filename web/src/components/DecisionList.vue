<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { cards, decisionLine, expiredLine } from '~/lib/words/finding'

/**
 * A finding's decisions, the newest first (the design's 5.5): `<the judgement's words | resolved | reopened> · <name> · <time>`,
 * ` · expires <date>` for a not exploitable one and ` · in a batch of <n>` for one made with others, and the note on a line of its own.
 * A suppression says itself (`Suppressed by <name> · until <date> · re-check when its row changes`), and a suppression whose days
 * were over has its line of `Suppression expired on <date>` on top, with no time: nobody decided it.
 * The name and the note are a person's text: both are drawn through `ShownText`, and the time is a `<time>` (`RelativeTime`).
 */
const props = defineProps<{ decisions: components['schemas']['Decision'][], suppression?: components['schemas']['SuppressionState'] }>()

// The page gives them the newest first; a list that is not is put so.
const lines = computed(() => [
  ...props.suppression?.expired === undefined ? [] : [{ id: 'suppression-expired', head: expiredLine(props.suppression.expired.on), at: undefined, tail: '', note: undefined }],
  ...props.decisions.toSorted((a, b) => b.createdAt.localeCompare(a.createdAt)).map(decision => ({ id: decision.id, note: undefined, ...decisionLine(decision) })),
])
</script>

<template>
  <p v-if="lines.length === 0" class="text-muted-foreground">
    {{ cards.noDecisions }}
  </p>
  <ol v-else class="flex flex-col gap-3.5">
    <li v-for="line in lines" :key="line.id">
      <p><ShownText :text="line.head" /><RelativeTime v-if="line.at !== undefined" :at="line.at" /><ShownText :text="line.tail" /></p>
      <p v-if="line.note" class="whitespace-pre-wrap text-muted-foreground">
        <ShownText :text="line.note" />
      </p>
    </li>
  </ol>
</template>
