import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { h } from 'vue'
import DataTable from './DataTable.vue'

interface Item { id: string, claim: string, file?: string, project?: string }

const columns = [
  { key: 'level', label: 'Level' },
  { key: 'claim', label: 'Finding', rowHeader: true },
  { key: 'seen', label: 'Seen', class: 'max-xl:hidden' },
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

/** Rows of files, in the order given: what a list by file hands the grid. */
const inFiles = (...files: string[]): Item[] => files.map((file, index) => ({ id: String(index + 1), claim: `Claim ${index + 1}`, file }))
const byFile = (row: Item) => ({ key: `${row.project ?? ''}\n${row.file}`, label: row.file!, lead: row.project })

/** The rows of findings: a group's heading is a row too, and none of these. */
const rowEls = () => [...document.body.querySelectorAll<HTMLElement>('tbody tr:not([data-group])')]
const headings = () => [...document.body.querySelectorAll<HTMLElement>('tr[data-group] th')]
const everyRow = () => [...document.body.querySelectorAll<HTMLElement>('tr')]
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

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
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

  it('names the role of each part, since its rows are laid out by CSS, which can drop a table\'s own', async () => {
    table({}, 1)
    await flushPromises()

    expect([...document.body.querySelectorAll('thead, tbody')].map(group => group.getAttribute('role'))).toEqual(['rowgroup', 'rowgroup'])
    expect(everyRow().map(row => row.getAttribute('role'))).toEqual(['row', 'row'])
    expect([...document.body.querySelectorAll('thead th')].map(cell => cell.getAttribute('role'))).toEqual(Array.from({ length: 5 }).fill('columnheader'))
    const row = rowEls()[0]!
    expect([...row.children].map(cell => cell.getAttribute('role'))).toEqual(['gridcell', 'gridcell', 'rowheader', 'gridcell', 'gridcell'])
    expect([...row.children].map(cell => cell.getAttribute('data-column'))).toEqual(['select', 'level', 'claim', 'seen', 'menu'])
    expect(row.querySelector('th')!.getAttribute('scope')).toBe('row')
  })

  it('shows the words of the checkbox that selects every row, the headings of the columns being for assistive technology', async () => {
    table({}, 2)
    await flushPromises()

    const label = document.body.querySelector('thead label')!
    expect(label.textContent!.trim()).toBe('Select all shown')
    expect(label.querySelector('[role="checkbox"]')).not.toBeNull()
    expect([...document.body.querySelectorAll('thead th:not([data-column])')].map(head => head.classList.contains('sr-only'))).toEqual([true, true, true, true])
    expect(document.body.querySelector('thead button:not([role="checkbox"])')).toBeNull()
  })

  it('keeps the whole head for assistive technology alone when nothing can be selected', async () => {
    table({ selectable: false }, 2)
    await flushPromises()

    expect(document.body.querySelector('thead tr')!.classList.contains('sr-only')).toBe(true)
    expect([...document.body.querySelectorAll('thead th')].map(head => head.textContent!.trim())).toEqual(['Level', 'Finding', 'Seen', 'Triage'])
  })

  describe('in groups', () => {
    const grouped = (rows: Item[], props: Record<string, unknown> = {}) => table({ rows, total: rows.length, groupOf: byFile, ...props })

    it('heads each run of rows of one group with a header of that row group, across the whole grid', async () => {
      grouped(inFiles('a.ts', 'a.ts', 'b.ts'))
      await flushPromises()

      expect(headings().map(head => head.textContent!.trim())).toEqual(['a.ts', 'b.ts'])
      expect(headings().map(head => [head.getAttribute('scope'), head.getAttribute('role'), head.getAttribute('colspan')])).toEqual([['rowgroup', 'rowheader', '5'], ['rowgroup', 'rowheader', '5']])
      expect([...document.body.querySelectorAll('tbody')].map(body => [...body.querySelectorAll('tr:not([data-group])')].map(row => row.getAttribute('data-key')))).toEqual([['1', '2'], ['3']])
    })

    it('leads a heading with the group\'s lead, and draws both through the text a person can see all of', async () => {
      grouped([{ id: '1', claim: 'One', file: 'src/cart/\u202Eplace.ts', project: 'storefront' }])
      await flushPromises()

      expect(headings()[0]!.querySelector('b')!.textContent!.trim()).toBe('storefront')
      expect(headings()[0]!.textContent!.replace(/\s+/g, ' ').trim()).toBe('storefront src/cart/<U+202E>place.ts')
      // The lead, and the path in the pieces it breaks between.
      expect(headings()[0]!.querySelectorAll('[data-shown-text]')).toHaveLength(4)
      expect(headings()[0]!.querySelectorAll('wbr')).toHaveLength(2)
    })

    it('draws one heading for a group whose rows come over two pages', async () => {
      const wrapper = grouped(inFiles('a.ts', 'a.ts'), { total: 4 })
      await flushPromises()

      await wrapper.setProps({ rows: inFiles('a.ts', 'a.ts', 'a.ts', 'b.ts') })
      await flushPromises()

      expect(headings().map(head => head.textContent!.trim())).toEqual(['a.ts', 'b.ts'])
      expect(rowEls()).toHaveLength(4)
    })

    it('heads a group again when it comes back after another, as one path does in two projects', async () => {
      grouped([
        { id: '1', claim: 'One', file: 'a.ts', project: 'payments' },
        { id: '2', claim: 'Two', file: 'a.ts', project: 'storefront' },
        { id: '3', claim: 'Three', file: 'a.ts', project: 'payments' },
      ])
      await flushPromises()

      expect(headings().map(head => head.textContent!.replace(/\s+/g, ' ').trim())).toEqual(['payments a.ts', 'storefront a.ts', 'payments a.ts'])
      expect(rowEls().map(row => row.getAttribute('data-key'))).toEqual(['1', '2', '3'])
    })

    it('counts the headings in the grid\'s rows and in each row\'s index, once every row is read', async () => {
      grouped(inFiles('a.ts', 'a.ts', 'b.ts'))
      await flushPromises()

      expect(document.body.querySelector('table')!.getAttribute('aria-rowcount')).toBe('6')
      expect(everyRow().map(row => row.getAttribute('aria-rowindex'))).toEqual(['1', '2', '3', '4', '5', '6'])
    })

    it('says the count of rows is unknown while a page is still to come, the files of it being unknown', async () => {
      grouped(inFiles('a.ts', 'b.ts'), { total: 9 })
      await flushPromises()

      expect(document.body.querySelector('table')!.getAttribute('aria-rowcount')).toBe('-1')
      expect(everyRow().map(row => row.getAttribute('aria-rowindex'))).toEqual(['1', '2', '3', '4', '5'])
    })

    it('goes from the last finding of a file to the first of the next with the Down arrow, and back with Up', async () => {
      grouped(inFiles('a.ts', 'a.ts', 'b.ts'))
      await flushPromises()
      onClaim(1)

      key('ArrowDown')
      expect(focused().textContent).toBe('Claim 3')
      key('ArrowUp')
      expect(focused().textContent).toBe('Claim 2')
    })

    it('counts findings alone with the page keys and Ctrl+End, whatever the headings between', async () => {
      grouped(inFiles(...Array.from({ length: 30 }, (_, index) => `${Math.floor(index / 2)}.ts`)))
      await flushPromises()
      onClaim(0)

      key('PageDown')
      expect(focused().textContent).toBe('Claim 11')
      key('PageUp')
      expect(focused().textContent).toBe('Claim 1')
      key('End', { ctrlKey: true })
      expect(focused().textContent).toBe('Claim 30')
      key('Home', { ctrlKey: true })
      expect(focused().textContent).toBe('Claim 1')
    })

    it('selects findings alone in a range that spans files', async () => {
      const wrapper = grouped(inFiles('a.ts', 'b.ts', 'b.ts', 'c.ts'))
      await flushPromises()
      const box = (row: number) => rowEls()[row]!.querySelector<HTMLElement>('[role="checkbox"]')!

      box(0).click()
      await flushPromises()
      await wrapper.setProps({ selected: new Set(['1']) })
      box(3).dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, shiftKey: true }))
      await flushPromises()

      expect(wrapper.emitted('select')![1]).toEqual([new Set(['1', '2', '3', '4'])])
    })
  })

  it('gives each column\'s class to its cells', async () => {
    table({}, 2)
    await flushPromises()

    expect([...document.body.querySelectorAll('.max-xl\\:hidden')].map(cell => cell.getAttribute('data-column'))).toEqual(['seen', 'seen'])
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

    it('go from the head\'s checkbox down to the first row\'s, and from the menu up to it', async () => {
      table({}, 2)
      await flushPromises()
      document.body.querySelector<HTMLElement>('thead [role="checkbox"]')!.focus()

      key('ArrowDown')
      expect(rowOfFocus()).toBe(0)
      expect(focused().getAttribute('role')).toBe('checkbox')

      // The head has no menu: the nearest cell that has a control takes the focus.
      key('End')
      key('ArrowUp')
      expect(focused().closest('thead')).not.toBeNull()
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
