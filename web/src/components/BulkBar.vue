<script setup lang="ts">
import type { TriageAction } from '~/lib/decision'
import { useResizeObserver } from '@vueuse/core'
import { computed, nextTick, onBeforeUnmount, useTemplateRef, watch } from 'vue'
import { Button } from '~/components/ui/button'
import { maxBatch } from '~/lib/decision'
import { triageLooks } from '~/lib/triage'
import { bulk } from '~/lib/words/queue'

/**
 * The bar of bulk triage (the design's 5.4), sticky at the viewport's foot once a row is selected: how many are
 * selected, the actions of the row menu as buttons, and `Clear selection`. When every row shown is selected and more match,
 * up to the 100 a batch may hold, one more button selects them all. While it shows, the document keeps the bar's own height
 * (it wraps, so it is measured into `--qp-bulk`) and its 16 pixels of room as scroll padding at its foot (`has-bulk`,
 * WCAG 2.4.11), so that a focused control is never under it. When that button leaves under the focus, because every
 * finding is loaded now, the focus goes to the first action. Across projects, a person may decide some of what is selected and
 * not the rest: the bar says how many, its actions are about those alone, and it has none when there are none. It decides
 * nothing: the page that holds it does.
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
}>()
const emit = defineEmits<{ act: [action: TriageAction], clear: [], selectAll: [] }>()

const shown = computed(() => props.count > 0)
const offersAll = computed(() => props.everyShownSelected && props.matching > props.loaded && props.matching <= maxBatch)
const actions = computed<TriageAction[]>(() => props.deciding === 0 ? [] : ['true', 'false', 'not-exploitable', 'undecided', props.allResolved ? 'reopen' : 'resolve'])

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
  root.style.setProperty('--qp-bulk', `${Math.ceil(entry!.target.getBoundingClientRect().height) + 24}px`)
})
onBeforeUnmount(() => {
  root.classList.remove('has-bulk')
  root.style.removeProperty('--qp-bulk')
})
</script>

<template>
  <div v-if="shown" ref="bar" data-slot="bulk-bar" role="region" :aria-label="bulk.label" class="bg-popover sticky bottom-4 z-15 mt-3 flex flex-wrap items-center gap-2 rounded-xl border py-2 pr-2 pl-4 shadow-lg max-sm:bottom-2 max-sm:pl-3">
    <span data-slot="bulk-count" class="mr-1 font-semibold tabular-nums">{{ bulk.selected(count, deciding) }}</span>
    <span v-if="actions.length > 0" class="bg-border h-5 w-px" aria-hidden="true" />
    <Button v-for="action in actions" :key="action" type="button" variant="outline" size="sm" :busy="busy" @click="emit('act', action)">
      <component :is="triageLooks[action].icon" :class="triageLooks[action].tone" aria-hidden="true" />
      {{ triageLooks[action].label }}
    </Button>
    <Button type="button" variant="ghost" size="sm" @click="emit('clear')">
      {{ bulk.clear }}
    </Button>
    <div v-if="offersAll" ref="offer" class="basis-full pt-1">
      <Button type="button" variant="link" size="sm" class="h-6 px-1" :busy="busy" @click="emit('selectAll')">
        {{ bulk.selectAllMatching(matching) }}
      </Button>
    </div>
  </div>
</template>
