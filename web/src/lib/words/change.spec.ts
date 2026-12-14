import { describe, expect, it } from 'vitest'
import { changeLabel, changeLine, newFindings, notSeenFindings } from './change'

describe('the change line\'s words', () => {
  it('says how many findings a run made: none, 1 new, 2 new', () => {
    expect(newFindings(0)).toBe('no new finding')
    expect(newFindings(1)).toBe('1 new')
    expect(newFindings(2)).toBe('2 new')
    expect(newFindings(1204)).toBe('1,204 new')
  })

  it('says how many findings a run did not see, in the singular and the plural, and nothing at none', () => {
    expect(notSeenFindings(0)).toBe('')
    expect(notSeenFindings(1)).toBe('1 not seen (its file reviewed whole)')
    expect(notSeenFindings(2)).toBe('2 not seen (their files reviewed whole)')
    expect(notSeenFindings(3)).toBe('3 not seen (their files reviewed whole)')
    expect(notSeenFindings(1204)).toBe('1,204 not seen (their files reviewed whole)')
  })

  it('says the change line of a pull request, leaving out the not seen part at none', () => {
    expect(changeLabel).toBe('Change')
    expect(changeLine(231, 2, 1, 0)).toBe('pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap')
    expect(changeLine(231, 0, 0, 0)).toBe('pull request 231: no new finding, no gap')
    expect(changeLine(231, 1, 3, 2)).toBe('pull request 231: 1 new, 3 not seen (their files reviewed whole), 2 gaps')
    expect(changeLine(1204, 0, 2, 1)).toBe('pull request 1204: no new finding, 2 not seen (their files reviewed whole), 1 gap')
  })
})
