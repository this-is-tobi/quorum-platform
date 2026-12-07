<script setup lang="ts">
import type { TableColumn, TableRow } from './types'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { cn } from '~/lib/cn'

/**
 * The table of a chart (Decision 14), the keyboard path to what the plot draws: a real table, its caption
 * for a reader only, a column header on each column, numbers to the right in tabular figures, and a link
 * on each cell that has a target. A link takes 24 by 24 pixels at least, since each of the plot's marks, which are as
 * narrow as the data they draw, stands for one of these links.
 */
const props = defineProps<{ caption: string, columns: TableColumn[], rows: TableRow[] }>()

const numeric = (column: TableColumn) => cn(column.numeric && 'text-right tabular-nums')
const linked = (column: TableColumn) => cn('inline-flex min-h-6 min-w-6 items-center', column.numeric && 'justify-end')
const lines = computed(() => props.rows.map(row => ({
  key: row.key,
  cells: props.columns.map(column => ({ column, cell: row.cells[column.key] })),
})))
</script>

<template>
  <Table>
    <TableCaption class="sr-only">
      <ShownText :text="caption" />
    </TableCaption>
    <TableHeader>
      <Row>
        <TableHead v-for="column in columns" :key="column.key" scope="col" :class="numeric(column)">
          <ShownText :text="column.label" />
        </TableHead>
      </Row>
    </TableHeader>
    <TableBody>
      <Row v-for="line in lines" :key="line.key">
        <TableCell v-for="item in line.cells" :key="item.column.key" :class="numeric(item.column)">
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
