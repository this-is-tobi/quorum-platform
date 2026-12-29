import { describe, expect, it } from 'vitest'
import { wirePath } from './wires'

describe('wirePath', () => {
  it('goes across, turns round, and goes across again, level where it leaves and where it arrives', () => {
    expect(wirePath({ x: 6, y: 20 }, { x: 80, y: 100 })).toBe('M6 20C40 20 46 100 80 100')
  })

  it('climbs as well as it falls, and is straight between two points at one height', () => {
    expect(wirePath({ x: 0, y: 90 }, { x: 100, y: 10 })).toBe('M0 90C34 90 66 10 100 10')
    expect(wirePath({ x: 0, y: 5 }, { x: 100, y: 5 })).toBe('M0 5C34 5 66 5 100 5')
  })

  it('keeps a tenth of a pixel of what a browser measures, and no more', () => {
    expect(wirePath({ x: 6.123456, y: 20.05 }, { x: 80.999, y: 100 })).toBe('M6.1 20.1C40.1 20.1 47 100 81 100')
  })
})
