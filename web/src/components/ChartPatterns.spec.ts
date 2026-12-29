import { readFileSync } from 'node:fs'
import { join } from 'node:path'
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

  it('draws a pattern for every fill charts.css names', () => {
    const css = readFileSync(join(import.meta.dirname, '../styles/charts.css'), 'utf8')
    const named = [...css.matchAll(/url\(#([\w-]+)\)/g)].map(found => found[1]!)

    expect(named).toEqual(['qp-tx-ramp-2'])
    for (const id of named) {
      expect(wrapper.find(`pattern#${id}`).exists(), id).toBe(true)
    }
  })

  it('draws the ramp\'s middle step as lines at 45 degrees, on the system\'s colours, so forced colours keep them visible', () => {
    const pattern = wrapper.find('#qp-tx-ramp-2')

    expect([pattern.attributes('width'), pattern.attributes('height')]).toEqual(['6', '6'])
    expect(pattern.attributes('patternUnits') ?? pattern.attributes('patternunits')).toBe('userSpaceOnUse')
    expect(pattern.find('rect').attributes('fill')).toBe('Canvas')
    expect(pattern.find('line').attributes('stroke')).toBe('CanvasText')
    expect(pattern.find('line').attributes('stroke-width')).toBe('1.5')
    expect(pattern.find('line').attributes('transform')).toBe('rotate(45 3 3)')
  })
})
