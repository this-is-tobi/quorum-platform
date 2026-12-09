import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import JudgementBadge from './JudgementBadge.vue'

describe('judgementBadge', () => {
  it.each([
    [{ value: 'undecided' }, 'lucide-circle-dashed', 'undecided', 'text-(--qp-undecided)'],
    [{ value: 'true' }, 'lucide-circle-alert', 'true', 'text-(--qp-true)'],
    [{ value: 'not-exploitable', reason: 'mitigated' }, 'lucide-shield-check', 'not exploitable: mitigated', 'text-(--qp-not-exploitable)'],
    [{ value: 'false', reason: 'wrong-claim' }, 'lucide-circle-slash', 'false: wrong claim', 'text-(--qp-false)'],
  ] as const)('draws the icon of %j in its colour and the words in the text colour', (judgement, icon, words, tone) => {
    const wrapper = mount(JudgementBadge, { props: { judgement, lifecycle: 'open' } })

    expect(wrapper.text()).toBe(words)
    expect(wrapper.find('svg').classes()).toContain(icon)
    expect(wrapper.find('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.classes().join(' ')).toContain(tone)
    expect(wrapper.classes()).toContain('text-foreground')
  })

  it('says resolved after the judgement, and keeps the judgement\'s icon', () => {
    const wrapper = mount(JudgementBadge, { props: { judgement: { value: 'true' }, lifecycle: 'resolved' } })

    expect(wrapper.text()).toBe('true, resolved')
    expect(wrapper.find('svg').classes()).toContain('lucide-circle-alert')
  })

  it('draws a judgement a later version adds with its own words and the undecided icon', () => {
    const wrapper = mount(JudgementBadge, { props: { judgement: { value: 'suppressed' as never }, lifecycle: 'open' } })

    expect(wrapper.text()).toBe('suppressed')
    expect(wrapper.find('svg').classes()).toContain('lucide-circle-dashed')
  })

  it('reads an expired not exploitable judgement as undecided, in the words that say why', () => {
    const wrapper = mount(JudgementBadge, { props: { judgement: { value: 'undecided', expired: { on: '2026-12-01T10:00:00Z' } }, lifecycle: 'open' } })

    expect(wrapper.text()).toBe('undecided: not exploitable expired on 2026-12-01')
    expect(wrapper.find('svg').classes()).toContain('lucide-circle-dashed')
  })
})
