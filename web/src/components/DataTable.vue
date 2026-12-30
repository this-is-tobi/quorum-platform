<script setup lang="ts" generic="Row">
import { computed, nextTick, onMounted, onUpdated, useTemplateRef, watch } from 'vue'
import PathText from '~/components/PathText.vue'
import ShownText from '~/components/ShownText.vue'
import { Checkbox } from '~/components/ui/checkbox'
import { columns as words } from '~/lib/words/queue'

/**
 * The queue's data grid (the design's section 7, the APG's data grid): the server sorts, filters and pages, so the table
 * only draws the rows it was given, and says what the person asks of them. The grid has one tab stop (roving `tabindex` over
 * the controls of its cells); the arrows move a row, keeping the column, or a control of the row; Home and End go to the first
 * and last control of the row, Ctrl+Home and Ctrl+End to the first and last row loaded, Page Up and Page Down 10 rows, and
 * a move past the last row loaded asks for the next page and goes on when it comes. Space is the checkbox's own and
 * Shift+Space selects the row from any of its controls; Enter is the claim's link's and the menu button's own. A key
 * while a menu or a dialog is open is theirs.
 *
 * With `groupOf`, each run of rows of one group is a row group of its own, headed by a row that says what they share. A
 * heading is a row of the grid, counted by `aria-rowcount` and `aria-rowindex`, but no finding: no key stops on it. The
 * rows are laid out as CSS grids (`styles/stack.css`), which can drop a table's own roles, so each part names its own.
 */
interface Column {
  key: string
  /** The column's heading, which assistive technology alone reads. */
  label: string
  /** The cell of this column heads its row. */
  rowHeader?: boolean
  class?: string
}

interface Group {
  key: string
  label: string
  /** What leads the heading's words, when the label alone does not say which group it is. */
  lead?: string
}

const props = defineProps<{
  columns: Column[]
  rows: Row[]
  rowKey: (row: Row) => string
  /** The group a row is drawn under: a change of key from one row to the next starts another. */
  groupOf?: (row: Row) => Group
  /** How many rows the filter shows over every page. */
  total: number
  selectable: boolean
  selected: Set<string>
  /** The grid's name. */
  label: string
  /** The name of a row's checkbox. */
  selectLabel: (row: Row) => string
}>()

const emit = defineEmits<{ select: [keys: Set<string>], loadMore: [] }>()

defineSlots<{
  /** What a column shows of a row. */
  cell: (props: { row: Row, column: Column, index: number }) => unknown
}>()

/** A row group as it is drawn: each row with its place among the rows given (`index`) and among the grid's (`at`). */
interface Body {
  key: string
  group?: string
  head?: Group & { at: number }
  rows: { row: Row, index: number, at: number }[]
}

const bodies = computed(() => {
  const drawn: Body[] = []
  // How often each group has been headed: a group may come back, and its body keeps its key when a row before it goes.
  const times = new Map<string, number>()
  let at = 1 // the head is the first row
  for (const [index, row] of props.rows.entries()) {
    const group = props.groupOf?.(row)
    let body = drawn.at(-1)
    if (body === undefined || body.group !== group?.key) {
      const time = times.get(group?.key ?? '') ?? 0
      times.set(group?.key ?? '', time + 1)
      body = { key: JSON.stringify([group?.key, time]), group: group?.key, head: group && { ...group, at: ++at }, rows: [] }
      drawn.push(body)
    }
    body.rows.push({ row, index, at: ++at })
  }
  return drawn
})

// Every row of the grid: the head, the headings and the findings. While a page of a grouped grid is still to come, how
// many headings it will have is not known, which WAI-ARIA says as -1.
const rowCount = computed(() => {
  if (props.groupOf === undefined) {
    return props.total + 1
  }
  return props.rows.length < props.total ? -1 : 1 + bodies.value.length + props.rows.length
})

const grid = useTemplateRef<HTMLTableElement>('grid')

// The controls of a cell: what the arrows move between, and what holds the one tab stop.
const controlSelector = 'a[href], button:not([disabled]), input:not([disabled])'
const controlsOf = (scope: Element): HTMLElement[] => [...scope.querySelectorAll<HTMLElement>(controlSelector)]
const rowEls = (): HTMLTableRowElement[] => [...(grid.value?.querySelectorAll<HTMLTableRowElement>('tr:not([data-group])') ?? [])]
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
  for (const control of controlsOf(grid.value)) {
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
  // A page up stops at the first finding; the header, whose checkbox selects every row, is reached with the Up arrow.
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
  <table
    ref="grid"
    role="grid"
    :aria-multiselectable="selectable || undefined"
    class="qp-grid"
    :aria-label="label"
    :aria-rowcount="rowCount"
    @keydown.capture="onKeydown"
    @focusin="onFocusin"
  >
    <thead role="rowgroup">
      <tr role="row" aria-rowindex="1" :class="!selectable && 'sr-only'">
        <th v-if="selectable" scope="col" role="columnheader" data-column="select">
          <label class="inline-flex min-h-6 items-center gap-4">
            <Checkbox class="size-6" :model-value="allSelected ? true : someSelected ? 'indeterminate' : false" :aria-label="words.select" @click="toggleAll" />
            <span aria-hidden="true">{{ words.select }}</span>
          </label>
        </th>
        <th v-for="column in columns" :key="column.key" scope="col" role="columnheader" class="sr-only">
          {{ column.label }}
        </th>
      </tr>
    </thead>
    <tbody v-for="body in bodies" :key="body.key" role="rowgroup">
      <tr v-if="body.head" role="row" data-group :aria-rowindex="body.head.at">
        <th scope="rowgroup" role="rowheader" :colspan="columns.length + (selectable ? 1 : 0)">
          <template v-if="body.head.lead !== undefined">
            <b><ShownText :text="body.head.lead" /></b>{{ ' ' }}
          </template>
          <!-- A group is often a file's: a path breaks after its slashes, so that no name in it is cut in two. -->
          <PathText :text="body.head.label" />
        </th>
      </tr>
      <tr
        v-for="{ row, index, at } in body.rows"
        :key="rowKey(row)"
        role="row"
        :data-key="rowKey(row)"
        :aria-rowindex="at"
        :aria-selected="selectable ? selected.has(rowKey(row)) : undefined"
      >
        <td v-if="selectable" role="gridcell" data-column="select">
          <Checkbox class="size-6" :model-value="selected.has(rowKey(row))" :aria-label="selectLabel(row)" @click="toggle(rowKey(row), $event.shiftKey)" />
        </td>
        <template v-for="column in columns" :key="column.key">
          <th v-if="column.rowHeader" scope="row" role="rowheader" :data-column="column.key" :class="column.class">
            <slot name="cell" :row="row" :column="column" :index="index" />
          </th>
          <td v-else role="gridcell" :data-column="column.key" :class="column.class">
            <slot name="cell" :row="row" :column="column" :index="index" />
          </td>
        </template>
      </tr>
    </tbody>
  </table>
</template>
