import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { h } from 'vue'
import FindingHead from './FindingHead.vue'

function head(props: Partial<{ level: 'h1' | 'h2', claim: string, judgement: string }> = {}) {
  return mount(FindingHead, {
    props: { level: 'h1', claimId: 'the-claim', claim: 'The name reaches the query.', judgement: 'undecided', ...props },
    slots: { default: () => h('p', 'Found by security under injection.') },
  })
}

describe('findingHead', () => {
  it.each(['h1', 'h2'] as const)('draws the claim as the %s it is told, which takes the focus and which the wires leave from', (level) => {
    const claim = head({ level }).get('#the-claim')

    expect(claim.element.tagName).toBe(level.toUpperCase())
    expect(claim.text()).toBe('The name reaches the query.')
    expect(claim.attributes()).toMatchObject({ tabindex: '-1', 'data-claim': '' })
  })

  it('draws what its caller puts under the claim, after it', () => {
    const wrapper = head()

    expect(wrapper.get('h1 + p').text()).toBe('Found by security under injection.')
  })

  it.each([
    ['undecided', 'border-(--qp-undecided)'],
    ['true', 'border-(--qp-true)'],
    ['not-exploitable', 'border-(--qp-not-exploitable)'],
    ['false', 'border-(--qp-false)'],
    ['a judgement of a later release', 'border-(--qp-undecided)'],
  ])('draws its two rules in the colour of %s', (judgement, colour) => {
    expect(head({ judgement }).classes().filter(name => name.startsWith('border-(--qp-'))).toEqual([colour])
  })

  it('draws the claim as the text it is, with the characters a person could not see made visible', () => {
    const wrapper = head({ claim: `<img src=x>${String.fromCharCode(0x202E)}` })

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.get('h1').text()).toBe('<img src=x><U+202E>')
  })
})
