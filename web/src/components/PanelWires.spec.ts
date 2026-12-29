import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import PanelWires from './PanelWires.vue'

const end = { x: 700, y: 113 }
const wires = [{ d: 'M0 0', end }, { d: 'M1 1', end }]
const votes = [{ lens: 'a', answer: 'keep' }, { lens: 'b', answer: 'failed: a timeout' }, { lens: 'c', answer: 'reject' }]

describe('panelWires', () => {
  it('draws the wires for no one to hear, with one ring where they leave the line', () => {
    const wrapper = mount(PanelWires, { props: { wires, votes } })

    expect(wrapper.get('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.get('svg').classes()).toContain('qp-glyph')
    expect(wrapper.findAll('path').map(path => path.attributes('d'))).toEqual(['M0 0', 'M1 1'])
    expect(wrapper.findAll('circle').map(ring => [ring.attributes('cx'), ring.attributes('cy'), ring.attributes('r')])).toEqual([['700', '113', '6']])
  })

  it('dashes the wire of a vote that rejects, and counts no wire for a failed one', () => {
    const wrapper = mount(PanelWires, { props: { wires, votes } })

    expect(wrapper.findAll('path').map(path => path.attributes('stroke-dasharray'))).toEqual([undefined, '2 5'])
  })

  it('draws nothing with no wire', () => {
    expect(mount(PanelWires, { props: { wires: [], votes } }).find('svg').exists()).toBe(false)
  })
})
