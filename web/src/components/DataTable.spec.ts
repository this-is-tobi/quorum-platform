import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { h, nextTick } from 'vue'
import { stackedQuery } from '~/lib/stacked'
import DataTable from './DataTable.vue'

interface Item { id: string, claim: string }

const columns = [
  { key: 'level', label: 'Level', sortable: true },
  { key: 'claim', label: 'Finding', rowHeader: true },
  { key: 'seen', label: 'Seen', sortable: true, class: 'max-xl:hidden' },
  { key: 'menu', label: 'Triage', srOnly: true },
]

const items = (count: number, from = 1): Item[] => Array.from({ length: count }, (_, index) => ({ id: String(from + index), claim: `Claim ${from + index}` }))

let mounted: VueWrapper | undefined

function table(props: Record<string, unknown> = {}, count = 30) {
  mounted = mount(DataTable<Item>, {
    attachTo: document.body,
    props: { columns, rows: items(count), rowKey: (row: Item) => row.id, total: count, selectable: true, selected: new Set<string>(), label: 'Findings', selectLabel: (row: Item) => `Select finding #${row.id}`, ...props },
    slots: {
      cell: ({ row, column }: { row: Item, column: { key: string } }) => {
        switch (column.key) {
          case 'claim': return h('a', { href: `#claim-${row.id}` }, row.claim)
          case 'menu': return h('button', { type: 'button', 'aria-label': `Triage #${row.id}` }, '…')
          default: return `${column.key} ${row.id}`
        }
      },
    },
  })
  return mounted
}

const rowEls = () => [...document.body.querySelectorAll<HTMLElement>('tbody tr')]
const stops = () => [...document.body.querySelectorAll<HTMLElement>('[tabindex="0"]')]
const focused = () => document.activeElement as HTMLElement
const rowOfFocus = () => rowEls().indexOf(focused().closest('tr')!)

function key(name: string, init: KeyboardEventInit = {}, target: HTMLElement = focused()): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true, ...init })
  target.dispatchEvent(event)
  return event
}

/** Puts the focus on a row's claim link, as a click or the grid's one tab stop would. */
function onClaim(row: number) {
  rowEls()[row]!.querySelector<HTMLElement>('a')!.focus()
}

/** The screen's width as `matchMedia` reports it: stacked or not, and a change between them, which the table follows. */
function screen(stacked: boolean) {
  const listeners = new Set<(event: { matches: boolean }) => void>()
  let matches = stacked
  vi.stubGlobal('matchMedia', (query: string) => ({
    get matches() { return query === stackedQuery && matches },
    media: query,
    addEventListener: (_: string, listener: (event: { matches: boolean }) => void) => listeners.add(listener),
    removeEventListener: (_: string, listener: (event: { matches: boolean }) => void) => listeners.delete(listener),
  }))
  return {
    async change(now: boolean) {
      matches = now
      listeners.forEach(listener => listener({ matches }))
      await nextTick()
      await flushPromises()
    },
  }
}

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  vi.unstubAllGlobals()
})

