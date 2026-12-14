import { describe, expect, it } from 'vitest'
import { triageLooks } from './triage'

describe('triageLooks', () => {
  it('words each action of the row menu and the bulk bar, with its icon and the colour of its judgement', () => {
    expect(Object.fromEntries(Object.entries(triageLooks).map(([action, look]) => [action, look.label]))).toEqual({
      true: 'Mark true',
      false: 'Mark false…',
      'not-exploitable': 'Mark not exploitable…',
      undecided: 'Set back to undecided',
      resolve: 'Resolve',
      reopen: 'Reopen',
      suppress: 'Suppress',
      lift: 'Lift the suppression',
    })
    expect(triageLooks.true.tone).toBe('text-(--qp-true)')
    expect(triageLooks.false.tone).toBe('text-(--qp-false)')
    expect(triageLooks['not-exploitable'].tone).toBe('text-(--qp-not-exploitable)')
    expect(triageLooks.undecided.tone).toBe('text-(--qp-undecided)')
    expect(triageLooks.resolve.tone).toBe('')
    for (const look of Object.values(triageLooks)) {
      expect(look.icon).toBeDefined()
    }
  })
})
