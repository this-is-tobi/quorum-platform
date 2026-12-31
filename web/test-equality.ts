import { equals, iterableEquality, subsetEquality } from '@vitest/expect'
import { expect } from 'vitest'

// Bun 1.5.0's matchers pass values that differ, and that Vitest refused: toMatchObject a nested Date, Set, Map, Error,
// function or list of URL parameters (oven-sh/bun#44405 reports some); toEqual two different FormData, or URL
// parameters in another order. So a pair goes on to Bun's own comparison only if Vitest's, from the package its
// matchers use, takes it too. build/test-equality.spec.ts holds this, and says when Bun needs it no more. Two iterators
// that differ but can be read only once, as `set.values()` or a generator gives, can still pass, as in Bun alone: the
// first of the two comparisons below reads them up to where they differ, and the second sees only what is left.

// Vitest's comparison cannot read Bun's asymmetric matchers, known by their tag (`[object ExpectAny]`), so it is told to
// take them, and Bun judges them. On either side: inside `arrayContaining` Bun hands a pair over the other way round.
function isBunMatcher(value: unknown): boolean {
  return Object.prototype.toString.call(value).startsWith('[object Expect')
}

function bunMatcher(actual: unknown, expected: unknown): true | undefined {
  return isBunMatcher(actual) || isBunMatcher(expected) ? true : undefined
}

expect.addEqualityTesters([
  // false refuses the pair, and undefined leaves it to Bun: the tester only refuses, so only a `.not` can pass by it.
  (actual: unknown, expected: unknown) => {
    // Bun also hands over the methods of two arrays of two realms, as a request's `json()` gives in happy-dom. A
    // function inside an object was compared already, with the object that holds it.
    if (typeof actual === 'function' && typeof expected === 'function') {
      return undefined
    }

    // A tester is not told which matcher asks: what `toMatchObject` or `toEqual` of Vitest takes goes on.
    const taken = equals(actual, expected, [bunMatcher, iterableEquality, subsetEquality]) || equals(actual, expected, [bunMatcher, iterableEquality])

    return taken ? undefined : false
  },
])
