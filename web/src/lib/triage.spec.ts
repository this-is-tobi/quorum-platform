import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StateMark from '~/components/marks/StateMark.vue'
import { triageLooks } from './triage'

describe('triageLooks', () => {
  it('words each action of the row menu and the bulk bar, with its icon', () => {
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
    for (const look of Object.values(triageLooks)) {
      expect(look.icon).toBeDefined()
    }
  })

  it.each(['true', 'false', 'not-exploitable', 'undecided'] as const)('draws the mark of the judgement the action of %s records', (action) => {
    const icon = mount(triageLooks[action].icon)

    expect(icon.getComponent(StateMark).props('judgement')).toBe(action)
    expect(icon.find('svg').attributes('aria-hidden')).toBe('true')
  })
})
