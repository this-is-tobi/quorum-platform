import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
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

    expect(wrapper.findAll('li > span:first-child').map(swatch => swatch.classes())).toEqual([
      ['qp-sw', 'qp-sw-undecided'],
      ['qp-sw', 'qp-sw-ramp-2'],
    ])
  })

  it('draws the median as a solid line, the 90th percentile as a dashed one and a hollow week as a hollow point', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [
      { mark: 'median', label: 'median' },
      { mark: 'p90', label: '90th percentile' },
      { mark: 'hollow', label: 'fewer than 5 judged' },
    ] } })

    expect(wrapper.findAll('li > span:first-child').map(swatch => swatch.classes())).toEqual([
      ['qp-key-line'],
      ['qp-key-dash'],
      ['qp-key-hollow'],
    ])
  })

  it('writes the words through the shown text and keeps its swatches from a reader', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [{ mark: 'true', label: `t${String.fromCharCode(0x202E)}` }] } })

    expect(wrapper.find('li').text()).toBe('t<U+202E>')
    expect(wrapper.find('li > span:first-child').attributes('aria-hidden')).toBe('true')
  })
})
