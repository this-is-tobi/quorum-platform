import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StateMark from '../marks/StateMark.vue'
import ChartLegend from './ChartLegend.vue'

describe('chartLegend', () => {
  it('draws one entry for each item with its words', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [
      { mark: 'undecided', label: 'undecided' },
      { mark: 'not-exploitable', label: 'not exploitable' },
    ] } })

    expect(wrapper.findAll('li').map(entry => entry.text())).toEqual(['undecided', 'not exploitable'])
  })

  it('takes the swatch\'s class from its mark', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [
      { mark: 'undecided', label: 'a' },
      { mark: 'ramp-2', label: 'b' },
    ] } })

    expect(wrapper.findAll('li > span:first-of-type').map(swatch => swatch.classes())).toEqual([
      ['qp-sw', 'qp-sw-undecided', 'hidden', 'forced-colors:inline-block'],
      ['qp-sw', 'qp-sw-ramp-2'],
    ])
  })

  // The bars are told apart by pattern under forced colours, which is when a swatch of one says more than the mark.
  it('keys a judgement by its mark, and by the swatch of its bars under forced colours', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [{ mark: 'false', label: 'false' }, { mark: 'ramp-1', label: 'seen before' }] } })

    const marks = wrapper.findAllComponents(StateMark)
    expect(marks.map(mark => mark.props())).toEqual([{ judgement: 'false', size: 12 }])
    expect(marks[0]!.classes()).toContain('forced-colors:hidden')
  })

  it('draws the median as a solid line, the 90th percentile as a dashed one and a hollow week as a hollow point', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [
      { mark: 'median', label: 'median' },
      { mark: 'p90', label: '90th percentile' },
      { mark: 'hollow', label: 'fewer than 5 judged' },
    ] } })

    expect(wrapper.findAll('li > span:first-of-type').map(swatch => swatch.classes())).toEqual([
      ['qp-key-line'],
      ['qp-key-dash'],
      ['qp-key-hollow'],
    ])
  })

  it('writes the words through the shown text and keeps its swatches from a reader', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [{ mark: 'true', label: `t${String.fromCharCode(0x202E)}` }] } })

    expect(wrapper.find('li').text()).toBe('t<U+202E>')
    expect(wrapper.find('li > span:first-of-type').attributes('aria-hidden')).toBe('true')
    expect(wrapper.find('li > svg').attributes('aria-hidden')).toBe('true')
  })
})
