import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import SidebarProvider from './SidebarProvider.vue'
import { SIDEBAR_MOBILE_BREAKPOINT, useSidebar } from './utils'

// A button that says the sidebar's state and toggles it, inside the provider.
const Probe = defineComponent({
  setup() {
    const sidebar = useSidebar()
    return () => h('button', { onClick: sidebar.toggleSidebar }, sidebar.state.value)
  },
})

function provider() {
  return mount(SidebarProvider, { slots: { default: () => h(Probe) }, attachTo: document.body })
}

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.replaceChildren()
})

describe('sidebarProvider', () => {
  it('keeps the open state in the browser as `collapsed`, and forgets it once open', async () => {
    const wrapper = provider()
    const button = wrapper.find('button')
    expect(button.text()).toBe('expanded')

    await button.trigger('click')
    expect(button.text()).toBe('collapsed')
    expect(localStorage.getItem('qp-sidebar')).toBe('collapsed')

    await button.trigger('click')
    expect(button.text()).toBe('expanded')
    expect(localStorage.getItem('qp-sidebar')).toBeNull()
  })

  it('starts collapsed when the person left it so', () => {
    localStorage.setItem('qp-sidebar', 'collapsed')

    expect(provider().find('button').text()).toBe('collapsed')
  })

  it('starts open, and keeps working, while the storage refuses', async () => {
    vi.stubGlobal('localStorage', {
      getItem: () => { throw new Error('blocked') },
      setItem: () => { throw new Error('blocked') },
      removeItem: () => { throw new Error('blocked') },
    })
    const button = provider().find('button')
    expect(button.text()).toBe('expanded')

    await button.trigger('click')

    expect(button.text()).toBe('collapsed')
  })

  it('has no key of its own: Ctrl or Cmd with b does nothing', async () => {
    const wrapper = provider()

    for (const modifier of [{ ctrlKey: true }, { metaKey: true }]) {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'b', bubbles: true, cancelable: true, ...modifier }))
    }
    await wrapper.vm.$nextTick()

    expect(wrapper.find('button').text()).toBe('expanded')
  })

  it('takes the narrow layout under 1,024 pixels', () => {
    expect(SIDEBAR_MOBILE_BREAKPOINT).toBe(1024)
  })
})
