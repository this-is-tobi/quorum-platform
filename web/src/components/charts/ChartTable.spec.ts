import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { RouterLink } from 'vue-router'
import { anyPathRouter } from '~/test/router'
import ChartTable from './ChartTable.vue'

const columns = [
  { key: 'run', label: 'Run' },
  { key: 'kept', label: 'Kept', numeric: true },
]
const rows = [
  { key: '1', cells: { run: { text: '#1', to: '/runs/1' }, kept: { text: '4', to: '/findings?run=1' } } },
  { key: '2', cells: { run: { text: '#2' }, kept: { text: '12' } } },
]

function mountTable(props: Partial<InstanceType<typeof ChartTable>['$props']> = {}) {
  return mount(ChartTable, {
    props: { caption: 'Kept findings per run', columns, rows, ...props },
    global: { plugins: [anyPathRouter()] },
  })
}

describe('chartTable', () => {
  afterEach(() => vi.restoreAllMocks())

  it('is a real table with a caption a reader hears and an eye does not need', () => {
    const wrapper = mountTable()

    expect(wrapper.find('table').exists()).toBe(true)
    expect(wrapper.find('caption').text()).toBe('Kept findings per run')
    expect(wrapper.find('caption').classes()).toContain('sr-only')
  })

  it('heads each column with a column header', () => {
    const wrapper = mountTable()
    const heads = wrapper.findAll('thead th')

    expect(heads.map(head => head.text())).toEqual(['Run', 'Kept'])
    expect(heads.map(head => head.attributes('scope'))).toEqual(['col', 'col'])
  })

  it('aligns numeric cells to the right in tabular figures, and the others not', () => {
    const wrapper = mountTable()
    const cells = wrapper.findAll('tbody tr')[1]?.findAll('td') ?? []

    expect(cells[1]?.classes()).toEqual(expect.arrayContaining(['text-right', 'tabular-nums']))
    expect(cells[0]?.classes()).not.toContain('text-right')
    expect(wrapper.findAll('thead th')[1]?.classes()).toContain('text-right')
  })

  it('writes a cell with a target as a link with its text, and the others as text', () => {
    const wrapper = mountTable()
    const links = wrapper.findAllComponents(RouterLink)

    expect(links.map(link => link.text())).toEqual(['#1', '4'])
    expect(links.map(link => link.attributes('href'))).toEqual(['/runs/1', '/findings?run=1'])
    expect(wrapper.findAll('tbody tr')[1]?.find('a').exists()).toBe(false)
  })

  it('gives each link the room of 24 by 24 pixels the plot\'s marks stand for, and pushes a number\'s to the right', () => {
    const [run, kept] = mountTable().findAllComponents(RouterLink)

    expect(run?.classes()).toEqual(expect.arrayContaining(['inline-flex', 'min-h-6', 'min-w-6', 'items-center']))
    expect(run?.classes()).not.toContain('justify-end')
    expect(kept?.classes()).toEqual(expect.arrayContaining(['inline-flex', 'min-h-6', 'min-w-6', 'items-center', 'justify-end']))
  })

  it('writes every text through the shown text', () => {
    const hostile = `a${String.fromCharCode(0x202E)}b`
    const wrapper = mountTable({
      caption: hostile,
      columns: [{ key: 'run', label: hostile }],
      rows: [{ key: '1', cells: { run: { text: hostile } } }, { key: '2', cells: { run: { text: hostile, to: '/x' } } }],
    })

    expect(wrapper.find('caption').text()).toBe('a<U+202E>b')
    expect(wrapper.find('th').text()).toBe('a<U+202E>b')
    expect(wrapper.findAll('tbody td').map(cell => cell.text())).toEqual(['a<U+202E>b', 'a<U+202E>b'])
  })

  it('leaves a cell a row does not give empty', () => {
    const wrapper = mountTable({ rows: [{ key: '1', cells: { run: { text: '#1' } } }] })

    expect(wrapper.findAll('tbody td').map(cell => cell.text())).toEqual(['#1', ''])
  })

  it('scrolls a table too wide for its place in a region the keyboard reaches, named as the table', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(340)
    vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockReturnValue(520)
    const wrapper = mountTable()
    await wrapper.vm.$nextTick()

    const region = wrapper.get('[data-slot="table-container"]')
    expect([region.attributes('role'), region.attributes('tabindex'), region.attributes('aria-label')]).toEqual(['region', '0', 'Kept findings per run'])
  })

  it('takes no focus while its whole width is shown', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(520)
    vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockReturnValue(520)
    const wrapper = mountTable()
    await wrapper.vm.$nextTick()

    const container = wrapper.get('[data-slot="table-container"]')
    expect([container.attributes('role'), container.attributes('tabindex'), container.attributes('aria-label')]).toEqual([undefined, undefined, undefined])
  })
})
