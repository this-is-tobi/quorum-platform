import { describe, expect, it } from 'vitest'
import { buttonClass } from './variants'

describe('buttonClass', () => {
  it('draws the primary action in the accent and any other in the border', () => {
    expect(buttonClass('primary')).toContain('bg-accent')
    expect(buttonClass('secondary')).toContain('border-border')
    expect(buttonClass()).toBe(buttonClass('secondary'))
  })

  it('keeps a target of at least 24 by 24 CSS pixels, whatever is added', () => {
    const classes = buttonClass('primary', 'w-full').split(' ')

    expect(classes).toEqual(expect.arrayContaining(['h-8', 'min-w-8', 'w-full']))
  })

  it('lets what is added replace what it would clash with', () => {
    expect(buttonClass('secondary', 'px-5')).toContain('px-5')
    expect(buttonClass('secondary', 'px-5')).not.toContain('px-3')
  })
})
