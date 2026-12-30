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

    expect([...new Set(named)]).toEqual(['qp-tx-part'])
    for (const id of named) {
      expect(wrapper.find(`pattern#${id}`).exists(), id).toBe(true)
    }
  })

  // The hatch of the legend's swatch: its colours are charts.css's, the theme's and under forced colours the system's.
  it('draws the files reviewed in part as stripes of 1.5px every 4px at 45 degrees, in colours the stylesheet sets', () => {
    const pattern = wrapper.find('#qp-tx-part')
    const attribute = (name: string) => pattern.attributes(name) ?? pattern.attributes(name.toLowerCase())

    expect([attribute('width'), attribute('height')]).toEqual(['4', '4'])
    expect(attribute('patternUnits')).toBe('userSpaceOnUse')
    expect(attribute('patternTransform')).toBe('rotate(45)')
    expect(pattern.findAll('rect').map(rect => [rect.classes().join(' '), rect.attributes('width'), rect.attributes('height'), rect.attributes('fill')])).toEqual([
      ['qp-tx-ground', '4', '4', undefined],
      ['qp-tx-line', '1.5', '4', undefined],
    ])
  })
})
