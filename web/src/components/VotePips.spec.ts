import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import VoteMark from './marks/VoteMark.vue'
import VotePips from './VotePips.vue'

describe('votePips', () => {
  it('draws one mark a lens, with 4 pixels between, aria-hidden, and the words beside them', () => {
    const wrapper = mount(VotePips, { props: { votes: { kept: 3, total: 3, dissent: [], failed: [] } } })

    const pips = wrapper.find('[data-pips]')
    expect(pips.attributes('aria-hidden')).toBe('true')
    expect(pips.classes()).toContain('gap-1')
    expect(wrapper.findAllComponents(VoteMark).map(mark => mark.props('size'))).toEqual([14, 14, 14])
    expect(wrapper.text()).toBe('3 of 3')
  })

  it('draws the votes kept first, then those that failed, then those that rejected', () => {
    const wrapper = mount(VotePips, { props: { votes: { kept: 1, total: 4, dissent: ['defenses'], failed: [{ kind: 'http', lens: 'security', status: 503 }, { kind: 'empty', lens: 'defenses' }] } } })

    expect(wrapper.findAllComponents(VoteMark).map(mark => mark.props('kind'))).toEqual(['keep', 'failed', 'failed', 'reject'])
  })

  it('says the lenses that dissent and the votes that failed, as 0.1.0 does', () => {
    expect(mount(VotePips, { props: { votes: { kept: 2, total: 3, dissent: ['defenses'], failed: [] } } }).text()).toBe('2 of 3, defenses dissents')
    expect(mount(VotePips, { props: { votes: { kept: 1, total: 3, dissent: [], failed: [{ kind: 'http', lens: 'security', status: 503 }] } } }).text()).toBe('1 of 3, 1 failed (503)')
  })

  it('draws the words as the text they are', () => {
    const wrapper = mount(VotePips, { props: { votes: { kept: 2, total: 3, dissent: [`de${String.fromCharCode(0x202E)}fenses`], failed: [] } } })

    expect(wrapper.text()).toContain('<U+202E>')
  })
})
