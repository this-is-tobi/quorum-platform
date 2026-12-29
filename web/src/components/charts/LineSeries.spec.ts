import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ChartTooltip from './ChartTooltip.vue'
import LineSeries from './LineSeries.vue'

const hour = 3_600_000
const day = 24 * hour

function point(index: number, median: number | undefined, p90: number | undefined, hollow = false) {
  return {
    key: `w${index}`,
    label: `Week ${index}`,
    median,
    p90,
    hollow,
    tip: [`week ${index}`, 'median'] as const,
  }
}

// Six weeks: the third is hollow (fewer than 5 judged), the fifth has no value at all, the sixth one judgement.
const points = [
  point(1, 4 * hour, 10 * hour),
  point(2, day, 3 * day),
  point(3, 2 * hour, 3 * hour, true),
  point(4, 6 * hour, 30 * day),
  point(5, undefined, undefined),
  point(6, 3 * hour, 3 * hour, true),
]

const mountWeeks = (given: typeof points = points) => mount(LineSeries, { props: { points: given, plotHeight: 190 } })

describe('lineSeries', () => {
  it('draws a dot at each week\'s median, hollow where too few were judged, and none for a week with no time', () => {
    const wrapper = mountWeeks()
    const dots = wrapper.findAll('circle')

    expect(dots.map(dot => dot.attributes('cx'))).toEqual(['8.333%', '25%', '41.667%', '58.333%', '91.667%'])
    expect(dots.map(dot => dot.classes())).toEqual([['qp-week'], ['qp-week'], ['qp-week-hollow'], ['qp-week'], ['qp-week-hollow']])
  })

  it('draws a line from each median up to the slowest tenth, where that is longer', () => {
    const wrapper = mountWeeks()
    const reaches = wrapper.findAll('line.qp-reach')

    expect(reaches.map(reach => reach.attributes('x1'))).toEqual(['8.333%', '25%', '41.667%', '58.333%'])
    for (const [at, reach] of reaches.entries()) {
      expect(reach.attributes('x2')).toBe(reach.attributes('x1'))
      expect(Number(reach.attributes('y2'))).toBeLessThan(Number(reach.attributes('y1')))
      expect(reach.attributes('y1')).toBe(wrapper.findAll('circle')[at]!.attributes('cy'))
    }
  })

  it('reads its heights on a log axis with lines at 1 hour, 1 day and 1 week', () => {
    const wrapper = mountWeeks()

    expect(wrapper.findAll('.qp-yaxis text').map(tick => tick.text())).toEqual(['1 hour', '1 day', '1 week'])
    // The slowest time of all, 30 days, is at the head of the plot.
    expect(Math.min(...wrapper.findAll('line.qp-reach').map(reach => Number(reach.attributes('y2'))))).toBe(8)
  })

  it('writes the first week\'s date and `this week` under the axis, through the shown text', () => {
    const wrapper = mountWeeks([{ ...points[0]!, label: `Oct${String.fromCharCode(0x202E)} 12` }, points[1]!, points[2]!])

    expect(wrapper.findAll('.qp-label').map(label => label.text())).toEqual(['Oct<U+202E> 12', 'this week'])
  })

  it('writes one date alone when it holds one week', () => {
    expect(mountWeeks([points[0]!]).findAll('.qp-label').map(label => label.text())).toEqual(['this week'])
  })

  it('shows a week\'s tip when the pointer enters its band, hollow or not', async () => {
    const wrapper = mountWeeks()

    await wrapper.findAll('.qp-band')[2]?.trigger('pointerenter')

    expect(wrapper.findComponent(ChartTooltip).props('tip')).toEqual(['week 3', 'median'])
  })

  it('draws an axis and no mark for weeks with no value at all', () => {
    const wrapper = mountWeeks([point(1, undefined, undefined), point(2, undefined, undefined)])

    expect(wrapper.findAll('circle')).toHaveLength(0)
    expect(wrapper.findAll('line.qp-reach')).toHaveLength(0)
    expect(wrapper.findAll('.qp-yaxis text')).toHaveLength(3)
  })
})
