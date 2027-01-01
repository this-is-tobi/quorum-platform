<script setup lang="ts">
import type { TriageAction } from '~/lib/decision'
import { useResizeObserver } from '@vueuse/core'
import { computed, nextTick, onBeforeUnmount, useTemplateRef, watch } from 'vue'
import { Button } from '~/components/ui/button'
import { maxBatch } from '~/lib/decision'
import { bulk } from '~/lib/words/queue'

/**
 * The bar of bulk triage (the design's 5.4), sticky at the viewport's foot once a row is selected (but in a `cramped` window,
 * where it would take most of it: there it stands at the end of the list and keeps no room): how many are
 * selected, the actions of the row menu as buttons, in shorter words, and `Clear`. When every row shown is selected and more match,
 * up to the 100 a batch may hold, one more button selects them all, once the list the address asks for is read. While it shows,
 * the document keeps the bar's own height (it wraps, so it is measured into `--qp-bulk`) and a room that grows with the reader's
 * text as scroll padding at its foot (`has-bulk`, WCAG 2.4.11), so that a focused control is never under it. When that button
 * leaves under the focus, because every finding is loaded now, the focus goes to the first action. Across projects, a person may
 * decide some of what is selected and not the rest: the bar says how many, its actions are about those alone, and it has none
 * when there are none. It decides nothing: the page that holds it does.
 */
const props = defineProps<{
  count: number
  /** How many of the selected findings the person may decide, which the actions are about. */
  deciding: number
  /** Whether every selected finding is resolved, which turns `Resolve` into `Reopen`. */
  allResolved: boolean
  /** Whether every row shown is selected. */
  everyShownSelected: boolean
  /** How many rows are loaded, and how many the filter matches over every page. */
  loaded: number
  matching: number
  busy?: boolean
  /** Whether the list is being read again: the rows are still the ones before, so what more of them match is not known. */
  reading?: boolean
}>()
const emit = defineEmits<{ act: [action: TriageAction], clear: [], selectAll: [] }>()

const shown = computed(() => props.count > 0)
const offersAll = computed(() => props.everyShownSelected && props.matching > props.loaded && props.matching <= maxBatch)
const actions = computed<Array<keyof typeof bulk.actions>>(() => props.deciding === 0 ? [] : ['true', 'not-exploitable', 'false', 'undecided', props.allResolved ? 'reopen' : 'resolve'])

// The bar is drawn in the inverse of the page: its buttons are a lighter shade of it, and turn to the page's colours under
// the pointer. The transparent edges are what forced colours draw.
const pill = 'bg-card/16 text-card hover:bg-card hover:text-foreground h-9 border border-transparent px-3.75 text-[0.9375rem] max-sm:h-8 max-sm:px-3 max-sm:text-sm'

const bar = useTemplateRef<HTMLElement>('bar')
const offer = useTemplateRef<HTMLElement>('offer')
const root = document.documentElement

watch(shown, (now) => {
  root.classList.toggle('has-bulk', now)
}, { immediate: true })
// Before the DOM changes, so that the button that holds the focus is still there to be asked.
watch(offersAll, async (now) => {
  if (!now && offer.value?.contains(document.activeElement)) {
    await nextTick()
    bar.value?.querySelector<HTMLElement>('button:not([disabled])')?.focus()
  }
}, { flush: 'pre' })
useResizeObserver(bar, ([entry]) => {
  root.style.setProperty('--qp-bulk', `calc(${Math.ceil(entry!.target.getBoundingClientRect().height)}px + 1.5rem)`)
})
onBeforeUnmount(() => {
  root.classList.remove('has-bulk')
  root.style.removeProperty('--qp-bulk')
})
</script>

<template>
  <div v-if="shown" ref="bar" data-slot="bulk-bar" role="region" :aria-label="bulk.label" class="bg-foreground text-card sticky bottom-3.5 z-15 mt-4.5 flex flex-wrap items-center gap-2.5 rounded-[99px] border border-transparent py-3 pr-3.5 pl-6 shadow-[0_8px_28px_#0003] max-[58.75rem]:rounded-3xl max-[58.75rem]:px-3.5 max-sm:bottom-2 max-sm:gap-2 max-sm:py-2.5 cramped:static">
    <span data-slot="bulk-count" class="mr-auto font-semibold tabular-nums max-[58.75rem]:w-full max-[58.75rem]:px-2">{{ bulk.selected(count, deciding) }}</span>
    <Button v-for="action in actions" :key="action" type="button" variant="ghost" size="sm" :class="pill" :busy="busy" @click="emit('act', action)">
      {{ bulk.actions[action] }}
    </Button>
    <Button type="button" variant="ghost" size="sm" :class="pill" @click="emit('clear')">
      {{ bulk.clear }}
    </Button>
    <div v-if="offersAll" ref="offer" class="basis-full">
      <Button type="button" variant="link" size="sm" class="text-card h-6 px-2 underline" :busy="busy || reading" @click="emit('selectAll')">
        {{ bulk.selectAllMatching(matching) }}
      </Button>
    </div>
  </div>
</template>
