import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import BusWires from './BusWires.vue'

const bus = { paths: ['M452 69H472M472 69V69', 'M472 69C512 69 508 69 548 69'], rings: [{ x: 452, y: 69 }, { x: 548, y: 69 }] }

describe('busWires', () => {
  it('draws the paths and a ring at each end, hidden from a screen reader: the two headings say it', () => {
    const wrapper = mount(BusWires, { props: { bus } })

    const svg = wrapper.get('svg[data-wires]')
    expect(svg.attributes('aria-hidden')).toBe('true')
    expect(svg.findAll('path').map(path => path.attributes('d'))).toEqual(bus.paths)
    expect(svg.findAll('circle').map(ring => [ring.attributes('cx'), ring.attributes('cy'), ring.attributes('r')])).toEqual([['452', '69', '6'], ['548', '69', '6']])
  })

  it('draws no drawing with no wire', () => {
    expect(mount(BusWires, { props: { bus: { paths: [], rings: [] } } }).find('svg').exists()).toBe(false)
  })
})
