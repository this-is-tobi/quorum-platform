import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ChartTooltip from './ChartTooltip.vue'
import DotInterval from './DotInterval.vue'

const rows = [
  { key: 'all', label: 'all kept', judged: 12, held: 9, interval: { low: 0.4677, high: 0.9111 }, text: '9 of 12 held', tip: ['9 of 12 held', 'all kept · likely 5 to 11 of 12'] as const },
  { key: 'dissent', label: 'one dissent', judged: 3, held: 3, text: 'too few judged (3)' },
]

const mountDots = (props: Partial<InstanceType<typeof DotInterval>['$props']> = {}) => mount(DotInterval, { props: { rows, ...props } })

describe('dotInterval', () => {
  it('reads its axis in words from none to all', () => {
    const wrapper = mountDots()

    expect(wrapper.findAll('.qp-dirow-axis text').map(label => label.text())).toEqual(['none', '1 in 4', 'half', '3 in 4', 'all'])
    expect(wrapper.findAll('.qp-dirow-axis text').map(label => label.attributes('x'))).toEqual(['0%', '25%', '50%', '75%', '100%'])
  })

  it('draws the whisker from the low to the high end of the interval, and the dot at held over judged', () => {
    const wrapper = mountDots()
    const drawn = wrapper.findAll('.qp-dirow')[0]
    const whisker = drawn?.findAll('line.qp-whisker')

    expect([whisker?.[0]?.attributes('x1'), whisker?.[0]?.attributes('x2')]).toEqual(['46.77%', '91.11%'])
    expect(whisker?.slice(1).map(cap => cap.attributes('x1'))).toEqual(['46.77%', '91.11%'])
    expect(drawn?.find('circle.qp-dot').attributes('cx')).toBe('75%')
  })

  it('draws a grid of five lines in each row, at none, a quarter, half, three quarters and all', () => {
    const wrapper = mountDots()

    expect(wrapper.findAll('.qp-dirow')[0]?.findAll('line.qp-grid').map(line => line.attributes('x1'))).toEqual(['0%', '25%', '50%', '75%', '100%'])
  })

  it('draws no dot for a row without an interval, and says why in its text', () => {
    const wrapper = mountDots()
    const drawn = wrapper.findAll('.qp-dirow')[1]

    expect(drawn?.find('circle').exists()).toBe(false)
    expect(drawn?.find('line.qp-whisker').exists()).toBe(false)
    expect(drawn?.find('.qp-dirow-val').text()).toBe('too few judged (3)')
  })

  it('writes the label and the text through the shown text, and hides the plot from a reader', () => {
    const hostile = `a${String.fromCharCode(0x202E)}b`
    const wrapper = mountDots({ rows: [{ ...rows[0]!, label: hostile, text: hostile }] })

    expect(wrapper.find('.qp-dirow-label').text()).toBe('a<U+202E>b')
    expect(wrapper.find('.qp-dirow-val').text()).toBe('a<U+202E>b')
    expect(wrapper.findAll('svg.qp-chart-svg').every(svg => svg.attributes('aria-hidden') === 'true')).toBe(true)
  })

  it('shows a row\'s tip when the pointer enters it, and none for a row that has none', async () => {
    const wrapper = mountDots()
    const tooltip = wrapper.findComponent(ChartTooltip)
    expect(tooltip.props('tip')).toBeNull()

    await wrapper.findAll('.qp-dirow')[0]?.trigger('pointerenter')
    expect(tooltip.props('tip')).toEqual(['9 of 12 held', 'all kept · likely 5 to 11 of 12'])

    await wrapper.findAll('.qp-dirow')[0]?.trigger('pointerleave')
    await wrapper.findAll('.qp-dirow')[1]?.trigger('pointerenter')
    expect(tooltip.props('tip')).toEqual(['9 of 12 held', 'all kept · likely 5 to 11 of 12'])
  })
})
