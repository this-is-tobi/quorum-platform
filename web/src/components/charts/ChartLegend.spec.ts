import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ChartLegend from './ChartLegend.vue'

describe('chartLegend', () => {
  it('draws one entry for each item with its words', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [
      { mark: 'whole', label: 'whole' },
      { mark: 'part', label: 'in part' },
    ] } })

    expect(wrapper.findAll('li').map(entry => entry.text())).toEqual(['whole', 'in part'])
  })

  it('takes the swatch\'s class from its mark', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [
      { mark: 'count', label: 'a' },
      { mark: 'part', label: 'b' },
    ] } })

    expect(wrapper.findAll('li > span:first-of-type').map(swatch => swatch.classes())).toEqual([
      ['qp-sw', 'qp-sw-count'],
      ['qp-sw', 'qp-sw-part'],
    ])
  })

  it('writes the words through the shown text and keeps its swatches from a reader', () => {
    const wrapper = mount(ChartLegend, { props: { entries: [{ mark: 'left', label: `t${String.fromCharCode(0x202E)}` }] } })

    expect(wrapper.find('li').text()).toBe('t<U+202E>')
    expect(wrapper.find('li > span:first-of-type').attributes('aria-hidden')).toBe('true')
  })
})
