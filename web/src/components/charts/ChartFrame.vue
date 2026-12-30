<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import type { LegendEntry } from './types'
import { ChartColumn } from '@lucide/vue'
import { computed, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { ToggleGroup, ToggleGroupItem } from '~/components/ui/toggle-group'
import { loadWords } from '~/composables/useLoad'
import { useSlowAfter } from '~/composables/useSlowAfter'
import { shownText } from '~/lib/shown-text'
import { chartViews, loadingChart, viewLabel } from '~/lib/words/charts'
import { asOf as readAsOf } from '~/lib/words/values'
import ChartLegend from './ChartLegend.vue'

/**
 * The frame around a chart (Decision 14): its title, with when its figures were read as its native title (no tab
 * stop, as `RelativeTime`'s, and none while the figures have no time yet), the view
 * switch between the chart and its table, the legend, the plot as a figure a reader is told about in a sentence,
 * the caption under it, and the states a chart passes through: loading (after 300 ms, never a flash), failed,
 * empty. The chart and the table are the parent's slots. The card and the plot are named by `aria-label`, the
 * title's own words, and not by `aria-labelledby`: Firefox (159) crashes the page when a script (an
 * accessibility checker) reads `ariaLabelledByElements` of an element the app drew while the page was loading.
 *
 * A frame is told where its sheet is, so that what failed, and the card that says it has nothing, draw one edge, never
 * none and never a second: the sheet is the frame's own (`card`, the default), around what it draws under its heading
 * (`plot`), drawn by the part around it (`within`), or nowhere, where the frame stands on the page's ground (`none`).
 * The `lead` slot lies under the heading in every state, so that a control in it stays usable while there is nothing to
 * draw, and the `empty` slot takes the place of the card that says so.
 */
const props = withDefaults(defineProps<{
  title: string
  description: string
  caption: string
  asOf: string
  legend?: LegendEntry[]
  state: 'loading' | 'error' | 'empty' | 'ready'
  error?: string
  empty?: { title: string, description?: string, action?: { label: string, to: RouteLocationRaw } }
  plotHeight: number
  level?: 'h2' | 'h3'
  surface?: 'card' | 'plot' | 'within' | 'none'
  /** What is loading, where the title would not read as it: `the findings by profile`. */
  waiting?: string
}>(), { level: 'h2', surface: 'card' })
const emit = defineEmits<{ reload: [] }>()

const id = useId()
const descriptionId = `${id}-description`
const readAt = computed(() => readAsOf(props.asOf) || undefined)

// A graph under a part's heading is a narrow column with a smaller heading of its own: its switch is the smaller one, as drawn.
const narrowChoice = 'px-2.25 text-[0.8125rem]'
const view = ref<'chart' | 'table'>('chart')
function choose(next: unknown) {
  // Pressing the pressed toggle again would leave no view: the view stays.
  if (next === 'chart' || next === 'table') {
    view.value = next
  }
}

const slow = useSlowAfter(() => props.state === 'loading')
const loading = computed(() => props.waiting === undefined ? loadingChart(shownText(props.title)) : loadWords(props.waiting, { error: undefined, pending: true, slow: true }))
</script>

<template>
  <section :aria-label="shownText(title)" class="text-card-foreground" :class="surface === 'card' && 'qp-sheet p-5'">
    <!-- A part's graphs are narrow columns: there a long title takes two lines and the switch stays beside it. -->
    <header class="flex flex-wrap items-center justify-between gap-x-3 gap-y-2" :class="[$slots.lead ? 'mb-1.5' : 'mb-4', level === 'h3' && 'min-[58.75rem]:flex-nowrap min-[58.75rem]:items-start']">
      <component :is="level" :title="readAt" :class="level === 'h2' ? 'qp-heading' : 'text-base font-[650] [font-stretch:108%]'">
        {{ shownText(title) }}
      </component>
      <div class="ml-auto flex flex-wrap items-center gap-2" :class="level === 'h3' && 'min-[58.75rem]:flex-none'">
        <slot name="actions" />
        <ToggleGroup
          v-if="state === 'ready'"
          type="single"
          variant="outline"
          size="sm"
          :spacing="0.5"
          :model-value="view"
          :aria-label="viewLabel(shownText(title))"
          @update:model-value="choose"
        >
          <ToggleGroupItem value="chart" :class="level === 'h3' && narrowChoice">
            {{ chartViews.chart }}
          </ToggleGroupItem>
          <ToggleGroupItem value="table" :class="level === 'h3' && narrowChoice">
            {{ chartViews.table }}
          </ToggleGroupItem>
        </ToggleGroup>
      </div>
    </header>
    <slot name="lead" />

    <div :class="surface === 'plot' && 'qp-sheet p-5'">
      <template v-if="state === 'ready'">
        <div v-if="view === 'chart'">
          <ChartLegend v-if="legend && legend.length >= 2" :entries="legend" />
          <p :id="descriptionId" class="sr-only">
            {{ shownText(description) }}
          </p>
          <div role="figure" :aria-label="shownText(title)" :aria-describedby="descriptionId" class="qp-chart">
            <slot name="chart" />
          </div>
        </div>
        <div v-else>
          <slot name="table" />
        </div>
      </template>

      <template v-else-if="state === 'loading'">
        <!-- The region is there for the whole loading state and its words come at 300 ms: a screen reader announces a change in a region it already holds, not one that arrives with its text. -->
        <p role="status" data-loading class="mb-2 min-h-5 text-sm text-muted-foreground">
          {{ slow ? loading : '' }}
        </p>
        <svg v-if="slow" class="qp-skeleton block w-full" width="100%" :height="plotHeight" aria-hidden="true">
          <rect width="100%" height="100%" rx="6" class="animate-pulse fill-primary/10 motion-reduce:animate-none" />
        </svg>
      </template>

      <ProblemNotice v-else-if="state === 'error'" :bare="surface !== 'none'" :message="error ?? ''" @reload="emit('reload')" />

      <slot v-else-if="state === 'empty'" name="empty">
        <Empty v-if="empty" :class="surface !== 'none' && 'border-0'">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <ChartColumn />
            </EmptyMedia>
            <EmptyTitle>{{ shownText(empty.title) }}</EmptyTitle>
            <EmptyDescription v-if="empty.description">
              {{ shownText(empty.description) }}
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent v-if="empty.action">
            <Button as-child variant="outline" size="sm">
              <RouterLink :to="empty.action.to">
                {{ shownText(empty.action.label) }}
              </RouterLink>
            </Button>
          </EmptyContent>
        </Empty>
      </slot>
    </div>
    <p v-if="state === 'ready'" class="qp-caption mt-3.5 text-sm text-muted-foreground">
      {{ shownText(caption) }}
    </p>
  </section>
</template>
