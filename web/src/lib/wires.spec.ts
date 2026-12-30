import { describe, expect, it } from 'vitest'
import { busLimit, busPath, wirePath } from './wires'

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

describe('busPath', () => {
  const people = [{ x: 100, y: 20 }, { x: 100, y: 80 }, { x: 100, y: 140 }]
  const projects = [{ x: 200, y: 30 }, { x: 200, y: 90 }]

  it('joins the people by a line beside them, then parts from its middle for each project', () => {
    expect(busPath(people, projects)).toEqual([
      'M100 20H120M100 80H120M100 140H120M120 20V140',
      'M120 80C160 80 160 30 200 30',
      'M120 80C160 80 160 90 200 90',
    ])
  })

  it('leaves one person as one wire, with no line to join', () => {
    expect(busPath([people[0]!], [projects[1]!])).toEqual(['M100 20H120M120 20V20', 'M120 20C160 20 160 90 200 90'])
  })

  it('draws nothing without a person, or without a project', () => {
    expect(busPath([], projects)).toEqual([])
    expect(busPath(people, [])).toEqual([])
  })

  it('keeps a tenth of a pixel of what a browser measures, and no more', () => {
    expect(busPath([{ x: 100.04, y: 20.05 }], [{ x: 200.96, y: 30 }])).toEqual(['M100 20.1H120M120 20.1V20.1', 'M120 20.1C160 20.1 161 30 201 30'])
  })

  it('is drawn for at most 14 people and 14 projects', () => {
    expect(busLimit).toBe(14)
  })
})
