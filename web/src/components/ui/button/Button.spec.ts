import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { Button } from '.'

describe('button', () => {
  it.each([
    ['default', ['border-primary', 'bg-primary', 'text-primary-foreground', 'hover:bg-link', 'hover:text-(--qp-on)']],
    ['outline', ['border-[1.5px]', 'border-foreground', 'bg-transparent', 'text-foreground', 'hover:bg-accent']],
    ['destructive', ['border-[1.5px]', 'border-destructive', 'bg-transparent', 'text-destructive', 'hover:bg-muted']],
    ['ghost', ['hover:bg-accent']],
    ['link', ['text-link', 'hover:underline']],
  ] as const)('draws the %s variant as a pill, with no shadow and no halo beside the focus outline', (variant, drawn) => {
    const classes = mount(Button, { props: { variant } }).classes()

    expect(classes).toEqual(expect.arrayContaining(['rounded-full', ...drawn]))
    expect(classes.filter(name => /shadow|ring/.test(name))).toEqual([])
  })

  // White on a red fill read under 4.5:1 in the dark themes: a destructive button is told by its edge and its words.
  it('never fills a destructive button with the destructive colour', () => {
    const classes = mount(Button, { props: { variant: 'destructive' } }).classes()

    expect(classes.filter(name => name.includes('bg-destructive'))).toEqual([])
  })

  it('has a size of 52 px for the pages before the app, whose words wrap rather than be cut', () => {
    const classes = mount(Button, { props: { size: 'xl' } }).classes()

    expect(classes).toEqual(expect.arrayContaining(['min-h-13', 'whitespace-normal', 'text-base']))
    expect(classes).not.toContain('whitespace-nowrap')
    expect(classes).not.toContain('h-11')
  })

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

  describe('while it is busy', () => {
    it('says it is disabled and busy, stays focusable and in the tab order, and is no disabled button', () => {
      const wrapper = mount(Button, { props: { busy: true }, slots: { default: 'Save' }, attachTo: document.body })

      expect(wrapper.attributes('aria-disabled')).toBe('true')
      expect(wrapper.attributes('aria-busy')).toBe('true')
      expect(wrapper.attributes('disabled')).toBeUndefined()
      expect(wrapper.attributes('tabindex')).toBeUndefined()
      expect(wrapper.classes()).toEqual(expect.arrayContaining(['aria-disabled:opacity-50', 'aria-disabled:pointer-events-none']))
      wrapper.element.focus()
      expect(document.activeElement).toBe(wrapper.element)
      wrapper.unmount()
    })

    it('is unavailable whatever the page says of aria-disabled, which a page that is idle says as undefined', () => {
      const wrapper = mount(Button, { props: { busy: true }, attrs: { 'aria-disabled': undefined }, slots: { default: 'Save' } })

      expect(wrapper.attributes('aria-disabled')).toBe('true')
      expect(wrapper.attributes('aria-busy')).toBe('true')
    })

    it('is unavailable when it is busy and the page says it is not', () => {
      const wrapper = mount(Button, { props: { busy: true }, attrs: { 'aria-disabled': 'false' }, slots: { default: 'Save' } })

      expect(wrapper.attributes('aria-disabled')).toBe('true')
    })

    it('says nothing of the kind when it is not', () => {
      const wrapper = mount(Button, { props: { busy: false }, slots: { default: 'Save' } })

      expect(wrapper.attributes('aria-disabled')).toBeUndefined()
      expect(wrapper.attributes('aria-busy')).toBeUndefined()
    })

    it('ignores a click, and keeps the focus while the busy turns off', async () => {
      const clicked = vi.fn()
      const wrapper = mount(Button, { props: { busy: true, onClick: clicked }, slots: { default: 'Save' }, attachTo: document.body })
      wrapper.element.focus()

      await wrapper.trigger('click')
      expect(clicked).not.toHaveBeenCalled()

      await wrapper.setProps({ busy: false })
      expect(document.activeElement).toBe(wrapper.element)
      await wrapper.trigger('click')
      expect(clicked).toHaveBeenCalledOnce()
      wrapper.unmount()
    })

    it('submits nothing: neither a click on it nor the click the browser sends it for an Enter in a field of its form', async () => {
      const submitted = vi.fn((event: Event) => event.preventDefault())
      const busy = ref(true)
      const form = defineComponent({ render: () => h('form', { onSubmit: submitted }, [h('input'), h(Button, { type: 'submit', busy: busy.value }, { default: () => 'Save' })]) })
      const wrapper = mount(form, { attachTo: document.body })

      await wrapper.find('button').trigger('click')
      wrapper.find('button').element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
      expect(submitted).not.toHaveBeenCalled()

      busy.value = false
      await nextTick()
      await wrapper.find('button').trigger('click')
      expect(submitted).toHaveBeenCalledOnce()
      wrapper.unmount()
    })
  })

  it('ignores a press, just as it does when busy, when the page says it is not available', async () => {
    const clicked = vi.fn()
    const wrapper = mount(Button, { attrs: { 'aria-disabled': 'true', onClick: clicked }, slots: { default: 'Save' } })

    await wrapper.trigger('click')

    expect(wrapper.attributes('aria-busy')).toBeUndefined()
    expect(clicked).not.toHaveBeenCalled()
  })
})
