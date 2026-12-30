import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import DoorSeats from './DoorSeats.vue'
import HalfCircle from './HalfCircle.vue'

describe('doorSeats', () => {
  it('draws thirty-one seats that say nothing, one of them filled', () => {
    const wrapper = mount(DoorSeats)

    expect(wrapper.findAll('circle')).toHaveLength(31)
    expect(wrapper.findAll('circle[fill="currentColor"]')).toHaveLength(1)
    expect(wrapper.find('[role="img"]').exists()).toBe(false)
    expect(wrapper.findAll('svg')).toHaveLength(1)
    expect(wrapper.find('svg').attributes('aria-hidden')).toBe('true')
    // The whole figure is hidden: left in the tree, it is a figure with nothing in it and no name.
    expect(wrapper.find('figure').attributes('aria-hidden')).toBe('true')
    expect(wrapper.findComponent(HalfCircle).props('label')).toBeUndefined()
  })

  it('names the product as text, which a reader hears', () => {
    const name = mount(DoorSeats).find('p')

    expect(name.text()).toBe('quorum-platform')
    expect(name.element.closest('[aria-hidden]')).toBeNull()
  })

  it('takes the name out of the hollow where the seats are too narrow to hold it', () => {
    const name = mount(DoorSeats).find('p')

    expect(name.classes()).toContain('@min-[19rem]:absolute')
    expect(name.classes()).not.toContain('absolute')
  })
})
