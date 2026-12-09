<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { ChevronRight } from '@lucide/vue'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Skeleton } from '~/components/ui/skeleton'
import { useSlowAfter } from '~/composables/useSlowAfter'
import { cn } from '~/lib/cn'
import { shownText } from '~/lib/shown-text'
import { tileName } from '~/lib/words/dashboard'

/**
 * A tile of a dashboard (Decision 14's neighbour, the design's 5.3): a label, a figure in large tabular
 * numbers and the line under it. With somewhere to lead it is one link as a whole, named by all three, so that a
 * screen reader reads one stop and a pointer has the whole tile to land on. A tile that is loading draws a
 * skeleton of the figure's size once the load has taken 300 ms. A failed read is the page's to say, once, in the tiles' place.
 * A tile takes four rows of its row of tiles and shares them with its neighbours (a subgrid), so that when one
 * label wraps to a second line every figure of the row still sits on the same baseline, in any width.
 */
const props = defineProps<{
  label: string
  value: string
  line?: string
  /** The words of what the tile's link does, drawn under the line while the tile is a link. */
  action?: string
  to?: RouteLocationRaw
  state: 'loading' | 'ready'
}>()

const linked = computed(() => props.to !== undefined && props.state === 'ready')
const attributes = computed(() => linked.value ? { to: props.to, 'aria-label': shownText(tileName(props.label, props.value, props.line, props.action)) } : {})

const slow = useSlowAfter(() => props.state === 'loading')
</script>

<template>
  <component
    :is="linked ? RouterLink : 'div'"
    v-bind="attributes"
    :class="cn('row-span-4 grid min-w-0 grid-cols-[minmax(0,1fr)] grid-rows-subgrid gap-y-0 rounded-xl border bg-card p-5 text-card-foreground shadow-xs', linked && 'transition-colors hover:border-foreground/25 hover:no-underline')"
  >
    <span class="flex items-center justify-between gap-2 text-xs/4 font-medium tracking-wide text-muted-foreground uppercase">
      <ShownText :text="label" />
      <ChevronRight v-if="linked" class="size-3.5" aria-hidden="true" />
    </span>
    <template v-if="state === 'ready'">
      <!-- The words between the parts: a tile's visible text is read as one run, and its name is built from the same words. -->
      {{ ' ' }}
      <span class="mt-2 text-2xl leading-8 font-semibold tracking-tight text-foreground tabular-nums"><ShownText :text="value" /></span>
      {{ ' ' }}
      <span v-if="line !== undefined" class="mt-0.5 text-sm text-muted-foreground">
        <slot name="line"><ShownText :text="line" /></slot>
      </span>
      <template v-if="linked && action !== undefined">
        {{ ' ' }}
        <span class="mt-0.5 text-sm font-medium text-link">
          <ShownText :text="action" />
        </span>
      </template>
    </template>
    <Skeleton v-else-if="slow" class="mt-2 h-8 w-16" />
  </component>
</template>
