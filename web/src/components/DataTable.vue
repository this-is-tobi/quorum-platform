<script setup lang="ts" generic="Row">
import { ArrowUpDown } from '@lucide/vue'
import { useMediaQuery } from '@vueuse/core'
import { computed, nextTick, onMounted, onUpdated, useTemplateRef, watch } from 'vue'
import { Checkbox } from '~/components/ui/checkbox'
import { TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table'
import { cn } from '~/lib/cn'
import { stackedQuery } from '~/lib/stacked'
import { sortBy, columns as words } from '~/lib/words/queue'

/**
 * The queue's data grid (the design's section 7, the APG's data grid): the server sorts, filters and pages, so the table
 * only draws the rows it was given, and says what the person asks of them. The grid has one tab stop (roving `tabindex` over
 * the controls of its cells); the arrows move a row, keeping the column, or a control of the row; Home and End go to the first
 * and last control of the row, Ctrl+Home and Ctrl+End to the first and last row loaded, Page Up and Page Down 10 rows, and
 * a move past the last row loaded asks for the next page and goes on when it comes. Space is the checkbox's own and
 * Shift+Space selects the row from any of its controls; Enter is the claim's link's and the menu button's own. A key
 * while a menu or a dialog is open is theirs. Under 640 pixels each row is a card (`styles/stack.css`: the mockup's grid of
 * areas, which the cells' `data-column` name), and the head, which
 * is only clipped there (its words stay for assistive technology), has no control in the grid's roving set: the first
 * Tab lands on the first row, and the Up arrow stays on it.
 */
interface Column {
  key: string
  label: string
  /** The head is a button that asks for this sort. */
  sortable?: boolean
  /** The head is read by assistive technology alone, as the column of a row's menu. */
  srOnly?: boolean
  /** The cell of this column heads its row. */
  rowHeader?: boolean
  class?: string
}

const props = defineProps<{
  columns: Column[]
  rows: Row[]
  rowKey: (row: Row) => string
  /** How many rows the filter shows over every page: the grid's `aria-rowcount` is this and the header. */
  total: number
  selectable: boolean
  selected: Set<string>
  /** The grid's name. */
  label: string
  /** The name of a row's checkbox. */
  selectLabel: (row: Row) => string
  sort?: { column: string, direction: 'ascending' | 'descending' }
}>()

const emit = defineEmits<{ select: [keys: Set<string>], loadMore: [], sort: [column: string] }>()

defineSlots<{
  /** What a column shows of a row. */
  cell: (props: { row: Row, column: Column, index: number }) => unknown
}>()

const grid = useTemplateRef<HTMLTableElement>('grid')

// The controls of a cell: what the arrows move between, and what holds the one tab stop. While the table is stacked its head
// is clipped to a pixel, so its controls are none of them.
const stacked = useMediaQuery(stackedQuery)
const controlSelector = 'a[href], button:not([disabled]), input:not([disabled])'
const everyControl = (scope: Element): HTMLElement[] => [...scope.querySelectorAll<HTMLElement>(controlSelector)]
const controlsOf = (scope: Element): HTMLElement[] => everyControl(scope).filter(control => !stacked.value || control.closest('thead') === null)
const rowEls = (): HTMLTableRowElement[] => [...(grid.value?.querySelectorAll('tr') ?? [])]
const keyOf = (row: Element) => (row as HTMLElement).dataset.key ?? 'header'

/** Where a control is: its row (the header's key is `header`), its place among the rows, its cell and its place in the cell. */
interface Place { key: string, index: number, cell: number, item: number }

function locate(control: HTMLElement): Place | undefined {
  const row = control.closest('tr')
  const cell = control.closest('td, th')
  if (row === null || cell === null) {
    return undefined
  }
  return { key: keyOf(row), index: rowEls().indexOf(row), cell: [...row.children].indexOf(cell), item: controlsOf(cell).indexOf(control) }
}

// The control of the nearest cell that has one, from the cell asked for.
function controlNear(row: Element | undefined, cell: number, item = 0): HTMLElement | undefined {
  if (row === undefined) {
    return undefined
  }
  const cells = [...row.children]
  const order = cells.map((_, index) => index).toSorted((a, b) => Math.abs(a - cell) - Math.abs(b - cell) || a - b)
  for (const index of order) {
    const controls = controlsOf(cells[index]!)
    if (controls.length > 0) {
      return controls[Math.min(item, controls.length - 1)]
    }
  }
  return undefined
}

let place: Place | undefined

// The remembered place, as the rows are now: the same finding, else the row that is now where it was.
function remembered(): HTMLElement | undefined {
  if (place === undefined) {
    return undefined
  }
  const rows = rowEls()
  const row = rows.find(candidate => keyOf(candidate) === place!.key) ?? rows[Math.min(place.index, rows.length - 1)]
  return controlNear(row, place.cell, place.item)
}

// One control of the grid is its tab stop: the one the focus was last on, else the first.
function sync() {
  if (grid.value === null) {
    return
  }
  const stop = remembered() ?? controlsOf(grid.value)[0]
  for (const control of everyControl(grid.value)) {
    control.setAttribute('tabindex', control === stop ? '0' : '-1')
  }
}

function onFocusin(event: FocusEvent) {
  if (event.target instanceof HTMLElement && event.target.matches(controlSelector)) {
    place = locate(event.target)
    sync()
  }
}

onMounted(sync)
onUpdated(sync)
// The screen changed width: the head's controls come into the roving set, or leave it.
watch(stacked, sync, { flush: 'post' })

// The keys that went past the last row loaded: where they were going, for when the next page has come.
let pending: { from: number, delta: number, cell: number } | undefined

function focusRowAt(index: number, cell: number, item = 0) {
  const rows = rowEls()
  const step = index < 0 ? 1 : -1
  // A row with no control to hold the focus gives way to its neighbour toward the middle.
  for (let at = Math.max(0, Math.min(index, rows.length - 1)); at >= 0 && at < rows.length; at += step) {
    const control = controlNear(rows[at], cell, item)
    if (control !== undefined) {
      control.focus()
      return
    }
  }
}

function moveRows(here: Place, delta: number) {
  const last = rowEls().length - 1
  const target = here.index + delta
  if (target > last && props.rows.length < props.total) {
    pending = { from: here.index, delta, cell: here.cell }
    emit('loadMore')
  }
  // A page up stops at the first finding; the header, whose buttons sort, is reached with the Up arrow.
  const floor = Math.abs(delta) > 1 && here.index > 0 ? 1 : 0
  focusRowAt(Math.max(floor, Math.min(target, last)), here.cell, here.item)
}

watch(() => props.rows.length, async (now, before) => {
  const waiting = pending
  pending = undefined
  if (waiting !== undefined && now > before) {
    await nextTick()
    focusRowAt(Math.min(waiting.from + waiting.delta, rowEls().length - 1), waiting.cell)
  }
})

const overlayOpen = () => document.querySelector('[role="menu"], [role="dialog"], [role="alertdialog"]') !== null

// The grid's keys are taken before the controls', since a menu button opens its menu on the Down arrow too.
function onKeydown(event: KeyboardEvent) {
  const target = event.target
  if (event.defaultPrevented || event.altKey || event.metaKey || !(target instanceof HTMLElement) || !target.matches(controlSelector)
    || overlayOpen() || target.getAttribute('aria-expanded') === 'true') {
    return
  }
  const here = locate(target)
  if (here === undefined) {
    return
  }
  const row = rowEls()[here.index]!
  const plain = !event.ctrlKey && !event.shiftKey
  pending = undefined
  switch (event.key) {
    case 'ArrowDown':
    case 'ArrowUp':
    case 'PageDown':
    case 'PageUp': {
      if (!plain) {
        return
      }
      const step = event.key.startsWith('Page') ? 10 : 1
      moveRows(here, event.key.endsWith('Down') ? step : -step)
      break
    }
    case 'ArrowRight':
    case 'ArrowLeft': {
      if (!plain) {
        return
      }
      const controls = controlsOf(row)
      controls[Math.max(0, Math.min(controls.indexOf(target) + (event.key === 'ArrowRight' ? 1 : -1), controls.length - 1))]?.focus()
      break
    }
    case 'Home':
    case 'End': {
      if (event.shiftKey) {
        return
      }
      if (event.ctrlKey) {
        focusRowAt(event.key === 'Home' ? 1 : rowEls().length - 1, here.cell, here.item)
      } else {
        const controls = controlsOf(row)
        ;(event.key === 'Home' ? controls[0] : controls.at(-1))?.focus()
      }
      break
    }
    case ' ': {
      // On the checkbox, Space is the checkbox's own, and Shift with it is no different.
      if (!event.shiftKey || event.ctrlKey || !props.selectable || here.key === 'header' || target.getAttribute('role') === 'checkbox') {
        return
      }
      toggle(here.key)
      break
    }
    default:
      return
  }
  event.preventDefault()
  event.stopPropagation()
}

const keys = computed(() => props.rows.map(props.rowKey))
let lastToggled: string | undefined

// A click on a row's checkbox toggles it; with Shift it toggles every row from the last one toggled, as a list of mail does.
function toggle(key: string, shift = false) {
  const next = new Set(props.selected)
  const wanted = !props.selected.has(key)
  const from = lastToggled === undefined ? -1 : keys.value.indexOf(lastToggled)
  const to = keys.value.indexOf(key)
  const range = shift && from >= 0 && to >= 0 ? keys.value.slice(Math.min(from, to), Math.max(from, to) + 1) : [key]
  for (const member of range) {
    if (wanted) {
      next.add(member)
    } else {
      next.delete(member)
    }
  }
  lastToggled = key
  emit('select', next)
}

const allSelected = computed(() => keys.value.length > 0 && keys.value.every(key => props.selected.has(key)))
const someSelected = computed(() => keys.value.some(key => props.selected.has(key)))

function toggleAll() {
  const next = new Set(props.selected)
  for (const key of keys.value) {
    if (allSelected.value) {
      next.delete(key)
    } else {
      next.add(key)
    }
  }
  emit('select', next)
}

const ariaSort = (column: Column) => props.sort?.column === column.key ? props.sort.direction : undefined
const heading = 'text-muted-foreground text-xs/4 font-medium tracking-[0.04em] uppercase'

defineExpose({
  /** Puts the focus on a row, counted from the first, in the column the focus was in. */
  focusRow: (index: number) => focusRowAt(index + 1, place?.cell ?? 0),
  /** Puts the focus on the grid's tab stop. */
  focusStop: () => {
    sync()
    grid.value?.querySelector<HTMLElement>('[tabindex="0"]')?.focus()
  },
})
</script>

<template>
  <div data-slot="table-container" class="relative w-full overflow-auto">
    <table
      ref="grid"
      data-slot="table"
      role="grid"
      :aria-multiselectable="selectable || undefined"
      class="qp-stack qp-grid w-full text-sm"
      :aria-label="label"
      :aria-rowcount="total + 1"
      @keydown.capture="onKeydown"
      @focusin="onFocusin"
    >
      <TableHeader>
        <TableRow aria-rowindex="1" class="h-10 hover:bg-transparent">
          <TableHead v-if="selectable" scope="col" class="w-11 pr-0 pl-5">
            <Checkbox class="size-6 rounded-md" :model-value="allSelected ? true : someSelected ? 'indeterminate' : false" :aria-label="words.select" @click="toggleAll" />
          </TableHead>
          <TableHead v-for="column in columns" :key="column.key" scope="col" :aria-sort="ariaSort(column)" :class="cn(heading, column.class)">
            <button
              v-if="column.sortable"
              type="button"
              :aria-label="sortBy(column.label)"
              class="hover:text-foreground inline-flex min-h-6 items-center gap-1 rounded-sm uppercase"
              @click="emit('sort', column.key)"
            >
              {{ column.label }}
              <ArrowUpDown class="size-3.5" aria-hidden="true" />
            </button>
            <span v-else :class="column.srOnly && 'sr-only'">{{ column.label }}</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow
          v-for="(row, index) in rows"
          :key="rowKey(row)"
          :data-key="rowKey(row)"
          :aria-rowindex="index + 2"
          :aria-selected="selectable ? selected.has(rowKey(row)) : undefined"
          class="h-(--qp-row) aria-selected:bg-selected aria-selected:hover:bg-selected"
        >
          <TableCell v-if="selectable" data-column="select" class="w-11 pr-0 pl-5">
            <Checkbox class="size-6 rounded-md" :model-value="selected.has(rowKey(row))" :aria-label="selectLabel(row)" @click="toggle(rowKey(row), $event.shiftKey)" />
          </TableCell>
          <template v-for="column in columns" :key="column.key">
            <TableHead v-if="column.rowHeader" scope="row" :data-column="column.key" :class="cn('h-auto font-normal', column.class)">
              <slot name="cell" :row="row" :column="column" :index="index" />
            </TableHead>
            <TableCell v-else :data-column="column.key" :data-label="column.srOnly ? undefined : column.label" :class="column.class">
              <slot name="cell" :row="row" :column="column" :index="index" />
            </TableCell>
          </template>
        </TableRow>
      </TableBody>
    </table>
  </div>
</template>
