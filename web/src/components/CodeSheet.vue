<script setup lang="ts">
import type { EvidenceRow } from '~/lib/words/finding'
import { computed } from 'vue'
import RunMark from '~/components/marks/RunMark.vue'
import ShownText from '~/components/ShownText.vue'
import { evidenceNames, insideWords, quoteWords } from '~/lib/words/finding'

/**
 * A finding's code on a sheet, under the file and the function it is in: the rows up to the cited one, what the caller puts
 * under it (the claim), the rows after it, and whether the quote is in them. The cited row is marked where it is
 * (`aria-current="location"`), and each list scrolls on its own and takes the focus, so that a keyboard reaches a long line.
 * With no cited row the code is one list and the caller's part follows it. With no code, `empty` stands where it would be.
 * The `head` slot draws what stands over the code in place of the file. The rows are a diff's text, drawn through `ShownText`.
 */
// The default is said because Vue reads a boolean prop that is not given as false, which would claim the quote is missing.
const props = withDefaults(defineProps<{
  file: string
  inside?: string
  rows: EvidenceRow[]
  /** Whether the quote was found in the rows; none where the result did not look for it. */
  quoted?: boolean
  /** What says there is no code; nothing is said without it. */
  empty?: string
}>(), { quoted: undefined, inside: undefined, empty: undefined })

// The rows in two halves, what the caller puts under the cited row standing between them.
const halves = computed(() => {
  const at = props.rows.findIndex(row => row.cited)
  const cut = at < 0 ? props.rows.length : at + 1
  return [
    { name: at < 0 ? evidenceNames.all : evidenceNames.before, rows: props.rows.slice(0, cut) },
    { name: evidenceNames.after, rows: props.rows.slice(cut) },
  ]
})
// Rows with no number, as those of a possible match, leave no column for them.
const numbered = computed(() => props.rows.some(row => row.number !== null))

const list = 'overflow-x-auto font-mono text-sm/[1.9]'
const row = 'grid min-w-max pr-5 whitespace-pre'
</script>

<template>
  <article data-sheet class="qp-sheet overflow-hidden text-card-foreground">
    <slot name="head">
      <p class="bg-muted px-[22px] py-[11px] font-mono text-sm wrap-anywhere">
        <ShownText class="font-semibold" :text="file" />
        <span v-if="inside !== undefined" class="text-muted-foreground">{{ ' ' }}<ShownText :text="insideWords(inside)" /></span>
      </p>
    </slot>

    <p v-if="rows.length === 0 && empty !== undefined" class="px-[18px] pt-4 pb-4 text-muted-foreground min-[940px]:pr-[30px] min-[940px]:pl-[82px]">
      <ShownText :text="empty" />
    </p>
    <template v-for="(half, side) in halves" :key="side">
      <slot v-if="side === 1" />
      <ol v-if="half.rows.length > 0" :class="list" :aria-label="half.name" tabindex="0">
        <li
          v-for="(line, at) in half.rows"
          :key="at"
          :aria-current="line.cited ? 'location' : undefined"
          :class="[row, numbered ? 'grid-cols-[62px_20px_auto]' : 'grid-cols-[0_20px_auto] pl-5', line.cited && 'bg-mark font-bold text-mark-ink forced-colors:outline-2 forced-colors:-outline-offset-2 forced-colors:outline-[CanvasText]']"
        >
          <span class="pr-3.5 text-right select-none" :class="!line.cited && 'text-muted-foreground'">{{ line.number ?? '' }}</span>
          <span class="select-none" :class="!line.cited && 'text-muted-foreground'">{{ line.marker }}</span>
          <ShownText :text="line.text" />
        </li>
      </ol>
    </template>

    <p v-if="quoted !== undefined && rows.length > 0" class="flex items-center gap-2 border-t px-[22px] py-[11px] text-sm text-muted-foreground">
      <RunMark :state="quoted ? 'whole' : 'gaps'" />
      {{ quoteWords(quoted) }}
    </p>
  </article>
</template>
