import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import VoteMark from './marks/VoteMark.vue'
import VotePips from './VotePips.vue'

describe('votePips', () => {
  it('draws one mark a lens, at their full size, as one image named by how many keep it', () => {
    const wrapper = mount(VotePips, { props: { votes: { kept: 2, total: 3, dissent: ['defenses'], failed: [] } } })

    const image = wrapper.get('[role="img"]')
    expect(image.attributes('aria-label')).toBe('2 of 3 keep it')
    expect(wrapper.findAllComponents(VoteMark).map(mark => mark.props('size'))).toEqual([18, 18, 18])
    expect(image.findAll('svg').map(mark => mark.attributes('aria-hidden'))).toEqual(['true', 'true', 'true'])
    expect(wrapper.text()).toBe('')
  })

  it('draws the votes kept first, then those that failed, then those that rejected', () => {
    const wrapper = mount(VotePips, { props: { votes: { kept: 1, total: 4, dissent: ['defenses'], failed: [{ kind: 'http', lens: 'security', status: 503 }, { kind: 'empty', lens: 'defenses' }] } } })

    expect(wrapper.findAllComponents(VoteMark).map(mark => mark.props('kind'))).toEqual(['keep', 'failed', 'failed', 'reject'])
  })
})
