<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import type { LegendEntry } from './types'
import { ChartColumn, CircleAlert, Table } from '@lucide/vue'
import { onBeforeUnmount, ref, useId, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from '~/components/ui/empty'
import { ToggleGroup, ToggleGroupItem } from '~/components/ui/toggle-group'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip'
import { slowAfter } from '~/composables/useLoad'
import { shownText } from '~/lib/shown-text'
import { chartViews, loadingChart, reloadChart, viewLabel } from '~/lib/words/charts'
import { asOf as readAsOf } from '~/lib/words/values'
import ChartLegend from './ChartLegend.vue'

/**
 * The card around a chart (Decision 14): its title, with when its figures were read on hover and focus, the view
 * switch between the chart and its table, the legend, the plot as a figure a reader is told about in a sentence,
 * the caption under it, and the states a chart passes through: loading (after 300 ms, never a flash), failed,
 * empty. The chart and the table are the parent's slots.
 */
const props = defineProps<{
  title: string
  description: string
  caption: string
  asOf: string
  legend?: LegendEntry[]
  state: 'loading' | 'error' | 'empty' | 'ready'
  error?: string
  empty?: { title: string, description: string, action?: { label: string, to: RouteLocationRaw } }
  plotHeight: number
}>()
const emit = defineEmits<{ reload: [] }>()

const id = useId()
const titleId = `${id}-title`
const descriptionId = `${id}-description`

const view = ref<'chart' | 'table'>('chart')
function choose(next: unknown) {
  // Pressing the pressed toggle again would leave no view: the view stays.
  if (next === 'chart' || next === 'table') {
    view.value = next
  }
}

const slow = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
watch(() => props.state, (state) => {
  clearTimeout(timer)
  slow.value = false
  if (state === 'loading') {
    timer = setTimeout(() => {
      slow.value = true
    }, slowAfter)
  }
}, { immediate: true })
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <TooltipProvider :delay-duration="300">
    <section :aria-labelledby="titleId" class="rounded-xl border bg-card p-5 text-card-foreground">
      <header class="mb-4 flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <Tooltip>
          <TooltipTrigger as-child>
            <h2 :id="titleId" tabindex="0" class="rounded-sm text-base/6 font-semibold">
              {{ shownText(title) }}
            </h2>
          </TooltipTrigger>
          <TooltipContent>{{ readAsOf(asOf) }}</TooltipContent>
        </Tooltip>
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
          <div role="figure" :aria-labelledby="titleId" :aria-describedby="descriptionId" class="qp-chart">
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
        <template v-if="slow">
          <p role="status" class="mb-2 text-sm text-muted-foreground">
            {{ loadingChart(shownText(title)) }}
          </p>
          <svg class="qp-skeleton block w-full" width="100%" :height="plotHeight" aria-hidden="true">
            <rect width="100%" height="100%" rx="6" class="animate-pulse fill-primary/10 motion-reduce:animate-none" />
          </svg>
        </template>
      </template>

      <!-- The kit's 90 % of the colour on a card falls under 4.5:1 in the dark theme: the words take the whole colour. -->
      <Alert v-else-if="state === 'error'" variant="destructive" class="*:data-[slot=alert-description]:text-destructive">
        <CircleAlert />
        <AlertDescription>
          <p>{{ shownText(error ?? '') }}</p>
          <Button variant="outline" size="sm" class="mt-2" @click="emit('reload')">
            {{ reloadChart }}
          </Button>
        </AlertDescription>
      </Alert>

      <Empty v-else-if="empty">
        <EmptyHeader>
          <EmptyTitle>{{ shownText(empty.title) }}</EmptyTitle>
          <EmptyDescription>{{ shownText(empty.description) }}</EmptyDescription>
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
  </TooltipProvider>
</template>
