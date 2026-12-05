import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import Field from './Field.vue'

describe('field', () => {
  it('names its input by its label, and passes the other attributes to the input', () => {
    const wrapper = mount(Field, { props: { label: 'One-time code', modelValue: '' }, attrs: { autocomplete: 'off' } })

    const input = wrapper.find('input')
    expect(wrapper.find('label').text()).toBe('One-time code')
    expect(wrapper.find('label').attributes('for')).toBe(input.attributes('id'))
    expect(input.attributes('autocomplete')).toBe('off')
  })

  it('follows what is typed, in both directions', async () => {
    const wrapper = mount(Field, { props: { label: 'Name', modelValue: 'a', 'onUpdate:modelValue': (value: string) => wrapper.setProps({ modelValue: value }) } })

    await wrapper.find('input').setValue('b')
    expect(wrapper.props('modelValue')).toBe('b')

    await wrapper.setProps({ modelValue: 'c' })
    expect(wrapper.find('input').element.value).toBe('c')
  })
})
