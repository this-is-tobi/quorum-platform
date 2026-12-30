<script setup lang="ts">
import type { TableColumn, TableRow } from './types'
import { useResizeObserver } from '@vueuse/core'
import { computed, onMounted, onUpdated, ref, useTemplateRef } from 'vue'
import { RouterLink } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { cn } from '~/lib/cn'
import { shownText } from '~/lib/shown-text'

/**
 * The table of a chart (Decision 14), the keyboard path to what the plot draws: a real table, its caption
 * for a reader only, a column header on each column, numbers to the right in tabular figures, and a link
 * on each cell that has a target. A link takes 24 by 24 pixels at least, since each of the plot's marks, which are as
 * narrow as the data they draw, stands for one of these links. A table wider than its place scrolls inside it, and
 * only then is that place a region that takes the focus, so that the keyboard can scroll it.
 */
const props = defineProps<{ caption: string, columns: TableColumn[], rows: TableRow[] }>()

const numeric = (column: TableColumn) => cn(column.numeric && 'text-right tabular-nums')
// Heads wrap, so that a table of many counts fits its card; the first cell names the row.
const head = (column: TableColumn) => cn('align-bottom leading-[1.35] whitespace-normal', numeric(column))
const body = (column: TableColumn, at: number) => cn('text-sm', at === 0 && 'font-semibold', numeric(column))
const linked = (column: TableColumn) => cn('inline-flex min-h-6 min-w-6 items-center', column.numeric && 'justify-end')
const lines = computed(() => props.rows.map(row => ({
  key: row.key,
  cells: props.columns.map(column => ({ column, cell: row.cells[column.key] })),
})))

const table = useTemplateRef<InstanceType<typeof Table>>('table')
const place = computed(() => table.value?.$el as HTMLElement | undefined)
const tooWide = ref(false)
function measure() {
  tooWide.value = place.value !== undefined && place.value.scrollWidth > place.value.clientWidth
}
// The place narrows with the window, and the table widens with its rows.
useResizeObserver(place, measure)
onMounted(measure)
onUpdated(measure)
</script>

<template>
  <Table
    ref="table"
    :role="tooWide ? 'region' : undefined"
    :tabindex="tooWide ? 0 : undefined"
    :aria-label="tooWide ? shownText(caption) : undefined"
  >
    <TableCaption class="sr-only">
      <ShownText :text="caption" />
    </TableCaption>
    <TableHeader>
      <Row>
        <TableHead v-for="column in columns" :key="column.key" scope="col" :class="head(column)">
          <ShownText :text="column.label" />
        </TableHead>
      </Row>
    </TableHeader>
    <TableBody>
      <Row v-for="line in lines" :key="line.key">
        <TableCell v-for="(item, at) in line.cells" :key="item.column.key" :class="body(item.column, at)">
          <template v-if="item.cell">
            <RouterLink v-if="item.cell.to" :to="item.cell.to" :class="linked(item.column)">
              <ShownText :text="item.cell.text" />
            </RouterLink>
            <ShownText v-else :text="item.cell.text" />
          </template>
        </TableCell>
      </Row>
    </TableBody>
  </Table>
</template>
