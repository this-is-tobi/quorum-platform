import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import CheckRow from './CheckRow.vue'

afterEach(() => {
  document.body.replaceChildren()
})

describe('checkRow', () => {
  it('is its box\'s label, the whole of it, so that a press on its words ticks it and another takes the tick away', async () => {
    const wrapper = mount(CheckRow, {
      attachTo: document.body,
      props: { id: 'never', modelValue: false, 'onUpdate:modelValue': (next: boolean) => wrapper.setProps({ modelValue: next }) },
      slots: { default: 'Never expire' },
    })
    const box = wrapper.get('[role="checkbox"]')

    expect(wrapper.get('label').attributes('for')).toBe(box.attributes('id'))
    expect(wrapper.get('label').element.contains(box.element)).toBe(true)
    expect(wrapper.text()).toBe('Never expire')
    await wrapper.get('span:last-child').trigger('click')
    await flushPromises()
    expect(box.attributes('aria-checked')).toBe('true')

    await wrapper.get('span:last-child').trigger('click')
    await flushPromises()
    expect(box.attributes('aria-checked')).toBe('false')
  })
})
