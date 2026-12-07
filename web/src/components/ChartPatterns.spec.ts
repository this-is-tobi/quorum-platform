import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ChartPatterns from './ChartPatterns.vue'

describe('chartPatterns', () => {
  const wrapper = mount(ChartPatterns)

  it('is one svg that no reader meets and that stays in the layout, so no engine drops its patterns', () => {
    expect(wrapper.findAll('svg')).toHaveLength(1)
    expect(wrapper.find('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.find('svg').attributes('focusable')).toBe('false')
    expect(wrapper.find('svg').classes()).not.toContain('hidden')
  })

  it('holds the three textures of the judgements that a colour cannot tell apart', () => {
    const patterns = wrapper.findAll('pattern')

    expect(patterns.map(pattern => pattern.attributes('id'))).toEqual(['qp-tx-true', 'qp-tx-false', 'qp-tx-not-exploitable'])
    for (const pattern of patterns) {
      expect(pattern.attributes('width')).toBe('6')
      expect(pattern.attributes('height')).toBe('6')
      expect(pattern.attributes('patternUnits') ?? pattern.attributes('patternunits')).toBe('userSpaceOnUse')
    }
  })

  it('rotates the lines 45 degrees for true, -45 for false and both for not exploitable', () => {
    const turns = (id: string) => wrapper.findAll(`#${id} line`).map(line => line.attributes('transform'))

    expect(turns('qp-tx-true')).toEqual(['rotate(45 3 3)'])
    expect(turns('qp-tx-false')).toEqual(['rotate(-45 3 3)'])
    expect(turns('qp-tx-not-exploitable')).toEqual(['rotate(45 3 3)', 'rotate(-45 3 3)'])
  })

  it('draws on the system\'s colours, so forced colours keep the lines visible', () => {
    expect(wrapper.find('#qp-tx-true rect').attributes('fill')).toBe('Canvas')
    expect(wrapper.find('#qp-tx-true line').attributes('stroke')).toBe('CanvasText')
    expect(wrapper.find('#qp-tx-true line').attributes('stroke-width')).toBe('1.5')
  })
})
