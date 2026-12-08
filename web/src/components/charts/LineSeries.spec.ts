import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { durationTick } from '~/lib/words/values'
import { stubResizeObserver } from '~/test/resize'
import ChartTooltip from './ChartTooltip.vue'
import LineSeries from './LineSeries.vue'

const hour = 3_600_000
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

// Six weeks: the third is hollow (fewer than 5 judged), the fifth has no value at all.
const points = [
  point(1, 4 * hour, 10 * hour),
  point(2, 8 * hour, 20 * hour),
  point(3, 2 * hour, 3 * hour, true),
  point(4, 6 * hour, 30 * hour),
  point(5, undefined, undefined),
  point(6, 3 * hour, 12 * hour),
]

function mountLines(props: Partial<InstanceType<typeof LineSeries>['$props']> = {}) {
  return mount(LineSeries, {
    props: { points, yFormat: durationTick, plotHeight: 190, ...props },
  })
}

describe('lineSeries', () => {
  it('draws a point for every week with a value, hollow where the week is, and none for a week with no value', () => {
    const wrapper = mountLines()
    const medians = wrapper.findAll('circle').filter(circle => circle.classes().some(name => name === 'qp-pt-median' || name === 'qp-median'))

    expect(wrapper.findAll('circle')).toHaveLength(10)
    expect(medians).toHaveLength(5)
    expect(medians.map(circle => circle.attributes('cx'))).toEqual(['8.333%', '25%', '41.667%', '58.333%', '91.667%'])
    expect(wrapper.findAll('circle.qp-pt-hollow')).toHaveLength(2)
    expect(wrapper.findAll('circle.qp-pt-hollow').map(circle => circle.attributes('cx'))).toEqual(['41.667%', '41.667%'])
    expect(wrapper.findAll('circle').every(circle => circle.attributes('r') === '4')).toBe(true)
  })

  it('joins two weeks only when both have a value and neither is hollow', () => {
    const wrapper = mountLines()
    const median = wrapper.findAll('line.qp-line.qp-median')
    const p90 = wrapper.findAll('line.qp-line.qp-p90')

    expect(median).toHaveLength(1)
    expect([median[0]?.attributes('x1'), median[0]?.attributes('x2')]).toEqual(['8.333%', '25%'])
    expect(p90).toHaveLength(1)
    expect([p90[0]?.attributes('x1'), p90[0]?.attributes('x2')]).toEqual(['8.333%', '25%'])
  })

  it('draws the median solid and the 90th percentile dashed', () => {
    const wrapper = mountLines()

    expect(wrapper.find('line.qp-median').attributes('stroke-dasharray')).toBeUndefined()
    expect(wrapper.find('line.qp-p90').attributes('stroke-dasharray')).toBe('5 4')
  })

  it('takes its y axis from the duration axis: hours for 30 hours', () => {
    const wrapper = mountLines()

    expect(wrapper.findAll('.qp-yaxis text').map(tick => tick.text())).toEqual(['0', '10h', '20h', '30h'])
  })

  it('puts the highest value at the top of the axis and the lowest above the bottom', () => {
    const wrapper = mountLines()
    const top = wrapper.findAll('circle.qp-pt-p90').find(circle => circle.attributes('cx') === '58.333%')

    expect(top?.attributes('cy')).toBe('8')
  })

  it('shows a week\'s tip when the pointer enters its band, hollow or not', async () => {
    const wrapper = mountLines()

    await wrapper.findAll('.qp-band')[2]?.trigger('pointerenter')

    expect(wrapper.findComponent(ChartTooltip).props('tip')).toEqual(['week 3', 'median'])
  })

  it('writes a label under each week through the shown text', () => {
    const wrapper = mountLines({ points: [{ ...points[0]!, label: `W${String.fromCharCode(0x202E)}` }, points[1]!] })
    const labels = wrapper.findAll('.qp-label')

    expect(labels.map(label => label.text())).toEqual(['W<U+202E>', 'Week 2'])
    expect(labels.map(label => label.classes().includes('qp-alt'))).toEqual([false, false])
  })

  describe('with the plot measured', () => {
    afterEach(() => {
      vi.unstubAllGlobals()
    })

    // Twelve weeks of 6 characters each take 54 px: a label every second week needs 100 px a band, one in three less.
    const weeks = Array.from({ length: 12 }, (_, index) => ({ ...point(index + 1, hour, 2 * hour), label: `Sep ${index + 10}` }))
    const hidden = (wrapper: ReturnType<typeof mountLines>) => wrapper.findAll('.qp-label').flatMap((label, index) => label.classes().includes('qp-alt') ? [index] : [])

    it('draws every week\'s label at a wide width, and thins them at a narrow one, whatever the screen', async () => {
      const observer = stubResizeObserver()
      const wrapper = mountLines({ points: weeks })
      const plot = wrapper.find('svg[width="100%"]').element

      observer.resize(plot, 1200)
      await wrapper.vm.$nextTick()
      expect(hidden(wrapper)).toEqual([])

      observer.resize(plot, 600)
      await wrapper.vm.$nextTick()
      expect(hidden(wrapper)).toEqual([1, 3, 5, 7, 9, 10])

      observer.resize(plot, 300)
      await wrapper.vm.$nextTick()
      expect(hidden(wrapper)).toEqual([1, 2, 4, 5, 7, 8, 9, 10])
    })

    it('keeps the first and the last week\'s label where they fit', async () => {
      const observer = stubResizeObserver()
      const wrapper = mountLines({ points: weeks })
      await wrapper.vm.$nextTick()

      observer.resize(wrapper.find('svg[width="100%"]').element, 420)
      await wrapper.vm.$nextTick()

      const shown = wrapper.findAll('.qp-label').filter(label => !label.classes().includes('qp-alt')).map(label => label.text())
      expect(shown).toHaveLength(6)
      expect(shown[0]).toBe('Sep 10')
      expect(shown.at(-1)).toBe('Sep 21')
    })
  })

  it('draws an axis and no mark for weeks with no value at all', () => {
    const wrapper = mountLines({ points: [point(1, undefined, undefined), point(2, undefined, undefined)] })

    expect(wrapper.findAll('circle')).toHaveLength(0)
    expect(wrapper.findAll('.qp-yaxis text').map(tick => tick.text())).toEqual(['0', '1m'])
  })
})
