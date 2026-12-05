<script setup lang="ts">
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { evidenceRows } from '~/lib/words/finding'

/**
 * The evidence of a finding, row by row: the row that shows the cited line marked `▸`, the added and
 * context rows numbered by quorum's rule, and under them whether the quote matched. The rows are a
 * diff's text, drawn through `ShownText`.
 */
const props = defineProps<{
  evidence?: string
  evidenceRow?: number
  line: number
  quoteMatched?: boolean
}>()

const rows = computed(() => evidenceRows(props.evidence, props.evidenceRow, props.line))
</script>

<template>
  <div v-if="rows.length > 0">
    <ol class="overflow-x-auto rounded border border-border bg-surface py-1 font-mono text-sm" aria-label="Evidence">
      <li
        v-for="(row, index) in rows"
        :key="index"
        :aria-current="row.cited ? 'location' : undefined"
        class="flex gap-2 px-2 whitespace-pre"
        :class="{ 'font-semibold': row.cited }"
      >
        <span class="w-3 text-accent" aria-hidden="true">{{ row.cited ? '▸' : '' }}</span>
        <span class="min-w-[6ch] text-right text-muted">{{ row.number ?? '' }}</span>
        <span>{{ row.marker }}</span>
        <ShownText :text="row.text" />
      </li>
    </ol>
    <p v-if="props.quoteMatched !== undefined" class="mt-1 text-sm text-muted">
      <template v-if="props.quoteMatched">
        the quote matched line {{ props.line }}
      </template>
      <template v-else>
        the quote did not match the cited line
      </template>
    </p>
  </div>
</template>
