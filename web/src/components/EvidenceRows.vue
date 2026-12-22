<script setup lang="ts">
import { Check, TriangleAlert } from '@lucide/vue'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { evidenceRows, quoteWords } from '~/lib/words/finding'

/**
 * The evidence of a finding, row by row (the design's 5.5): the row that shows the cited line marked `▸` and tinted, the
 * added and context rows numbered by quorum's rule, and under them whether they hold the quote, in the words of `quoteWords`,
 * with a check when they do and a warning when they do not. The rows are a diff's text, drawn through `ShownText`. A row
 * wider than the card scrolls, and the list takes the focus so that a keyboard reaches it.
 */
// The default is said because Vue reads a boolean prop that is not given as false, which would claim the quote is missing.
const props = withDefaults(defineProps<{
  evidence?: string
  evidenceRow?: number
  line: number
  quoteMatched?: boolean
}>(), { quoteMatched: undefined })

const rows = computed(() => evidenceRows(props.evidence, props.evidenceRow, props.line))
</script>

<template>
  <div v-if="rows.length > 0">
    <ol class="overflow-x-auto rounded-lg border bg-[color-mix(in_srgb,var(--muted)_55%,var(--card))] py-2 font-mono text-[13px]/5" aria-label="Evidence" tabindex="0">
      <li
        v-for="(row, index) in rows"
        :key="index"
        :aria-current="row.cited ? 'location' : undefined"
        class="grid min-w-max grid-cols-[20px_40px_20px_auto] pr-5 whitespace-pre"
        :class="row.cited && 'bg-selected shadow-[inset_2px_0_0_var(--qp-link)]'"
      >
        <span class="text-center text-link" aria-hidden="true">{{ row.cited ? '▸' : '' }}</span>
        <span class="pr-2 text-right text-muted-foreground select-none" :class="row.cited && 'text-foreground'">{{ row.number ?? '' }}</span>
        <span class="text-center text-muted-foreground select-none">{{ row.marker }}</span>
        <ShownText :text="row.text" />
      </li>
    </ol>
    <p v-if="props.quoteMatched !== undefined" class="mt-2.5 flex items-center gap-1.5 text-sm text-muted-foreground">
      <Check v-if="props.quoteMatched" class="size-3.5 text-(--qp-status-good)" aria-hidden="true" />
      <TriangleAlert v-else class="size-3.5 text-(--qp-status-warning)" aria-hidden="true" />
      {{ quoteWords(props.quoteMatched) }}
    </p>
  </div>
</template>
