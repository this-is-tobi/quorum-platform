import type { Segment } from './types'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { RouterLink } from 'vue-router'
import { anyPathRouter } from '~/test/router'
import BarStack from './BarStack.vue'
import ChartTooltip from './ChartTooltip.vue'

const segment = (mark: Segment['mark'], value: number, to?: string): Segment => ({ mark, value, tip: [`${value} ${mark}`, 'security · of 12 open'], to })

const row = {
  key: 'security',
  label: 'security',
  to: '/p/acme/findings?profile=security',
  segments: [
    segment('undecided', 6, '/p/acme/findings?judgement=undecided'),
    segment('true', 4, '/p/acme/findings?judgement=true'),
    segment('false', 0, '/p/acme/findings?judgement=false'),
    segment('not-exploitable', 2, '/p/acme/findings?judgement=not-exploitable'),
  ],
  end: '12 open · 6 undecided',
  endTip: ['12 open', '6 undecided, 0 unreviewed'] as const,
}

const mountBars = (props: InstanceType<typeof BarStack>['$props']) => mount(BarStack, { props, global: { plugins: [anyPathRouter()] } })

describe('barStack', () => {
  it('draws a bar as wide as its total over the maximum', () => {
    const wrapper = mountBars({ rows: [row], max: 24 })

    expect(wrapper.find('svg.qp-chart-svg').attributes('width')).toBe('50%')
    expect(wrapper.find('svg.qp-chart-svg').attributes('aria-hidden')).toBe('true')
  })

  it('places each segment after the ones before it, by their share of the total, and draws no segment of nothing', () => {
    const wrapper = mountBars({ rows: [row], max: 24 })
    const marks = wrapper.findAll('a.qp-mark')

    expect(marks).toHaveLength(3)
    expect(marks.map(mark => mark.find('svg').attributes('x'))).toEqual(['0%', '50%', '83.333%'])
    expect(marks.map(mark => mark.find('svg').attributes('width'))).toEqual(['50%', '33.333%', '16.667%'])
    expect(marks.map(mark => mark.find('rect').classes())).toEqual([
      ['qp-m', 'qp-m-undecided'],
      ['qp-m', 'qp-m-true'],
      ['qp-m', 'qp-m-not-exploitable'],
    ])
  })

  it('draws the last segment twice, the second square over its start alone, so only the end of the bar is round', () => {
    const wrapper = mountBars({ rows: [row], max: 24 })
    const marks = wrapper.findAll('a.qp-mark')

    expect(marks[0]?.findAll('rect.qp-m')).toHaveLength(1)
    expect(marks[1]?.findAll('rect.qp-m')).toHaveLength(1)
    const last = marks[2]?.findAll('rect.qp-m') ?? []
    expect(last).toHaveLength(2)
    // The square one is on top: under the rounded one, its edge would show a second, round start inside the square one.
    expect(last[0]?.attributes('rx')).toBe('4')
    expect(last[1]?.attributes('rx')).toBeUndefined()
    expect(last[1]?.attributes('width')).toBe('100%')
    expect(last[1]?.classes()).toContain('qp-square-start')
  })

  it('separates the segments with a gap of the card\'s colour, and starts the first with none', () => {
    const wrapper = mountBars({ rows: [row], max: 24 })
    const marks = wrapper.findAll('a.qp-mark')

    expect(marks[0]?.find('rect.qp-gap').exists()).toBe(false)
    expect(marks[1]?.find('rect.qp-gap').attributes('width')).toBe('2')
    expect(marks[2]?.find('rect.qp-gap').exists()).toBe(true)
  })

  it('writes a count inside a segment from 6 % of the axis, and not under', () => {
    const wrapper = mountBars({ rows: [{ ...row, segments: [segment('undecided', 5), segment('true', 6)] }], max: 100 })
    const counts = wrapper.findAll('text.qp-seg')

    expect(counts).toHaveLength(1)
    expect(counts[0]?.text()).toBe('6')
    expect(counts[0]?.classes()).toContain('qp-on-true')
  })

  it('writes the segment\'s own label in place of its count, through the shown text', () => {
    const labelled = { ...segment('true', 10), label: `7${String.fromCharCode(0x202E)}` }
    const wrapper = mountBars({ rows: [{ ...row, segments: [labelled] }], max: 20 })

    expect(wrapper.find('text.qp-seg').text()).toBe('7<U+202E>')
  })

  it('makes each segment a link that no key reaches', () => {
    const wrapper = mountBars({ rows: [row], max: 24 })
    const marks = wrapper.findAll('a.qp-mark')

    expect(marks.map(mark => mark.attributes('tabindex'))).toEqual(['-1', '-1', '-1'])
    expect(marks.map(mark => mark.attributes('href'))).toEqual([
      '/p/acme/findings?judgement=undecided',
      '/p/acme/findings?judgement=true',
      '/p/acme/findings?judgement=not-exploitable',
    ])
  })

  it('draws a segment with no target as a mark without a link', () => {
    const wrapper = mountBars({ rows: [{ ...row, segments: [segment('undecided', 6)] }], max: 24 })

    expect(wrapper.find('a.qp-mark').attributes('href')).toBeUndefined()
  })

  it('shows a segment\'s tip when the pointer enters it, and the end label\'s when it enters that', async () => {
    const wrapper = mountBars({ rows: [row], max: 24 })
    const tooltip = wrapper.findComponent(ChartTooltip)
    expect(tooltip.props('tip')).toBeNull()

    await wrapper.findAll('a.qp-mark')[1]?.trigger('pointerenter')
    expect(tooltip.props('tip')).toEqual(['4 true', 'security · of 12 open'])

    await wrapper.find('.qp-bar-end').trigger('pointerenter')
    expect(tooltip.props('tip')).toEqual(['12 open', '6 undecided, 0 unreviewed'])
  })

  it('writes the row\'s label as a link when it has a target, and as text when it has none', () => {
    const wrapper = mountBars({ rows: [row, { ...row, key: 'docs', label: 'docs', to: undefined }], max: 24 })
    const labels = wrapper.findAll('.qp-bar-label')

    expect(wrapper.findAllComponents(RouterLink)).toHaveLength(1)
    expect(labels[0]?.element.tagName).toBe('A')
    expect(labels[0]?.attributes('href')).toBe('/p/acme/findings?profile=security')
    expect(labels[1]?.element.tagName).toBe('SPAN')
  })

  it('writes the end label, and every text a person wrote, through the shown text', () => {
    const hostile = `evil${String.fromCharCode(0x202E)}name`
    const wrapper = mountBars({ rows: [{ ...row, label: hostile, end: `${hostile} open` }], max: 24 })

    expect(wrapper.find('.qp-bar-label').text()).toBe('evil<U+202E>name')
    expect(wrapper.find('.qp-bar-end').text()).toBe('evil<U+202E>name open')
  })

  it('draws no bar for a row with nothing in it, and keeps its end label', () => {
    const wrapper = mountBars({ rows: [{ ...row, segments: [segment('undecided', 0)], end: '0 open' }], max: 24 })

    expect(wrapper.find('svg.qp-chart-svg').exists()).toBe(false)
    expect(wrapper.find('.qp-bar-end').text()).toBe('0 open')
  })

  it('never divides by an empty axis', () => {
    const wrapper = mountBars({ rows: [{ ...row, segments: [segment('undecided', 0)] }], max: 0 })

    expect(wrapper.find('svg.qp-chart-svg').exists()).toBe(false)
  })
})
