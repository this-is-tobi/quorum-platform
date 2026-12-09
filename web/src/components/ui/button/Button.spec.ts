import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { Button } from '.'

describe('button', () => {
  it('is a button that submits nothing unless it says so', () => {
    expect(mount(Button, { slots: { default: 'Cancel' } }).attributes('type')).toBe('button')
  })

  it('does not submit the form it stands in when it is pressed', async () => {
    const submitted = vi.fn((event: Event) => event.preventDefault())
    const form = defineComponent({ render: () => h('form', { onSubmit: submitted }, [h(Button, null, { default: () => 'Cancel' })]) })
    const wrapper = mount(form, { attachTo: document.body })

    await wrapper.find('button').trigger('click')

    expect(submitted).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('submits the form it stands in when it is given the type submit', async () => {
    const submitted = vi.fn((event: Event) => event.preventDefault())
    const form = defineComponent({ render: () => h('form', { onSubmit: submitted }, [h(Button, { type: 'submit' }, { default: () => 'Save' })]) })
    const wrapper = mount(form, { attachTo: document.body })

    expect(wrapper.find('button').attributes('type')).toBe('submit')
    await wrapper.find('button').trigger('click')

    expect(submitted).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('gives a link it wraps no type, which is a button\'s', () => {
    const wrapper = mount(defineComponent({ render: () => h(Button, { asChild: true }, { default: () => h('a', { href: '/' }, 'Open') }) }))

    expect(wrapper.find('a').attributes('type')).toBeUndefined()
  })
})
