import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import ClampedText from './ClampedText.vue'

let observe: (() => void) | undefined

// A resize observer that the spec fires by hand: happy-dom lays nothing out.
class Observer {
  constructor(callback: () => void) {
    observe = callback
  }

  observe() {}
  unobserve() {}
  disconnect() {}
}

afterEach(() => {
  observe = undefined
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  document.body.replaceChildren()
})

function sized(scrollHeight: number, clientHeight: number) {
  vi.stubGlobal('ResizeObserver', Observer)
  vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockReturnValue(scrollHeight)
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(clientHeight)
}

async function text(words = 'A long reasoning.') {
  const wrapper = mount(ClampedText, { props: { text: words }, attachTo: document.body })
  await flushPromises()
  observe?.()
  await flushPromises()
  return wrapper
}

describe('clampedText', () => {
  it('cuts a text after six lines and offers Show all when it is cut', async () => {
    sized(180, 120)

    const wrapper = await text()

    expect(wrapper.get('p').classes()).toContain('line-clamp-6')
    expect(wrapper.get('button').text()).toBe('Show all')
  })

  it('offers nothing for a text that fits', async () => {
    sized(120, 120)

    const wrapper = await text()

    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.text()).toBe('A long reasoning.')
  })

  it('shows the whole text when pressed, and puts the focus on it, since the button goes', async () => {
    sized(180, 120)
    const wrapper = await text()
    wrapper.get<HTMLElement>('button').element.focus()

    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(wrapper.get('p').classes()).not.toContain('line-clamp-6')
    expect(wrapper.find('button').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.get('p').element)
  })

  it('draws the text as the text it is', async () => {
    sized(100, 100)

    const wrapper = await text(`Why${String.fromCharCode(0x202E)}`)

    expect(wrapper.text()).toBe('Why<U+202E>')
  })
})
