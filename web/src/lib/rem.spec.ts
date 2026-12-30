import { afterEach, describe, expect, it } from 'vitest'
import { inRem, textScale } from './rem'

afterEach(() => {
  document.documentElement.style.fontSize = ''
})

describe('inRem', () => {
  it.each([[16, '1rem'], [18, '1.125rem'], [14, '0.875rem'], [28, '1.75rem']])('says %d px at the usual text size as %s', (pixels, rem) => {
    expect(inRem(pixels)).toBe(rem)
  })
})

describe('textScale', () => {
  it('is 1 where the page says no size, and 2 for a reader with text twice the usual', () => {
    expect(textScale()).toBe(1)
    document.documentElement.style.fontSize = '32px'
    expect(textScale()).toBe(2)
  })
})
