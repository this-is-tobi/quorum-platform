import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it, vi } from 'vitest'

const functions = [() => 1, () => 2]
const mocks = [vi.fn(), vi.fn()]

function form(value: string): FormData {
  const data = new FormData()
  data.append('field', value)
  return data
}

// What differs, each made of 1 or of 2.
const differing: [string, (n: 1 | 2) => unknown][] = [
  ['two dates', n => new Date(n)],
  ['two sets', n => new Set([n])],
  ['two maps', n => new Map([['key', n]])],
  ['the messages of two errors', n => new Error(`${n}`)],
  ['the causes of two errors', n => new Error('same', { cause: n })],
  ['two functions', n => functions[n - 1]],
  ['two mocks', n => mocks[n - 1]],
  ['two lists of URL parameters', n => new URLSearchParams(`q=${n}`)],
  ['two lengths of bytes', n => new Uint8Array(n)],
  ['two DOMExceptions', n => new DOMException(`${n}`, 'AbortError')],
  ['two AggregateErrors', n => new AggregateError([new Error(`${n}`)], 'same')],
]

// The value, and what is expected of it, of another kind.
const otherKinds: [string, unknown, unknown][] = [
  ['an array for a set', ['a'], new Set(['a'])],
  ['an object for a map', { a: 1 }, new Map([['a', 1]])],
  ['an object for a date', {}, new Date(0)],
  ['an object for an error', { message: 'said' }, new Error('said')],
  ['an object for a function', {}, () => 1],
]

describe('what the matchers refuse, by test-equality.ts', () => {
  it.each(differing)('tells apart %s', (_, make) => {
    expect(() => expect({ v: make(2) }).toMatchObject({ v: make(1) })).toThrow()
    expect({ v: make(1) }).toMatchObject({ v: make(1) })
  })

  it.each(otherKinds)('refuses %s', (_, actual, expected) => {
    expect(() => expect({ v: actual }).toMatchObject({ v: expected } as object)).toThrow()
  })

  it('refuses two FormData that differ, in toEqual', () => {
    expect(() => expect(form('2')).toEqual(form('1'))).toThrow()
    expect(form('1')).toEqual(form('1'))
  })

  it('refuses a difference beside a matcher', () => {
    const wanted = { count: expect.any(Number), at: new Date(1) }

    expect(() => expect({ count: 1, at: new Date(2) }).toMatchObject(wanted)).toThrow()
    expect({ count: 1, at: new Date(1) }).toMatchObject(wanted)
  })

  it('lets through part of an object inside a Map, as toMatchObject of Vitest does', () => {
    expect({ v: new Map([['key', { x: 1, y: 2 }]]) }).toMatchObject({ v: new Map([['key', { x: 1 }]]) })
  })

  it('lets through a property expected as undefined, as toEqual of Vitest does', () => {
    expect({ a: 1 }).toEqual({ a: 1, b: undefined })
  })

  // Inside `arrayContaining` Bun hands the tester a pair the other way round, the matcher first.
  it('lets Bun judge a matcher within an element of arrayContaining', () => {
    const wanted = expect.arrayContaining([{ id: expect.any(String) }])
    const [named, numbered] = [vi.fn(), vi.fn()]
    named([{ id: 'a' }])
    numbered([{ id: 1 }])

    expect([{ id: 'a' }]).toEqual(wanted)
    expect(named).toHaveBeenCalledWith(wanted)
    expect(() => expect([{ id: 1 }]).toEqual(wanted)).toThrow()
    expect(() => expect(numbered).toHaveBeenCalledWith(wanted)).toThrow()
  })

  // happy-dom's `json()` gives arrays of its own realm, whose methods are not the ones of an array written here.
  it('lets through the arrays of another realm', async () => {
    const sent = await new Request('http://localhost/', { method: 'POST', body: '{"list":["one"],"more":1}' }).json() as object

    expect(sent).toMatchObject({ list: ['one'] })
  })

  // Bun's native comparisons ask no tester.
  it('is still needed, Bun passing by itself some of what differs', () => {
    const passes = [
      ...differing.map(([, make]) => Bun.deepMatch({ v: make(1) } as object, { v: make(2) })),
      ...otherKinds.map(([, actual, expected]) => Bun.deepMatch({ v: expected } as object, { v: actual })),
      Bun.deepEquals(form('2'), form('1')),
    ]

    expect(passes, 'Bun refuses all of these by itself now: test-equality.ts can go').toContain(true)
  })

  // The tester compares as Vitest's matchers did only at their version. Renovate moves the two together.
  it('has the @vitest/expect of the vitest installed', () => {
    const version = (name: string) => (JSON.parse(readFileSync(join(import.meta.dirname, '../node_modules', name, 'package.json'), 'utf8')) as { version: string }).version

    expect(version('@vitest/expect'), 'Move @vitest/expect and vitest together, both to one exact version, in web/package.json').toBe(version('vitest'))
  })
})
