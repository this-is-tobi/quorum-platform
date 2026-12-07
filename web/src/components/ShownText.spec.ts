import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ShownText from './ShownText.vue'

describe('shownText', () => {
  it('draws what it is given as text, each hidden character as its label', () => {
    const wrapper = mount(ShownText, { props: { text: `a${String.fromCharCode(0x202E)}b` } })

    expect(wrapper.text()).toBe('a<U+202E>b')
    expect(wrapper.element.tagName).toBe('SPAN')
  })

  it('never makes markup of text that looks like it', () => {
    const wrapper = mount(ShownText, { props: { text: '<img src=x onerror=alert(1)> <b>bold</b>' } })

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.find('b').exists()).toBe(false)
    expect(wrapper.text()).toBe('<img src=x onerror=alert(1)> <b>bold</b>')
  })

  it('draws a lone surrogate, which a browser\'s string may hold', () => {
    const wrapper = mount(ShownText, { props: { text: `x${String.fromCharCode(0xD800)}y` } })

    expect(wrapper.text()).toBe('x<U+D800>y')
  })

  it('marks its span, which a class a caller passes does not take away', () => {
    expect(mount(ShownText, { props: { text: 'a' } }).attributes('data-shown-text')).toBeDefined()

    const classed = mount(ShownText, { props: { text: 'a' }, attrs: { class: 'font-medium' } })

    expect(classed.classes()).toContain('font-medium')
    expect(classed.attributes('data-shown-text')).toBeDefined()
  })
})
