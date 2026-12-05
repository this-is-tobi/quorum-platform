import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import Select from './Select.vue'

describe('select', () => {
  it('names its trigger by its label and its value', () => {
    const wrapper = mount(Select, { props: { label: 'Theme', options: ['light', 'dark'], modelValue: 'dark' } })

    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Theme: dark')
  })

  it('takes an aria-label given as an attribute in place of the name its label builds', () => {
    const wrapper = mount(Select, { props: { label: 'Project', options: ['example-project'], modelValue: 'example-project' }, attrs: { 'aria-label': 'Project to upload to' } })

    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Project to upload to')
  })
})
