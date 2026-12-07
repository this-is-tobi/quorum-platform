import { describe, expect, it } from 'vitest'
import { initials } from './initials'

describe('initials', () => {
  it.each([
    ['Ada Lovelace', 'AL'],
    ['ada', 'A'],
    ['Ada King Lovelace', 'AL'],
    ['  grace   hopper ', 'GH'],
    ['Zoë Éclair', 'ZÉ'],
    ['ada.lovelace@example.com', 'A'],
  ])('takes the first letter of the first and the last word of %s', (name, expected) => {
    expect(initials(name)).toBe(expected)
  })

  it('skips the characters a person cannot see, and the marks that are no letter', () => {
    expect(initials(`${String.fromCharCode(0x202E)}Ada ${String.fromCharCode(0x200B)}-Lovelace`)).toBe('AL')
  })

  it('draws nothing for a name with no letter or digit', () => {
    expect(initials('')).toBe('')
    expect(initials('- . -')).toBe('')
  })
})
