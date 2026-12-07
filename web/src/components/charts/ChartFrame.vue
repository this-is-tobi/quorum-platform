<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import type { LegendEntry } from './types'
import { ChartColumn, Table } from '@lucide/vue'
import { computed, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { ToggleGroup, ToggleGroupItem } from '~/components/ui/toggle-group'
import { useSlowAfter } from '~/composables/useSlowAfter'
import { shownText } from '~/lib/shown-text'
import { chartViews, loadingChart, viewLabel } from '~/lib/words/charts'
import { asOf as readAsOf } from '~/lib/words/values'
import ChartLegend from './ChartLegend.vue'

/**
 * The card around a chart (Decision 14): its title, with when its figures were read as its native title (no tab
 * stop, as `RelativeTime`'s, and none while the figures have no time yet), the view
 * switch between the chart and its table, the legend, the plot as a figure a reader is told about in a sentence,
 * the caption under it, and the states a chart passes through: loading (after 300 ms, never a flash), failed,
 * empty. The chart and the table are the parent's slots. The card and the plot are named by `aria-label`, the
 * title's own words, and not by `aria-labelledby`: Firefox (159) crashes the page when a script (an
 * accessibility checker) reads `ariaLabelledByElements` of an element the app drew while the page was loading.
 */
const props = defineProps<{
  title: string
  description: string
  caption: string
  asOf: string
  legend?: LegendEntry[]
  state: 'loading' | 'error' | 'empty' | 'ready'
  error?: string
  empty?: { title: string, description?: string, action?: { label: string, to: RouteLocationRaw } }
  plotHeight: number
}>()
const emit = defineEmits<{ reload: [] }>()

const id = useId()
const descriptionId = `${id}-description`
const readAt = computed(() => readAsOf(props.asOf) || undefined)

const view = ref<'chart' | 'table'>('chart')
function choose(next: unknown) {
  // Pressing the pressed toggle again would leave no view: the view stays.
  if (next === 'chart' || next === 'table') {
    view.value = next
  }
}

const slow = useSlowAfter(() => props.state === 'loading')
</script>

<template>
  <section :aria-label="shownText(title)" class="rounded-xl border bg-card p-5 text-card-foreground shadow-xs">
    <header class="mb-4 flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
      <h2 :title="readAt" class="text-sm/5 font-semibold">
        {{ shownText(title) }}
      </h2>
      <div class="flex items-center gap-2">
        <slot name="actions" />
        <ToggleGroup
          v-if="state === 'ready'"
          type="single"
          variant="outline"
          size="sm"
          :model-value="view"
          :aria-label="viewLabel(shownText(title))"
          @update:model-value="choose"
        >
          <ToggleGroupItem value="chart">
            <ChartColumn />
            {{ chartViews.chart }}
          </ToggleGroupItem>
          <ToggleGroupItem value="table">
            <Table />
            {{ chartViews.table }}
          </ToggleGroupItem>
        </ToggleGroup>
      </div>
    </header>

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
      <p class="qp-caption mt-3.5 text-xs leading-4 text-muted-foreground">
        {{ shownText(caption) }}
      </p>
    </template>

    <template v-else-if="state === 'loading'">
      <!-- The region is there for the whole loading state and its words come at 300 ms: a screen reader announces a change in a region it already holds, not one that arrives with its text. -->
      <p role="status" class="mb-2 min-h-5 text-sm text-muted-foreground">
        {{ slow ? loadingChart(shownText(title)) : '' }}
      </p>
      <svg v-if="slow" class="qp-skeleton block w-full" width="100%" :height="plotHeight" aria-hidden="true">
        <rect width="100%" height="100%" rx="6" class="animate-pulse fill-primary/10 motion-reduce:animate-none" />
      </svg>
    </template>

    <ProblemNotice v-else-if="state === 'error'" :message="error ?? ''" @reload="emit('reload')" />

    <Empty v-else-if="empty">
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
  </section>
</template>
