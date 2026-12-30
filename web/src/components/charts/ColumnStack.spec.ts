import type { Segment } from './types'
import { TriangleAlert } from '@lucide/vue'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { stubResizeObserver } from '~/test/resize'
import { anyPathRouter } from '~/test/router'
import ChartTooltip from './ChartTooltip.vue'
import ColumnStack from './ColumnStack.vue'

const segment = (mark: Segment['mark'], value: number): Segment => ({ mark, value, tip: [`${value} ${mark}`, 'run'], to: `/runs/${mark}` })

const columns = [
  { key: '1', label: '#1', to: '/runs/1', segments: [segment('whole', 2), segment('left', 1)] },
  { key: '2', label: '#2', flag: 'gap' as const, to: '/runs/2', segments: [segment('whole', 4)] },
  { key: '3', label: '#3', note: 'public', to: '/runs/3', segments: [segment('whole', 0)] },
]

function mountColumns(props: Partial<InstanceType<typeof ColumnStack>['$props']> = {}) {
  return mount(ColumnStack, {
    props: { columns, yFormat: (v: number) => `${v} f`, plotHeight: 228, ...props },
    global: { plugins: [anyPathRouter()] },
  })
}

describe('columnStack', () => {
  it('writes the ticks of the axis of the tallest stack, each through the format', () => {
    const wrapper = mountColumns()

    expect(wrapper.find('.qp-yaxis').attributes('aria-hidden')).toBe('true')
    expect(wrapper.findAll('.qp-yaxis text').map(tick => tick.text())).toEqual(['0 f', '1 f', '2 f', '3 f', '4 f'])
  })

  it('draws a grid line at each tick, and the axis over the zero', () => {
    const wrapper = mountColumns()
    const grid = wrapper.findAll('line.qp-grid')

    expect(grid.map(line => line.attributes('y1'))).toEqual(['168.5', '128.5', '88.5', '48.5', '8.5'])
    expect(wrapper.find('line.qp-axis').attributes('y1')).toBe('168.5')
  })

  it('gives each column its band, and its marks the centre of it', () => {
    const wrapper = mountColumns()
    const columns = wrapper.findAll('.qp-column')

    expect(columns.map(column => column.attributes('x'))).toEqual(['0%', '33.333%', '66.667%'])
    expect(columns.map(column => column.attributes('width'))).toEqual(['33.333%', '33.333%', '33.333%'])
    expect(columns[0]?.find('a.qp-mark svg').attributes('x')).toBe('50%')
  })

  it('stretches each hit rect over its band and no further, so that a crowded band never reaches its neighbour', () => {
    const hits = mountColumns().findAll('.qp-column a.qp-mark rect.qp-hit')

    expect(hits.length).toBeGreaterThan(0)
    expect(new Set(hits.map(hit => [hit.attributes('x'), hit.attributes('width')].join()))).toEqual(new Set(['0,100%']))
  })

  it('stacks the segments bottom up in the order given, the last one drawn twice, square over its foot alone', () => {
    const wrapper = mountColumns()
    const first = wrapper.findAll('.qp-column')[0]?.findAll('rect.qp-m') ?? []

    expect(first.map(rect => [rect.classes().find(name => name.startsWith('qp-m-')), rect.attributes('y'), rect.attributes('height'), rect.attributes('rx')])).toEqual([
      ['qp-m-whole', '88', '80', undefined],
      ['qp-m-left', '48', '40', '4'],
      ['qp-m-left', '48', '40', undefined],
    ])
    expect(first[2]?.classes()).toContain('qp-square-foot')
  })

  // A file in 164 is under a pixel of this plot, and the outline of the piece over it would hide it.
  it('draws a piece too small to be seen at the least height it is given, those above it standing on it', () => {
    const files = [{ key: '1', label: '#1', to: '/runs/1', segments: [segment('whole', 160), segment('part', 1), segment('left', 3)] }]
    const drawn = (least?: number) => mountColumns({ columns: files, least }).findAll('rect.qp-m:not(.qp-square-foot)').map(rect => [rect.attributes('y'), rect.attributes('height')])

    expect(drawn(4)).toEqual([['47.6', '158.4'], ['43.6', '4'], ['39.6', '4']])
    expect(drawn()).toEqual([['47.6', '158.4'], ['46.61', '0.99'], ['43.64', '2.97']])
  })

  it('draws nothing for a column of nothing', () => {
    const wrapper = mountColumns()

    expect(wrapper.findAll('.qp-column')[2]?.find('rect.qp-m').exists()).toBe(false)
  })

  it('links each segment without putting it in the tab order, and shows its tip', async () => {
    const wrapper = mountColumns()
    const mark = wrapper.findAll('.qp-column')[0]?.find('a.qp-mark')

    expect(mark?.attributes('tabindex')).toBe('-1')
    expect(mark?.attributes('href')).toBe('/runs/whole')

    await mark?.trigger('pointerenter')
    expect(wrapper.findComponent(ChartTooltip).props('tip')).toEqual(['2 whole', 'run'])
  })

  it('draws the alert icon under a column with a gap, and the note under its label', () => {
    const wrapper = mountColumns()
    const drawn = wrapper.findAll('.qp-column')

    expect(drawn[0]?.findComponent(TriangleAlert).exists()).toBe(false)
    expect(drawn[1]?.findComponent(TriangleAlert).exists()).toBe(true)
    expect(drawn[2]?.find('.qp-note').text()).toBe('public')
    expect(wrapper.findAll('.qp-column .qp-note')).toHaveLength(1)
  })

  it('writes the labels through the shown text', () => {
    const wrapper = mountColumns({ columns: [{ ...columns[0]!, label: `#1${String.fromCharCode(0x202E)}` }] })

    expect(wrapper.find('.qp-label').text()).toBe('#1<U+202E>')
  })

  describe('with the plot measured', () => {
    afterEach(() => {
      vi.unstubAllGlobals()
    })

    // Four bins, the widest label of 12 characters: 96 px, a band of 100 px or more holds every one.
    const bins = ['over 90 days', '31–90 days', '8–30 days', 'up to 7 days'].map((label, index) => ({ ...columns[0]!, key: String(index), label }))
    const hidden = (wrapper: ReturnType<typeof mountColumns>) => wrapper.findAll('.qp-label').flatMap((label, index) => label.classes().includes('qp-alt') ? [index] : [])

    it('draws every label at a wide width, and thins them at a narrow one, whatever the screen', async () => {
      const observer = stubResizeObserver()
      const wrapper = mountColumns({ columns: bins })
      const plot = wrapper.find('svg[width="100%"]').element

      observer.resize(plot, 700)
      await wrapper.vm.$nextTick()
      expect(hidden(wrapper)).toEqual([])

      observer.resize(plot, 280)
      await wrapper.vm.$nextTick()
      expect(hidden(wrapper)).toEqual([1, 2])
    })

    it('keeps the last column\'s label by giving way the one before it', async () => {
      const observer = stubResizeObserver()
      const wrapper = mountColumns({ columns: bins })
      await wrapper.vm.$nextTick()

      observer.resize(wrapper.find('svg[width="100%"]').element, 280)
      await wrapper.vm.$nextTick()

      const shown = wrapper.findAll('.qp-label').filter(label => !label.classes().includes('qp-alt')).map(label => label.text())
      expect(shown).toEqual(['over 90 days', 'up to 7 days'])
    })

    it('thins the notes under the columns by the same room, keeping those that keep apart', async () => {
      const observer = stubResizeObserver()
      const noted = Array.from({ length: 10 }, (_, index) => ({ ...columns[0]!, key: String(index), label: `#${index}`, note: 'public' }))
      const wrapper = mountColumns({ columns: noted })
      await wrapper.vm.$nextTick()
      const hiddenNotes = () => wrapper.findAll('.qp-note').flatMap((note, index) => note.classes().includes('qp-alt') ? [index] : [])

      observer.resize(wrapper.find('svg[width="100%"]').element, 600)
      await wrapper.vm.$nextTick()
      expect(hiddenNotes()).toEqual([])

      observer.resize(wrapper.find('svg[width="100%"]').element, 300)
      await wrapper.vm.$nextTick()
      expect(hiddenNotes()).toEqual([1, 3, 5, 7, 9])
    })

    it('draws every label while the plot is not measured', () => {
      expect(hidden(mountColumns({ columns: bins }))).toEqual([])
    })
  })

  it('leaves room under the labels for the notes and the icons, and no more than the labels when there are none', () => {
    const bare = mountColumns({ columns: [columns[0]!] })

    expect(bare.find('svg.qp-chart-svg').attributes('height')).toBe('228')
    expect(bare.find('line.qp-axis').attributes('y1')).toBe('206.5')
    expect(mountColumns().find('line.qp-axis').attributes('y1')).toBe('168.5')
  })

  it('takes the axis its parent gives it, whatever the columns hold', () => {
    const wrapper = mountColumns({ scale: { max: 100, ticks: [0, 50, 100] } })

    expect(wrapper.findAll('.qp-yaxis text').map(tick => tick.text())).toEqual(['0 f', '50 f', '100 f'])
    expect(wrapper.findAll('line.qp-grid').map(line => line.attributes('y1'))).toEqual(['168.5', '88.5', '8.5'])
    expect(wrapper.findAll('.qp-column')[0]?.find('rect.qp-m').attributes('height')).toBe('3.2')
  })

  it('writes no label, note or icon when it is not the chart that carries the x axis, and keeps the room of the axis alone', () => {
    const wrapper = mountColumns({ unlabelled: true })

    expect(wrapper.find('.qp-label').exists()).toBe(false)
    expect(wrapper.find('.qp-note').exists()).toBe(false)
    expect(wrapper.findComponent(TriangleAlert).exists()).toBe(false)
    expect(wrapper.find('line.qp-axis').attributes('y1')).toBe('224.5')
    expect(wrapper.findAll('.qp-column')[0]?.findAll('rect.qp-m').length).toBeGreaterThan(0)
  })

  it('writes the word of an absent column up the plot, over its band, through the shown text', () => {
    const wrapper = mountColumns({ columns: [{ key: '1', label: '#1', absent: `with${String.fromCharCode(0x202E)}held`, segments: [] }, columns[0]!], unlabelled: true })
    const word = wrapper.findAll('.qp-column')[0]!.find('.qp-absent')

    expect(word.text()).toBe('with<U+202E>held')
    expect(word.attributes('transform')).toBe('translate(4 220) rotate(-90)')
    expect(wrapper.findAll('.qp-absent')).toHaveLength(1)
    expect(wrapper.findAll('.qp-column')[0]?.find('rect.qp-m').exists()).toBe(false)
  })

  it('draws an axis of 0 to 1 for no columns at all', () => {
    const wrapper = mountColumns({ columns: [] })

    expect(wrapper.findAll('.qp-yaxis text').map(tick => tick.text())).toEqual(['0 f', '1 f'])
  })
})