describe('dataTable', () => {
  it('is a grid whose rows count the header, each with its index and whether it is selected', async () => {
    table({ selected: new Set(['2']) }, 3)
    await flushPromises()

    const grid = document.body.querySelector('table')!
    expect(grid.getAttribute('role')).toBe('grid')
    expect(grid.getAttribute('aria-rowcount')).toBe('4')
    expect(grid.getAttribute('aria-label')).toBe('Findings')
    expect(document.body.querySelector('thead tr')!.getAttribute('aria-rowindex')).toBe('1')
    expect(rowEls().map(row => row.getAttribute('aria-rowindex'))).toEqual(['2', '3', '4'])
    expect(rowEls().map(row => row.getAttribute('aria-selected'))).toEqual(['false', 'true', 'false'])
    expect(grid.getAttribute('aria-multiselectable')).toBe('true')
  })

  it('counts every row the filter shows, not the ones read so far', async () => {
    table({ total: 120 }, 50)
    await flushPromises()

    expect(document.body.querySelector('table')!.getAttribute('aria-rowcount')).toBe('121')
  })

  it('draws a checkbox for each row, named by the page, and one that selects every row shown', async () => {
    table({}, 3)
    await flushPromises()

    expect([...document.body.querySelectorAll('[role="checkbox"]')].map(box => box.getAttribute('aria-label'))).toEqual(['Select all shown', 'Select finding #1', 'Select finding #2', 'Select finding #3'])
  })

  it('draws no checkbox and no aria-selected when nothing can be selected', async () => {
    table({ selectable: false }, 3)
    await flushPromises()

    expect(document.body.querySelector('[role="checkbox"]')).toBeNull()
    expect(rowEls()[0]!.hasAttribute('aria-selected')).toBe(false)
    expect(document.body.querySelector('table')!.hasAttribute('aria-multiselectable')).toBe(false)
  })

  it('stacks under 640 pixels: each cell says its column, but the finding, which heads the card, and the menu', async () => {
    table({}, 1)
    await flushPromises()

    expect(document.body.querySelector('table')!.classList.contains('qp-stack')).toBe(true)
    const row = rowEls()[0]!
    expect([...row.querySelectorAll('td')].map(cell => cell.getAttribute('data-label'))).toEqual([null, 'Level', 'Seen', null])
    expect(row.querySelector('th')!.getAttribute('scope')).toBe('row')
    expect(row.querySelector('th')!.hasAttribute('data-label')).toBe(false)
  })

  it('gives each column\'s class to its head and its cells, and a row the density\'s height', async () => {
    table({}, 1)
    await flushPromises()

    expect(document.body.querySelectorAll('.max-xl\\:hidden')).toHaveLength(2)
    expect(rowEls()[0]!.classList.contains('h-(--qp-row)')).toBe(true)
  })

  describe('the one tab stop', () => {
    it('is the first control of the first row until the focus has been in the grid, and one only', async () => {
      table({}, 3)
      await flushPromises()

      expect(stops()).toHaveLength(1)
      expect(stops()[0]!.getAttribute('aria-label')).toBe('Select all shown')
      expect(document.body.querySelectorAll('[tabindex="-1"]').length).toBeGreaterThan(5)
    })

    it('follows the focus: the control the focus is on is the stop', async () => {
      table({}, 3)
      await flushPromises()

      onClaim(1)
      await flushPromises()

      expect(stops()).toEqual([document.activeElement])
    })

    it('stays on the same finding when the rows change under it, and goes to the nearest row when it is gone', async () => {
      const wrapper = table({}, 5)
      await flushPromises()
      onClaim(3)
      await flushPromises()

      await wrapper.setProps({ rows: items(3, 3) })
      await flushPromises()
      expect(stops()).toHaveLength(1)
      expect(stops()[0]!.closest('tr')!.getAttribute('data-key')).toBe('4')

      await wrapper.setProps({ rows: items(2, 10) })
      await flushPromises()
      expect(stops()).toHaveLength(1)
      expect(stops()[0]!.closest('tr')).not.toBeNull()
    })
  })

  describe('stacked under 640 pixels', () => {
    it('makes the first control of the first row the tab stop, and no control of the head, whose words stay', async () => {
      screen(true)
      table({}, 3)
      await flushPromises()

      expect(stops()).toHaveLength(1)
      expect(stops()[0]!.closest('tr')!.getAttribute('data-key')).toBe('1')
      expect(stops()[0]!.getAttribute('role')).toBe('checkbox')
      expect([...document.body.querySelectorAll('thead [tabindex]')].map(control => control.getAttribute('tabindex'))).toEqual(['-1', '-1', '-1'])
      expect(document.body.querySelector('thead')!.textContent).toContain('Level')
    })

    it('stays on the first row on the Up arrow and Page Up, which would have led to the head', async () => {
      screen(true)
      table({}, 3)
      await flushPromises()
      onClaim(0)

      key('ArrowUp')
      expect(rowOfFocus()).toBe(0)
      key('PageUp')
      expect(rowOfFocus()).toBe(0)
      key('ArrowDown')
      key('ArrowUp')
      key('ArrowUp')

      expect(rowOfFocus()).toBe(0)
      expect(focused().closest('thead')).toBeNull()
    })

    it('follows the screen: a head control is the stop while the table is not stacked, and a row\'s once it is', async () => {
      const width = screen(false)
      table({}, 3)
      await flushPromises()
      expect(stops()[0]!.closest('thead')).not.toBeNull()

      await width.change(true)
      expect(stops()).toHaveLength(1)
      expect(stops()[0]!.closest('tr')!.getAttribute('data-key')).toBe('1')

      await width.change(false)
      expect(stops()).toHaveLength(1)
      expect(stops()[0]!.closest('thead')).not.toBeNull()
    })

    it('keeps the stop the focus was on when the screen changes under it', async () => {
      const width = screen(false)
      table({}, 3)
      await flushPromises()
      onClaim(1)
      await flushPromises()

      await width.change(true)

      expect(stops()).toEqual([document.activeElement])
    })
  })

  describe('the arrow keys', () => {
    it('move a row down and up, keeping the column, and stop at the first and the last', async () => {
      table({}, 3)
      await flushPromises()
      onClaim(0)

      expect(key('ArrowDown').defaultPrevented).toBe(true)
      expect(rowOfFocus()).toBe(1)
      expect(focused().tagName).toBe('A')
      key('ArrowDown')
      key('ArrowDown')
      expect(rowOfFocus()).toBe(2)
      key('ArrowUp')
      key('ArrowUp')
      expect(rowOfFocus()).toBe(0)
      key('ArrowUp')
      expect(document.activeElement!.closest('thead')).not.toBeNull()
      key('ArrowUp')
      expect(document.activeElement!.closest('thead')).not.toBeNull()
    })

    it('move between the checkbox, the claim and the menu of a row, left and right', async () => {
      table({}, 2)
      await flushPromises()
      rowEls()[0]!.querySelector<HTMLElement>('[role="checkbox"]')!.focus()

      key('ArrowRight')
      expect(focused().tagName).toBe('A')
      key('ArrowRight')
      expect(focused().getAttribute('aria-label')).toBe('Triage #1')
      key('ArrowRight')
      expect(focused().getAttribute('aria-label')).toBe('Triage #1')
      key('ArrowLeft')
      key('ArrowLeft')
      expect(focused().getAttribute('role')).toBe('checkbox')
      key('ArrowLeft')
      expect(focused().getAttribute('role')).toBe('checkbox')
    })

    it('keep the column when a row has no control in it, going to the nearest', async () => {
      table({}, 2)
      await flushPromises()
      // The header holds the checkbox and two sort buttons; a row, the checkbox, the claim and the menu.
      document.body.querySelector<HTMLElement>('thead button[aria-label^="Sort"]')!.focus()
      expect(focused().getAttribute('aria-label')).toBe('Sort by Level')

      key('ArrowDown')
      expect(rowOfFocus()).toBe(0)
      expect(focused().closest('td, th')).not.toBeNull()
    })
  })

  describe('home, end and the page keys', () => {
    it('go to the first and last control of the row with Home and End', async () => {
      table({}, 2)
      await flushPromises()
      onClaim(1)

      key('End')
      expect(focused().getAttribute('aria-label')).toBe('Triage #2')
      key('Home')
      expect(focused().getAttribute('role')).toBe('checkbox')
      expect(rowOfFocus()).toBe(1)
    })

    it('go to the first and last row loaded with Ctrl+Home and Ctrl+End, in the same column', async () => {
      table({}, 30)
      await flushPromises()
      onClaim(5)

      key('End', { ctrlKey: true })
      expect(rowOfFocus()).toBe(29)
      expect(focused().tagName).toBe('A')
      key('Home', { ctrlKey: true })
      expect(rowOfFocus()).toBe(0)
      expect(focused().tagName).toBe('A')
    })

    it('go 10 rows with Page Down and Page Up, to the last and the first at the ends', async () => {
      table({}, 30)
      await flushPromises()
      onClaim(0)

      key('PageDown')
      expect(rowOfFocus()).toBe(10)
      key('PageDown')
      key('PageDown')
      expect(rowOfFocus()).toBe(29)
      key('PageUp')
      expect(rowOfFocus()).toBe(19)
      key('PageUp')
      key('PageUp')
      expect(rowOfFocus()).toBe(0)
    })

    it('ask for the next page when Page Down goes past the last row loaded, and continue once the rows have come', async () => {
      const wrapper = table({ total: 80 }, 30)
      await flushPromises()
      onClaim(25)

      key('PageDown')
      expect(wrapper.emitted('loadMore')).toHaveLength(1)
      expect(rowOfFocus()).toBe(29)

      await wrapper.setProps({ rows: items(60) })
      await flushPromises()
      expect(rowOfFocus()).toBe(35)
      expect(wrapper.emitted('loadMore')).toHaveLength(1)
    })

    it('ask for the next page when the Down arrow reaches the last row loaded, and go on to its first new row', async () => {
      const wrapper = table({ total: 40 }, 30)
      await flushPromises()
      onClaim(29)

      key('ArrowDown')
      expect(wrapper.emitted('loadMore')).toHaveLength(1)
      await wrapper.setProps({ rows: items(40) })
      await flushPromises()

      expect(rowOfFocus()).toBe(30)
    })

    it('ask for nothing when every row is loaded', async () => {
      const wrapper = table({ total: 30 }, 30)
      await flushPromises()
      onClaim(25)

      key('PageDown')

      expect(wrapper.emitted('loadMore')).toBeUndefined()
      expect(rowOfFocus()).toBe(29)
    })
  })

  describe('selecting', () => {
    it('toggles the row of the checkbox that is clicked, which Space does on the checkbox in focus', async () => {
      const wrapper = table({}, 3)
      await flushPromises()

      rowEls()[1]!.querySelector<HTMLElement>('[role="checkbox"]')!.click()
      await flushPromises()
      expect(wrapper.emitted('select')).toEqual([[new Set(['2'])]])

      await wrapper.setProps({ selected: new Set(['2']) })
      rowEls()[1]!.querySelector<HTMLElement>('[role="checkbox"]')!.click()
      await flushPromises()
      expect(wrapper.emitted('select')![1]).toEqual([new Set()])
    })

    it('toggles the row with Shift+Space from any control of it, and does not open its menu', async () => {
      const wrapper = table({}, 3)
      await flushPromises()
      rowEls()[2]!.querySelector<HTMLElement>('button[aria-label^="Triage"]')!.focus()

      const event = key(' ', { shiftKey: true })

      expect(event.defaultPrevented).toBe(true)
      expect(wrapper.emitted('select')).toEqual([[new Set(['3'])]])
      onClaim(0)
      key(' ', { shiftKey: true })
      expect(wrapper.emitted('select')![1]).toEqual([new Set(['1'])])
    })

    it('leaves Space on the checkbox to the checkbox, which toggles it by itself', async () => {
      const wrapper = table({}, 3)
      await flushPromises()
      rowEls()[0]!.querySelector<HTMLElement>('[role="checkbox"]')!.focus()

      const event = key(' ', { shiftKey: true })

      expect(event.defaultPrevented).toBe(false)
      expect(wrapper.emitted('select')).toBeUndefined()
    })

    it('selects every row shown with the header\'s checkbox, and takes them away again', async () => {
      const wrapper = table({ selected: new Set(['9']) }, 3)
      await flushPromises()
      const all = document.body.querySelector<HTMLElement>('thead [role="checkbox"]')!
      expect(all.getAttribute('aria-checked')).toBe('false')

      all.click()
      await flushPromises()
      expect(wrapper.emitted('select')).toEqual([[new Set(['9', '1', '2', '3'])]])

      await wrapper.setProps({ selected: new Set(['1', '2', '3']) })
      expect(document.body.querySelector('thead [role="checkbox"]')!.getAttribute('aria-checked')).toBe('true')
      document.body.querySelector<HTMLElement>('thead [role="checkbox"]')!.click()
      await flushPromises()
      expect(wrapper.emitted('select')![1]).toEqual([new Set()])
    })

    it('says some of the rows are selected with the header\'s mixed state', async () => {
      table({ selected: new Set(['2']) }, 3)
      await flushPromises()

      expect(document.body.querySelector('thead [role="checkbox"]')!.getAttribute('aria-checked')).toBe('mixed')
    })

    it('selects the range from the last row toggled with Shift and a click, as a list of mail does', async () => {
      const wrapper = table({}, 8)
      await flushPromises()
      const box = (row: number) => rowEls()[row]!.querySelector<HTMLElement>('[role="checkbox"]')!

      box(1).click()
      await flushPromises()
      await wrapper.setProps({ selected: new Set(['2']) })
      box(5).dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, shiftKey: true }))
      await flushPromises()

      expect(wrapper.emitted('select')![1]).toEqual([new Set(['2', '3', '4', '5', '6'])])
    })
  })

  describe('sorting', () => {
    it('gives the sorted column\'s head alone aria-sort, and a button that names itself', async () => {
      table({ sort: { column: 'seen', direction: 'descending' } }, 1)
      await flushPromises()

      const heads = [...document.body.querySelectorAll('thead th')]
      expect(heads.map(head => head.getAttribute('aria-sort'))).toEqual([null, null, null, 'descending', null])
      expect([...document.body.querySelectorAll('thead button[aria-label^="Sort"]')].map(button => button.getAttribute('aria-label'))).toEqual(['Sort by Level', 'Sort by Seen'])
    })

    it('draws no aria-sort while no column is sorted, and says which column was pressed', async () => {
      const wrapper = table({}, 1)
      await flushPromises()

      expect(document.body.querySelector('[aria-sort]')).toBeNull()
      document.body.querySelectorAll<HTMLElement>('thead button[aria-label^="Sort"]')[1]!.click()
      expect(wrapper.emitted('sort')).toEqual([['seen']])
    })
  })

  describe('while a menu or a dialog is open', () => {
    it('leaves the keys to it', async () => {
      table({}, 3)
      await flushPromises()
      onClaim(0)
      const menu = document.createElement('div')
      menu.setAttribute('role', 'menu')
      document.body.append(menu)

      const event = key('ArrowDown')

      expect(event.defaultPrevented).toBe(false)
      expect(rowOfFocus()).toBe(0)
      menu.remove()
      const dialog = document.createElement('div')
      dialog.setAttribute('role', 'dialog')
      document.body.append(dialog)
      expect(key('ArrowDown').defaultPrevented).toBe(false)
      dialog.remove()
      expect(key('ArrowDown').defaultPrevented).toBe(true)
    })

    it('leaves Enter to the link and the menu button, which follow and open by themselves', async () => {
      table({}, 2)
      await flushPromises()
      onClaim(0)
      expect(key('Enter').defaultPrevented).toBe(false)
      rowEls()[0]!.querySelector<HTMLElement>('button[aria-label^="Triage"]')!.focus()
      expect(key('Enter').defaultPrevented).toBe(false)
    })
  })

  describe('focusRow', () => {
    it('puts the focus on a row, in the column the focus was in, for a page that takes a row away', async () => {
      const wrapper = table({}, 5)
      await flushPromises()
      onClaim(4)

      await wrapper.setProps({ rows: items(2) })
      await flushPromises()
      ;(wrapper.vm as unknown as { focusRow: (index: number) => void }).focusRow(1)

      expect(rowOfFocus()).toBe(1)
      expect(focused().tagName).toBe('A')
    })
  })
})
