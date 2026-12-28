import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import JudgementBadge from './JudgementBadge.vue'
import StateMark from './marks/StateMark.vue'

const draw = (judgement: Record<string, unknown>, lifecycle = 'open') => mount(JudgementBadge, { props: { judgement: judgement as never, lifecycle } })

describe('judgementBadge', () => {
  it.each([
    [{ value: 'undecided' }, 'undecided'],
    [{ value: 'true' }, 'true'],
    [{ value: 'not-exploitable', reason: 'mitigated' }, 'not exploitable: mitigated'],
    [{ value: 'false', reason: 'wrong-claim' }, 'false: wrong claim'],
  ] as const)('draws the mark of %j beside its words, which are in the text colour', (judgement, words) => {
    const wrapper = draw(judgement)

    expect(wrapper.text()).toBe(words)
    expect(wrapper.getComponent(StateMark).props('judgement')).toBe(judgement.value)
    expect(wrapper.find('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.classes()).toContain('text-foreground')
  })

  it('says resolved after the judgement, and keeps the judgement\'s mark', () => {
    const wrapper = draw({ value: 'true' }, 'resolved')

    expect(wrapper.text()).toBe('true, resolved')
    expect(wrapper.getComponent(StateMark).props('judgement')).toBe('true')
  })

  it('draws a judgement a later version adds with its own words and the undecided mark', () => {
    const wrapper = draw({ value: 'suppressed' })

    expect(wrapper.text()).toBe('suppressed')
    expect(wrapper.find('svg').html()).toBe(draw({ value: 'undecided' }).find('svg').html())
  })

  it('reads an expired not exploitable judgement as undecided, in the words that say why', () => {
    const wrapper = draw({ value: 'undecided', expired: { on: '2026-12-01T10:00:00Z' } })

    expect(wrapper.text()).toBe('undecided: not exploitable expired on 2026-12-01')
    expect(wrapper.getComponent(StateMark).props('judgement')).toBe('undecided')
  })
})
