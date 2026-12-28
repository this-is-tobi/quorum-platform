import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import LevelBadge from './LevelBadge.vue'

describe('levelBadge', () => {
  it.each(['high', 'medium', 'low'] as const)('writes %s as its word alone, in the text colour', (level) => {
    const wrapper = mount(LevelBadge, { props: { list: 'kept', level } })

    expect(wrapper.text()).toBe(level)
    expect(wrapper.find('svg').exists()).toBe(false)
    expect(wrapper.classes()).not.toContain('text-muted-foreground')
  })

  it('draws a dash, in secondary text, for a finding the panel did not keep', () => {
    for (const list of ['unreviewed', 'discarded'] as const) {
      const wrapper = mount(LevelBadge, { props: { list } })

      expect(wrapper.text()).toBe('—')
      expect(wrapper.classes()).toContain('text-muted-foreground')
    }
  })
})
