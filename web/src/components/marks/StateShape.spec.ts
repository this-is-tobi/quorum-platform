import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StateShape from './StateShape.vue'

function draw(kind: 'undecided' | 'true' | 'not-exploitable' | 'false', x = 100, y = 50, radius = 16) {
  return mount({
    components: { StateShape },
    template: `<svg><StateShape kind="${kind}" :x="${x}" :y="${y}" :radius="${radius}" /></svg>`,
  }).findAll('circle, path').map(shape => shape.attributes())
}

describe('stateShape', () => {
  it('draws a mark\'s shapes in whole figures and tenths in a box of 20', () => {
    expect(draw('false', 10, 10, 10)).toMatchObject([{ r: '8.5', 'stroke-width': '3' }, { d: 'M5 15L15 5', 'stroke-width': '3' }])
    expect(draw('not-exploitable', 10, 10, 10)[1]).toMatchObject({ r: '3.6' })
  })

  it('draws a disc of the radius for true', () => {
    expect(draw('true')).toEqual([{ cx: '100', cy: '50', r: '16', fill: 'currentColor' }])
  })

  it('draws a ring inside the radius for undecided', () => {
    expect(draw('undecided')).toEqual([{ cx: '100', cy: '50', r: '13.6', fill: 'none', stroke: 'currentColor', 'stroke-width': '4.8' }])
  })

  it('draws a ring with a dot for not exploitable', () => {
    expect(draw('not-exploitable')[1]).toEqual({ cx: '100', cy: '50', r: '5.76', fill: 'currentColor' })
  })

  it('strikes the ring of a false judgement from its lower left to its upper right', () => {
    expect(draw('false')[1]).toEqual({ d: 'M92 58L108 42', stroke: 'currentColor', 'stroke-width': '4.8' })
  })
})
